package fast

import (
	"strings"
	"testing"
)

// L3 has no shadowing: a name is not bound while it already means something.
func TestL3Shadowing(t *testing.T) {
	t.Parallel()

	const top = "x : Int\nx = 1\n\n"

	refused := []struct {
		name, source, want string
	}{
		{"a parameter over a definition", top + "f : Int -> Int\nf x = x\n", "line 5, column 3: x is already a top-level definition"},
		{"a definition further down", "f : Int -> Int\nf g = g\n\ng : Int\ng = 1\n", "line 2, column 3: g is already a top-level definition"},
		{"the definition's own name", "f : Int -> Int\nf f = f\n", "line 2, column 3: f is already a top-level definition"},
		{"a let over a definition", top + "f : Int\nf =\n\tlet x = 2\n\tx\n", "line 6, column 6: x is already a top-level definition"},
		{"a let over a parameter", "f : Int -> Int\nf n =\n\tlet n = n + 1\n\tn\n", "line 3, column 6: n is already a local"},
		{"a let over a let", "f : Int\nf =\n\tlet a = 1\n\tlet (a, b) = (a, 2)\n\ta + b\n", "line 4, column 7: a is already a local"},
		{"a lambda over a local", "f : Int -> Int\nf n = (\\n -> n) 1\n", "line 2, column 9: n is already a local"},
		{"a lambda in a lambda", "f : Int\nf = (\\a -> (\\a -> a) a) 1\n", "line 2, column 14: a is already a local"},
		{"a lambda over a definition", top + "f : Int\nf = (\\x -> x) 2\n", "line 5, column 7: x is already a top-level definition"},
		{"an arm over a local", "f : Option Int -> Int -> Int\nf o n =\n\tmatch o\n\t\tSome n => n\n\t\tNone => n\n", "line 4, column 8: n is already a local"},
		{"an alternative over a local", "f : (Int, Int) -> Int -> Int\nf p n =\n\tmatch p\n\t\t(0, n) | (n, _) => n\n", "line 4, column 7: n is already a local"},
		{"as over a local", "f : [Int] -> Int -> [Int]\nf xs n =\n\tmatch xs\n\t\t(_ :: _) as n => n\n\t\t[] => []\n", "line 4, column 15: n is already a local"},
		{"a punned field over a local", "type P = { n : Int }\n\nf : P -> Int -> Int\nf p n =\n\tlet P { n } = p\n\tn\n", "line 5, column 10: n is already a local"},
		{"a punned field over a definition", "type P = { x : Int }\n\n" + top + "f : P -> Int\nf (P { x }) = x\n", "line 7, column 8: x is already a top-level definition"},
		{"a test's variable", top + "test for x : Int\n\tx == x\n", "line 4, column 10: x is already a top-level definition"},
		{"a lambda in a test", "test for n : Int\n\t(\\n -> n) 1 == n\n", "line 2, column 4: n is already a local"},
		{"a local not", "f : Bool -> Bool\nf not = not\n", "line 2, column 3: not is already a built-in value"},
		{"a definition of not", "not : Bool -> Bool\nnot b = b\n", "line 1, column 1: not is already a built-in value"},
	}

	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			_, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3")
			if err == nil || !strings.Contains(err.Error(), "a.l3: "+c.want+": a name may not be shadowed") {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}

	// Scopes beside one another may use a name again, a name is not in scope in the value it is bound to, and fields are apart from values.
	accepted := `pub(all) type P = { f : Int, g : Int }

f : Option Int -> Option Int -> Int
f a b =
	let c =
		match a
			Some n => n
			None => 0
	let d =
		match b
			Some n => n
			None => 0
	c + d + (\n -> n) 1 + (\n -> n) 2

g : Int -> Int
g i = i

test f (Some 1) (Some 2) == 6
test g 3 == 3
test (\y -> y) 1 == 1
test (\y -> y) 2 == 2
test for n : Int
	n == n
test for n : Int
	n == n

h : Int
h =
	let k = (\k -> k + 1) 1
	k

test h == 2
`
	c, err := compileL3(t, files(map[string]string{"a.l3": accepted}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	for i, test := range c.Tests {
		if o := c.Test(i); !Passed(o) {
			t.Errorf("line %d: %s %s", test.Line, o.Status, o.Message)
		}
	}
}
