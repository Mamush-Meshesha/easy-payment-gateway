// Package names compares people's and companies' names the way sanctions
// screening needs it: without accents, word order, titles and the many
// spellings of the same name.
package names

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Words that say nothing about who it is.
var ignored = set("al el ul ibn bin bint ould wuld mr mrs ms dr eng sheikh shaikh haji hajj mullah maulvi " +
	"ltd limited llc plc inc incorporated corp corporation co company sa sarl sas gmbh pty ooo oao zao jsc pjsc fze the and of")

// Spellings of the same name, which are too far apart to match by letters.
var same = variants(
	"mohamed muhammad mohammad mohammed muhammed mohamad muhamed muhamad mahamed mohamud mehmed mehmet",
	"ahmed ahmad achmad ahmet",
	"yusuf youssef yousef yousuf yusef joseph",
	"hussein husayn hussain husain hossein hussien hosain",
	"hassan hasan",
	"ibrahim ebrahim abraham ibrahima",
	"abdallah abdullah abdulla abdellah",
	"osman uthman othman usman",
	"omar umar omer",
	"ali aly",
	"said saeed sayed sayyid saeid",
	"khalid khaled halid",
	"jamal gamal jemal djamal",
)

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

func variants(groups ...string) map[string]string {
	m := map[string]string{}
	for _, g := range groups {
		words := strings.Fields(g)
		for _, w := range words {
			m[fold(w)] = fold(words[0])
		}
	}
	return m
}

var longVowels = strings.NewReplacer("ee", "i", "oo", "u", "ou", "u")

// fold writes long vowels and doubled letters one way: Jameel = Jamil, Hassan = Hasan.
func fold(w string) string {
	var b strings.Builder
	var last rune
	for _, r := range longVowels.Replace(w) {
		if r != last || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
		last = r
	}
	return b.String()
}

// Tokens are the words of a name that count, in one spelling.
func Tokens(name string) []string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(strings.ToLower(name)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r), r == '\'', r == '’', r == '`', r == 'ʿ', r == 'ʾ', r == '.':
			// accents and apostrophes join: O'Neil = ONeil, S.A. = SA
		default:
			b.WriteByte(' ')
		}
	}
	all := strings.Fields(b.String())
	out := make([]string, 0, len(all))
	for _, w := range all {
		if ignored[w] {
			continue
		}
		w = fold(w)
		if s, ok := same[w]; ok {
			w = s
		}
		out = append(out, w)
	}
	if len(out) == 0 { // only such words: then they are the name
		return all
	}
	return out
}

// minWord is how alike two words must be to count as the same one.
const minWord = 0.88

// Containment: one name within the other, "Saddam Hussein" in "Saddam Hussein
// Al-Tikriti". Two words say less than three, as many people share them.
const (
	within3 = 0.95
	within2 = 0.86
)

// Score says how alike two names are, 0 to 100, whatever the order of words.
func Score(a, b []string) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	used := make([]bool, len(b))
	var sum float64
	matched := 0
	for _, w := range a {
		best, at := 0.0, -1
		for j, v := range b {
			if used[j] {
				continue
			}
			if s := jaroWinkler(w, v); s > best {
				best, at = s, j
			}
		}
		if best >= minWord {
			used[at] = true
			sum += best
			matched++
		}
	}
	score := 2 * sum / float64(len(a)+len(b))
	if matched == len(a) && len(a) >= 2 && len(b) > len(a) {
		factor := within2
		if len(a) >= 3 {
			factor = within3
		}
		score = max(score, factor*sum/float64(len(a)))
	}
	return int(score*100 + 0.5)
}

// jaroWinkler is 1 for equal words and 0 for words with nothing in common.
func jaroWinkler(a, b string) float64 {
	if a == b {
		return 1
	}
	s, t := []rune(a), []rune(b)
	if len(s) > len(t) {
		s, t = t, s
	}
	if len(s) == 0 || len(t) > 2*len(s) {
		return 0
	}
	window := max(len(t)/2-1, 0)
	var sb, tb [64]bool
	if len(t) > len(tb) {
		return 0
	}
	m := 0
	for i, r := range s {
		for j := max(0, i-window); j < min(len(t), i+window+1); j++ {
			if !tb[j] && t[j] == r {
				sb[i], tb[j] = true, true
				m++
				break
			}
		}
	}
	if m == 0 {
		return 0
	}
	half, k := 0, 0
	for i := range s {
		if !sb[i] {
			continue
		}
		for !tb[k] {
			k++
		}
		if s[i] != t[k] {
			half++
		}
		k++
	}
	fm := float64(m)
	jaro := (fm/float64(len(s)) + fm/float64(len(t)) + (fm-float64(half)/2)/fm) / 3
	prefix := 0
	for prefix < min(4, len(s)) && s[prefix] == t[prefix] {
		prefix++
	}
	return jaro + float64(prefix)*0.1*(1-jaro)
}

// Index finds the names like a given one among many.
type Index struct {
	names    [][]string       // tokens
	owner    []int            // what each name belongs to
	postings map[string][]int // token → names
	byLen    map[int][]string // tokens by length
}

func NewIndex() *Index {
	return &Index{postings: map[string][]int{}, byLen: map[int][]string{}}
}

// Add puts a name of owner in the index. Names without words are left out.
func (x *Index) Add(name string, owner int) {
	tokens := Tokens(name)
	if len(tokens) == 0 {
		return
	}
	id := len(x.names)
	x.names, x.owner = append(x.names, tokens), append(x.owner, owner)
	for _, t := range tokens {
		list, known := x.postings[t]
		if !known {
			n := len([]rune(t))
			x.byLen[n] = append(x.byLen[n], t)
		}
		if len(list) == 0 || list[len(list)-1] != id {
			x.postings[t] = append(list, id)
		}
	}
}

// Find returns the best score of each owner that reaches minScore.
func (x *Index) Find(name string, minScore int) map[int]int {
	query := Tokens(name)
	if len(query) == 0 {
		return nil
	}
	// Names that share enough words with the query, each word counted once.
	hits := map[int]int{}
	for _, q := range query {
		seen := map[int]bool{}
		n := len([]rune(q))
		for l := (n + 1) / 2; l <= 2*n; l++ {
			for _, t := range x.byLen[l] {
				if jaroWinkler(q, t) < minWord {
					continue
				}
				for _, id := range x.postings[t] {
					if !seen[id] {
						seen[id] = true
						hits[id]++
					}
				}
			}
		}
	}
	found := map[int]int{}
	for id, n := range hits {
		// One shared word only matters when one of the names has no other.
		if n < 2 && len(query) > 1 && len(x.names[id]) > 1 {
			continue
		}
		if s := Score(query, x.names[id]); s >= minScore && s > found[x.owner[id]] {
			found[x.owner[id]] = s
		}
	}
	return found
}
