package fast

import (
	"strings"
	"testing"
)

// / and % (../l3/SPEC.md, "Operators"): an Int by a number that is not 0, and otherwise a result.
func TestL3Divisors(t *testing.T) {
	t.Parallel()

	const head = "pub n : Int\nn = 2\n"

	for _, c := range []struct{ body, want string }{
		{"pub f : Int -> Int\nf x = x / 2 + x % -2\n", ""},
		{"pub f : Int -> Int\nf x = x / -0002\n", ""},
		{"pub f : Int -> Result Int Str\nf x = x / n\n", ""},
		{"pub f : Int -> Result Int Str\nf x = x / (2)\n", ""},
		{"pub f : Int -> Result Int Str\nf x = x % (0)\n", ""},
		{"pub f : Int -> Result Int Str\nf x = x / -(2)\n", ""},
		{"pub f : Int -> Result Int Str\nf x = x / 'a'\n", ""},
		{"pub f : Int -> Result Int Str\nf x = x / (1 + 1)\n", ""},
		{"pub f : Int -> Int\nf x = x / 0\n", "line 4, column 11: / by 0 always fails"},
		{"pub f : Int -> Result Int Str\nf x = x % -0\n", "line 4, column 11: % by 0 always fails"},
		{"pub f : Int -> Int\nf x = x / n\n", "expected Int, but this is Result"},
		{"pub f : Int -> Result Int Str\nf x = x / 2\n", "expected Result Int Str, but this is Int"},
		{"pub f : Int -> Option Int\nf x = Some ((x / 2)?)\n", "? takes a Result or an Option, not Int"},
	} {
		_, err := compileL3(t, files(map[string]string{"a.l3": head + c.body}), "a.l3")

		switch {
		case c.want == "" && err != nil:
			t.Errorf("%q: %v", c.body, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%q: %v, not %s", c.body, err, c.want)
		}
	}
}
