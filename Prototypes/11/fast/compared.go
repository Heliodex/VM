package fast

import (
	"strings"
	"unicode/utf8"

	"proto11/fast/machine"
)

// What a failed test says of the comparison that was False (../l3/SPEC.md section 7). The checker gives with each test where the comparisons are that make its value, and their types (check/shown.l3); the code of one that is False gives its number and the values of its sides, which are written here.
type (
	// Compared is the comparison of a failed test: where its operator is, and its two sides, each with what it is in the comparison or chain.
	Compared struct {
		Line, Column int
		// Alone is whether the test has no other comparison that could have failed.
		Alone bool
		Names, Values [2]string
		// Differ is the first character, from 1, at which two values that are shown cut differ, or 0.
		Differ int
	}

	site struct {
		at int
		// part is 0 for a comparison alone, 1 for the first of a chain and 2 for the second.
		part int
		type_ *genType
	}

	// comparisons are those of one test, by the numbers their code gives, and the definitions their values are written by.
	comparisons struct {
		sites map[int]site
		writer *property
	}
)

const (
	// maxShown is the most characters of a value that are shown, shownBefore how many of them come before the first that differs, and maxWritten the most parts of a value that are written to find it.
	maxShown = 200
	shownBefore = 60
	maxWritten = 1 << 16
	// maxShownDepth is the deepest that a value is written.
	maxShownDepth = 200
)

var sideNames = [...][2]string{
	{"left", "right"},
	{"left", "middle"},
	{"middle", "right"},
}

// readComparisons reads the sites and definitions of the checker's Prop, and gives nil for a test with none.
func readComparisons(sites, defs machine.Value) *comparisons {
	items := listOf(sites)
	if len(items) == 0 {
		return nil
	}

	c := &comparisons{
		sites: {},
		writer: {
			defs: readDefs(defs),
		},
	}

	for _, item := range items {
		// core.l3's Site: number, position, part, type.
		parts := fieldsOf(item, 4)
		s := site{
			at: numberOf(parts[1]),
			part: numberOf(parts[2]),
			type_: readGenType(parts[3]),
		}

		if s.part < 0 || s.part >= len(sideNames) {
			shapef("a comparison is part %d of a chain", s.part)
		}

		c.sites[numberOf(parts[0])] = s
	}

	return c
}

// clip gives a value of at most maxShown characters as it is, and of a longer one that many from start on, with … for what is left out.
func clip(text []rune, start int) string {
	if len(text) <= maxShown {
		return string(text)
	}

	start = max(0, min(start, len(text)-1))
	end := min(len(text), start+maxShown)
	out := string(text[start:end])

	if start > 0 {
		out = "…" + out
	}

	if end < len(text) {
		out += "…"
	}

	return out
}

// shortened makes two values short enough to read. Where one is too long, both are shown from a little before where they first differ, and differ is that character.
func shortened(a, b string) (out [2]string, differ int) {
	if utf8.RuneCountInString(a) <= maxShown && utf8.RuneCountInString(b) <= maxShown {
		return [2]string{a, b}, 0
	}

	x, y := []rune(a), []rune(b)

	var same int
	for same < len(x) && same < len(y) && x[same] == y[same] {
		same++
	}

	if a != b {
		differ = same + 1
	}

	return [2]string{clip(x, same-shownBefore), clip(y, same-shownBefore)}, differ
}

// Compared is what the i'th test compared when its outcome o is that of a comparison that was False, and else nil.
func (c *Compiled) Compared(i int, o machine.Outcome) (out *Compared, err error) {
	known := c.Tests[i].compared
	if known == nil || o.Status != "value" {
		return nil, nil
	}

	items, ok := machine.Items(o.Value)
	if !ok {
		return nil, nil
	}

	defer recoverShape(&err)

	if len(items) != 3 {
		shapef("a failed comparison is %d values", len(items))
	}

	s, ok := known.sites[numberOf(items[0])]
	if !ok {
		shapef("there is no comparison %d", numberOf(items[0]))
	}

	var written [2]string

	for j, v := range items[1:] {
		w := &writer{
			p: known.writer,
			room: maxWritten,
			depth: maxShownDepth,
		}
		written[j] = strings.ReplaceAll(w.write(v, s.type_, false), "\n", `\n`)
	}

	values, differ := shortened(written[0], written[1])

	return {
		Line: s.at / positionLines,
		Column: s.at % positionLines,
		Alone: len(known.sites) == 1,
		Names: sideNames[s.part],
		Values: values,
		Differ: differ,
	}, nil
}
