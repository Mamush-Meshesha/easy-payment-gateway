// Package lists reads the sanctions and PEP lists in the formats their
// publishers use.
package lists

import (
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Entry is one listed person, organisation or ship.
type Entry struct {
	Ref        string   `json:"ref"` // the publisher's reference
	Person     bool     `json:"person"`
	Names      []string `json:"names"` // primary name first
	BirthYears []int    `json:"birthYears,omitempty"`
	Programme  string   `json:"programme,omitempty"` // under which regime it is listed
}

// Formats a list can come in.
const (
	FormatUN   = "UN_XML"
	FormatOFAC = "OFAC_SDN_XML"
	FormatEU   = "EU_XML"
	FormatUK   = "UK_XML"
	// FormatCSV has a header with at least reference and name; see parseCSV.
	FormatCSV = "CSV"
)

var Formats = []string{FormatUN, FormatOFAC, FormatEU, FormatUK, FormatCSV}

var ErrFormat = errors.New("the list does not have the expected format")

// Parse reads a whole list. Any error means the list was not read completely
// and must not be used.
func Parse(format string, r io.Reader) ([]Entry, error) {
	var out []Entry
	add := func(e Entry) error {
		e.Ref = strings.TrimSpace(e.Ref)
		e.Names = clean(e.Names)
		if e.Ref == "" || len(e.Names) == 0 {
			return fmt.Errorf("%w: entry %d has no reference or no name", ErrFormat, len(out)+1)
		}
		slices.Sort(e.BirthYears)
		e.BirthYears = slices.Compact(e.BirthYears)
		out = append(out, e)
		return nil
	}
	var err error
	switch format {
	case FormatUN:
		err = each(r, map[string]func(*xml.Decoder, xml.StartElement) error{
			"INDIVIDUAL": decode(add, fromUN(true)), "ENTITY": decode(add, fromUN(false)),
		})
	case FormatOFAC:
		err = each(r, map[string]func(*xml.Decoder, xml.StartElement) error{"sdnEntry": decode(add, fromOFAC)})
	case FormatEU:
		err = each(r, map[string]func(*xml.Decoder, xml.StartElement) error{"sanctionEntity": decode(add, fromEU)})
	case FormatUK:
		err = each(r, map[string]func(*xml.Decoder, xml.StartElement) error{"Designation": decode(add, fromUK)})
	case FormatCSV:
		err = parseCSV(r, add)
	default:
		return nil, fmt.Errorf("%w: unknown format %q", ErrFormat, format)
	}
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: it has no entries", ErrFormat)
	}
	return out, nil
}

func clean(names []string) []string {
	var out []string
	for _, n := range names {
		if n = strings.Join(strings.Fields(n), " "); n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// each runs the handler of every element with one, to the end of the document.
func each(r io.Reader, handle map[string]func(*xml.Decoder, xml.StartElement) error) error {
	d := xml.NewDecoder(r)
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrFormat, err)
		}
		if s, ok := t.(xml.StartElement); ok {
			if h := handle[s.Name.Local]; h != nil {
				if err := h(d, s); err != nil {
					return err
				}
			}
		}
	}
}

func decode[T any](add func(Entry) error, entry func(T) Entry) func(*xml.Decoder, xml.StartElement) error {
	return func(d *xml.Decoder, s xml.StartElement) error {
		var v T
		if err := d.DecodeElement(&v, &s); err != nil {
			return fmt.Errorf("%w: %v", ErrFormat, err)
		}
		return add(entry(v))
	}
}

var yearRe = regexp.MustCompile(`\b(1[89]|20)\d\d\b`)

// years finds every year in texts like "10 Dec 1948", "dd/mm/1945", "circa 1950".
func years(texts ...string) []int {
	var out []int
	for _, t := range texts {
		for _, y := range yearRe.FindAllString(t, -1) {
			n, _ := strconv.Atoi(y)
			out = append(out, n)
		}
	}
	return out
}

// span is every year between two.
func span(from, to string) []int {
	a, errA := strconv.Atoi(strings.TrimSpace(from))
	b, errB := strconv.Atoi(strings.TrimSpace(to))
	if errA != nil || errB != nil || b < a || b-a > 100 {
		return years(from, to)
	}
	var out []int
	for y := a; y <= b; y++ {
		out = append(out, y)
	}
	return out
}

