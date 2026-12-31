package fast

import (
	"strings"
	"testing"
)

// A match of numbers and strings is not checked by looking at each earlier arm, so these are its cases. testdata/l3expect has more, made at random.
func TestL3LiteralArms(t *testing.T) {
	t.Parallel()

	for source, want := range map[string]string{
		"f : Int\nf = 1\ng : Int\ng = 1\nf : Int\nf = 2\n": "f is defined twice",
		"f : Int -> Int\nf match\n\t1 => 1\n\t2 => 2\n": "match does not cover _",
		"f : Int -> Int\nf match\n\t1 => 1\n\t2 => 2\n\t1 => 3\n\t_ => 0\n": "line 5, column 2: this arm is never reached",
		"f : Int -> Int\nf match\n\t_ => 1\n\t2 => 2\n": "line 4, column 2: this arm is never reached",
		"f : Str -> Int\nf match\n\t\"a\" => 1\n\t(\"a\") as m => 2\n\t_ => 0\n": "line 4, column 2: this arm is never reached",
	} {
		if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, not %q", source, err, want)
		}
	}
}
