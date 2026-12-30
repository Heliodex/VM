package fast

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// A match of numbers and strings is not checked by looking at each earlier arm, so these are its cases.

// l3Arms is a match whose arms are mostly numbers, or mostly strings, with what is checked the other way among them.
func l3Arms(r *rand.Rand) string {
	of, literals := "Int", []string{"0", "1", "2", "3", "-1", "'a'", "97"}
	if r.IntN(2) == 0 {
		of, literals = "Str", []string{`""`, `"a"`, `"b"`, `"ab"`}
	}

	literal := func() string {
		return literals[r.IntN(len(literals))]
	}

	var b strings.Builder

	fmt.Fprintf(&b, "f : %s -> Int\nf n =\n\tmatch n\n", of)

	for range 1 + r.IntN(8) {
		p := literal()

		switch r.IntN(12) {
		case 0:
			p = "_"
		case 1:
			p = "m"
		case 2:
			p += " | " + literal()
		case 3:
			p = "(" + p + ") as m"
		case 4:
			p += " as m"
		}

		if r.IntN(6) == 0 {
			p += " if 1 > 0"
		}

		fmt.Fprintf(&b, "\t\t%s => 1\n", p)
	}

	if r.IntN(4) > 0 {
		b.WriteString("\t\t_ => 0\n")
	}

	return b.String()
}

func TestL3LiteralArms(t *testing.T) {
	t.Parallel()

	for source, want := range map[string]string{
		"f : Int -> Int\nf n =\n\tmatch n\n\t\t1 => 1\n\t\t2 => 2\n\t\t1 => 3\n\t\t_ => 0\n": "line 6, column 3: this arm is never reached",
		"f : Str -> Int\nf n =\n\tmatch n\n\t\t\"a\" => 1\n\t\t(\"a\") as m => 2\n\t\t_ => 0\n": "line 5, column 3: this arm is never reached",
		"f : Int -> Int\nf n =\n\tmatch n\n\t\t1 => 1\n\t\t2 => 2\n": "match does not cover _",
		"f : Int -> Int\nf n =\n\tmatch n\n\t\t_ => 1\n\t\t2 => 2\n": "line 5, column 3: this arm is never reached",
		"f : Int\nf = 1\ng : Int\ng = 1\nf : Int\nf = 2\n": "f is defined twice",
	} {
		_, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, not %q", source, err, want)
		}
	}

	c := newL3Checking(t)
	r := rand.New(rand.NewPCG(21, 22))

	for i := range 100 {
		c.source(fmt.Sprintf("arms %d", i), l3Arms(r))
	}

	c.workers.wait()

	if c.checked < 20 || c.refused < 20 || c.unparsed > 40 {
		t.Errorf("%d checked, %d refused, %d not parsed", c.checked, c.refused, c.unparsed)
	}
}