func join(parts ...string) string { return strings.Join(parts, " ") }

// --- United Nations consolidated list ---

type unEntry struct {
	Ref     string     `xml:"REFERENCE_NUMBER"`
	ID      string     `xml:"DATAID"`
	First   string     `xml:"FIRST_NAME"`
	Second  string     `xml:"SECOND_NAME"`
	Third   string     `xml:"THIRD_NAME"`
	Fourth  string     `xml:"FOURTH_NAME"`
	List    string     `xml:"UN_LIST_TYPE"`
	Script  string     `xml:"NAME_ORIGINAL_SCRIPT"`
	Persons []unAlias  `xml:"INDIVIDUAL_ALIAS"`
	Orgs    []unAlias  `xml:"ENTITY_ALIAS"`
	Births  []unBirths `xml:"INDIVIDUAL_DATE_OF_BIRTH"`
}

type unAlias struct {
	Quality string `xml:"QUALITY"`
	Name    string `xml:"ALIAS_NAME"`
}

type unBirths struct {
	Date string `xml:"DATE"`
	Year string `xml:"YEAR"`
	From string `xml:"FROM_YEAR"`
	To   string `xml:"TO_YEAR"`
}

func fromUN(person bool) func(unEntry) Entry {
	return func(v unEntry) Entry {
		e := Entry{Ref: v.Ref, Person: person, Programme: v.List, Names: []string{join(v.First, v.Second, v.Third, v.Fourth), v.Script}}
		if strings.TrimSpace(e.Ref) == "" {
			e.Ref = v.ID
		}
		for _, a := range append(v.Persons, v.Orgs...) {
			if usable(a.Name, strings.EqualFold(a.Quality, "Low")) {
				e.Names = append(e.Names, a.Name)
			}
		}
		for _, b := range v.Births {
			e.BirthYears = append(e.BirthYears, years(b.Date, b.Year)...)
			e.BirthYears = append(e.BirthYears, span(b.From, b.To)...)
		}
		return e
	}
}

// usable leaves out weak aliases of one word: "Rumuli" alone would match
// everybody of that name.
func usable(name string, weak bool) bool { return !weak || len(strings.Fields(name)) > 1 }

// --- OFAC Specially Designated Nationals ---

type ofacEntry struct {
	UID      string   `xml:"uid"`
	First    string   `xml:"firstName"`
	Last     string   `xml:"lastName"`
	Type     string   `xml:"sdnType"`
	Programs []string `xml:"programList>program"`
	Aliases  []struct {
		Category string `xml:"category"`
		First    string `xml:"firstName"`
		Last     string `xml:"lastName"`
	} `xml:"akaList>aka"`
	Births []string `xml:"dateOfBirthList>dateOfBirthItem>dateOfBirth"`
}

func fromOFAC(v ofacEntry) Entry {
	e := Entry{Ref: v.UID, Person: v.Type == "Individual", Programme: strings.Join(v.Programs, ", "), Names: []string{join(v.First, v.Last)}}
	for _, a := range v.Aliases {
		if n := join(a.First, a.Last); usable(n, a.Category == "weak") {
			e.Names = append(e.Names, n)
		}
	}
	for _, b := range v.Births {
		if from, to, isSpan := strings.Cut(b, " to "); isSpan {
			if a, z := years(from), years(to); len(a) > 0 && len(z) > 0 {
				e.BirthYears = append(e.BirthYears, span(strconv.Itoa(a[0]), strconv.Itoa(z[0]))...)
				continue
			}
		}
		e.BirthYears = append(e.BirthYears, years(b)...)
	}
	return e
}

// --- European Union consolidated financial sanctions list ---

