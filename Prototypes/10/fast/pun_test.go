package fast

import (
	"strings"
	"testing"
)

// A field's name alone, in building a record or after with, is name = name.
func TestFieldShorthand(t *testing.T) {
	t.Parallel()

	const other = "pub(all) type Point = { x : Int, y : Int }\n"
	const header = "use other\ntype P = { x : Int, y : Int }\nx : Int\nx = 1\ny : Int\ny = 2\np : P\np = P { x, y }\n"

	for _, test := range []string{
		"test p == P { x = 1, y = 2 }",
		"test (\\x -> P { x, y = x }) 5 == P { x = 5, y = 5 }",
		"test (\\y -> P { x = y, y }) 5 == P { x = 5, y = 5 }",
		"test other.Point { x, y } == other.Point { x = 1, y = 2 }",
		"test (\\x -> { p with x }) 9 == P { x = 9, y = 2 }",
		"test (\\y -> { p with x = 3, y }) 9 == P { x = 3, y = 9 }",
	} {
		c, err := compileL3(t, files({
			"a.l3": header + test + "\n",
			"other.l3": other,
		}), "a.l3")
		if err != nil {
			t.Errorf("%s: %v", test, err)
		} else if o := c.Test(0); !Passed(o) {
			t.Errorf("%s: %s %v", test, o.Status, o.Value)
		}
	}

	for _, c := range []struct{ test, want string }{
		{"test P { x, z } == p", "P has no field z"},
		{"test P { x } == p", "P needs the field y"},
		{"q : Int -> P\nq n = P { x, y, n }", "P has no field n"},
		{"type Q = { z : Int }\nq : Q\nq = Q { z }", "line 11, column 9: z is not defined"},
	} {
		_, err := compileL3(t, files({
			"a.l3": header + c.test + "\n",
			"other.l3": other,
		}), "a.l3")

		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.test, err, c.want)
		}
	}
}
