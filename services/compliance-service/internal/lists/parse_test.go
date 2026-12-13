package lists

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// Short pieces of the published files, in their real structure.
var samples = map[string]struct {
	in   string
	want []Entry
}{
	FormatUN: {`<CONSOLIDATED_LIST dateGenerated="2026-12-12"><INDIVIDUALS><INDIVIDUAL><DATAID>1</DATAID><FIRST_NAME>GASTON</FIRST_NAME><SECOND_NAME>IYAMUREMYE</SECOND_NAME>
<UN_LIST_TYPE>DRC</UN_LIST_TYPE><REFERENCE_NUMBER>CDi.003</REFERENCE_NUMBER>
<INDIVIDUAL_ALIAS><QUALITY>Low</QUALITY><ALIAS_NAME>Rumuli</ALIAS_NAME></INDIVIDUAL_ALIAS>
<INDIVIDUAL_ALIAS><QUALITY>Good</QUALITY><ALIAS_NAME>Victor Rumuri</ALIAS_NAME></INDIVIDUAL_ALIAS>
<INDIVIDUAL_DATE_OF_BIRTH><TYPE_OF_DATE>BETWEEN</TYPE_OF_DATE><FROM_YEAR>1948</FROM_YEAR><TO_YEAR>1950</TO_YEAR></INDIVIDUAL_DATE_OF_BIRTH></INDIVIDUAL></INDIVIDUALS>
<ENTITIES><ENTITY><DATAID>2</DATAID><FIRST_NAME>ADF</FIRST_NAME><UN_LIST_TYPE>DRC</UN_LIST_TYPE><REFERENCE_NUMBER>CDe.001</REFERENCE_NUMBER></ENTITY></ENTITIES></CONSOLIDATED_LIST>`,
		[]Entry{{Ref: "CDi.003", Person: true, Programme: "DRC", Names: []string{"GASTON IYAMUREMYE", "Victor Rumuri"}, BirthYears: []int{1948, 1949, 1950}},
			{Ref: "CDe.001", Programme: "DRC", Names: []string{"ADF"}}}},
	FormatOFAC: {`<sdnList xmlns="https://example/XML"><publshInformation><Record_Count>1</Record_Count></publshInformation><sdnEntry><uid>2674</uid><firstName>Abu</firstName><lastName>ABBAS</lastName>
<sdnType>Individual</sdnType><programList><program>SDGT</program></programList><akaList><aka><category>strong</category><lastName>ZAYDAN</lastName><firstName>Muhammad</firstName></aka>
<aka><category>weak</category><lastName>ABBAS</lastName></aka></akaList>
<dateOfBirthList><dateOfBirthItem><dateOfBirth>10 Dec 1948</dateOfBirth></dateOfBirthItem><dateOfBirthItem><dateOfBirth>1950 to 1952</dateOfBirth></dateOfBirthItem></dateOfBirthList></sdnEntry></sdnList>`,
		[]Entry{{Ref: "2674", Person: true, Programme: "SDGT", Names: []string{"Abu ABBAS", "Muhammad ZAYDAN"}, BirthYears: []int{1948, 1950, 1951, 1952}}}},
	FormatEU: {`<export xmlns="http://eu.europa.ec/fpi/fsd/export"><sanctionEntity euReferenceNumber="EU.27.28" logicalId="13"><regulation programme="IRQ"/><subjectType code="person"/>
<nameAlias firstName="Saddam" lastName="Hussein" wholeName="Saddam Hussein Al-Tikriti" strong="true"/><nameAlias firstName="Abu" lastName="Ali" wholeName="" strong="true"/>
<birthdate birthdate="1937-04-28" year="1937"/></sanctionEntity></export>`,
		[]Entry{{Ref: "EU.27.28", Person: true, Programme: "IRQ", Names: []string{"Saddam Hussein Al-Tikriti", "Abu Ali"}, BirthYears: []int{1937}}}},
	FormatUK: {`<Designations><Designation><UniqueID>AFG0006</UniqueID><Names><Name><Name1>MOHAMMAD</Name1><Name2>HASSAN</Name2><Name6>AKHUND</Name6><NameType>Primary Name</NameType></Name></Names>
<NonLatinNames><NonLatinName><NameNonLatinScript>محمد حسن آخوند </NameNonLatinScript></NonLatinName></NonLatinNames><RegimeName>Afghanistan</RegimeName><IndividualEntityShip>Individual</IndividualEntityShip>
<IndividualDetails><Individual><DOBs><DOB>dd/mm/1945</DOB><DOB>dd/mm/1946</DOB></DOBs></Individual></IndividualDetails></Designation></Designations>`,
		[]Entry{{Ref: "AFG0006", Person: true, Programme: "Afghanistan", Names: []string{"MOHAMMAD HASSAN AKHUND", "محمد حسن آخوند"}, BirthYears: []int{1945, 1946}}}},
	FormatCSV: {"\ufeffid,schema,name,aliases,birth_date,dataset\nQ1,Person,Jane Doe,J. Doe;Jane D,1970-05-01;1971,peps\nQ2,Company,Acme,,,x\n",
		[]Entry{{Ref: "Q1", Person: true, Programme: "peps", Names: []string{"Jane Doe", "J. Doe", "Jane D"}, BirthYears: []int{1970, 1971}},
			{Ref: "Q2", Programme: "x", Names: []string{"Acme"}}}},
}

func TestParse(t *testing.T) {
	for format, s := range samples {
		got, err := Parse(format, strings.NewReader(s.in))
		if err != nil || !reflect.DeepEqual(got, s.want) {
			t.Errorf("%s:\n got %+v (%v)\nwant %+v", format, got, err, s.want)
		}
	}
}

func TestParseRefusesWhatItCannotRead(t *testing.T) {
	for format, s := range samples {
		half := s.in[:len(s.in)*2/3]
		if format == FormatCSV {
			half = s.in + "Q3,\"Person"
		}
		for name, in := range map[string]string{"half a file": half, "nothing": "", "a web page": "<html><body>Maintenance</body></html>"} {
			if _, err := Parse(format, strings.NewReader(in)); !errors.Is(err, ErrFormat) {
				t.Errorf("%s: %s was accepted (%v)", format, name, err)
			}
		}
	}
	if _, err := Parse("PDF", strings.NewReader("x")); !errors.Is(err, ErrFormat) {
		t.Error("an unknown format was accepted")
	}
}