type euEntry struct {
	Ref     string `xml:"euReferenceNumber,attr"`
	ID      string `xml:"logicalId,attr"`
	Subject struct {
		Code string `xml:"code,attr"`
	} `xml:"subjectType"`
	Regulations []struct {
		Programme string `xml:"programme,attr"`
	} `xml:"regulation"`
	Names []struct {
		Whole  string `xml:"wholeName,attr"`
		First  string `xml:"firstName,attr"`
		Middle string `xml:"middleName,attr"`
		Last   string `xml:"lastName,attr"`
		Strong string `xml:"strong,attr"`
	} `xml:"nameAlias"`
	Births []struct {
		Date string `xml:"birthdate,attr"`
		Year string `xml:"year,attr"`
		From string `xml:"yearRangeFrom,attr"`
		To   string `xml:"yearRangeTo,attr"`
	} `xml:"birthdate"`
}

func fromEU(v euEntry) Entry {
	e := Entry{Ref: v.Ref, Person: v.Subject.Code == "person"}
	if strings.TrimSpace(e.Ref) == "" {
		e.Ref = v.ID
	}
	if len(v.Regulations) > 0 {
		e.Programme = v.Regulations[0].Programme
	}
	for _, n := range v.Names {
		name := n.Whole
		if strings.TrimSpace(name) == "" {
			name = join(n.First, n.Middle, n.Last)
		}
		if usable(name, n.Strong == "false") {
			e.Names = append(e.Names, name)
		}
	}
	if len(clean(e.Names)) == 0 && len(v.Names) > 0 { // only weak names: better one than none
		e.Names = []string{v.Names[0].Whole}
	}
	for _, b := range v.Births {
		e.BirthYears = append(e.BirthYears, years(b.Date, b.Year)...)
		e.BirthYears = append(e.BirthYears, span(b.From, b.To)...)
	}
	return e
}

// --- United Kingdom sanctions list ---

type ukEntry struct {
	Ref    string `xml:"UniqueID"`
	Regime string `xml:"RegimeName"`
	Kind   string `xml:"IndividualEntityShip"`
	Names  []struct {
		N1 string `xml:"Name1"`
		N2 string `xml:"Name2"`
		N3 string `xml:"Name3"`
		N4 string `xml:"Name4"`
		N5 string `xml:"Name5"`
		N6 string `xml:"Name6"`
	} `xml:"Names>Name"`
	Scripts []string `xml:"NonLatinNames>NonLatinName>NameNonLatinScript"`
	Births  []string `xml:"IndividualDetails>Individual>DOBs>DOB"`
}

func fromUK(v ukEntry) Entry {
	e := Entry{Ref: v.Ref, Person: v.Kind == "Individual", Programme: v.Regime, BirthYears: years(v.Births...)}
	for _, n := range v.Names {
		e.Names = append(e.Names, join(n.N1, n.N2, n.N3, n.N4, n.N5, n.N6))
	}
	e.Names = append(e.Names, v.Scripts...)
	return e
}

// --- CSV ---

// Columns by meaning. The second spelling is the one of OpenSanctions exports.
var columns = map[string][]string{
	"ref":       {"reference", "id"},
	"name":      {"name"},
	"aliases":   {"aliases"}, // separated by ;
	"type":      {"type", "schema"},
	"births":    {"birth_dates", "birth_date"},
	"programme": {"programme", "dataset"},
}

func parseCSV(r io.Reader, add func(Entry) error) error {
	in := csv.NewReader(r)
	header, err := in.Read()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrFormat, err)
	}
	at := map[string]int{}
	for i, h := range header {
		h = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		for field, spellings := range columns {
			if slices.Contains(spellings, h) {
				at[field] = i
			}
		}
	}
	for _, need := range []string{"ref", "name"} {
		if _, ok := at[need]; !ok {
			return fmt.Errorf("%w: the header needs the columns reference and name", ErrFormat)
		}
	}
	for {
		row, err := in.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrFormat, err)
		}
		get := func(field string) string {
			if i, ok := at[field]; ok {
				return row[i]
			}
			return ""
		}
		kind := strings.ToLower(strings.TrimSpace(get("type")))
		e := Entry{
			Ref: get("ref"), Programme: get("programme"), BirthYears: years(get("births")),
			Person: kind == "" || kind == "person" || kind == "individual",
			Names:  append([]string{get("name")}, strings.Split(get("aliases"), ";")...),
		}
		if err := add(e); err != nil {
			return err
		}
	}
}
