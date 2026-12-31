package fast

import (
	"strings"
	"testing"
)

// What is written and not used is an error (../l3/SPEC.md, "Unused things").
func TestL3Unused(t *testing.T) {
	t.Parallel()

	const reached = "is never used: nothing that is pub, main or a test reaches it"

	bound := func(line, column, name string) string {
		return "line " + line + ", column " + column + ": " + name + " is never used: write _ in its place, or leave it out"
	}

	refused := []struct {
		name, source, want string
	}{
		{"a use", "use list\npub x : Int\nx = 1\n", "line 1, column 1: nothing of list is used: take this use out"},
		{"a definition", "f : Int\nf = 1\n", "line 1, column 1: f " + reached},
		{"a definition that calls itself", "f : Int -> Int\nf n = f n\n", "line 1, column 1: f " + reached},
		{"two that call each other", "f : Int -> Int\nf n = g n\ng : Int -> Int\ng n = f n\n", "line 1, column 1: f " + reached},
		{"a main that is not pub", "main : Str -> Str\nmain t = t\n", "line 1, column 1: main " + reached},
		{"a type", "type T = A\n", "line 1, column 1: type T " + reached},
		{"a type that only refers to itself", "type T = A | B T\n", "line 1, column 1: type T " + reached},
		{"an alias", "alias A = Int\n", "line 1, column 1: alias A " + reached},
		{"a parameter", "pub f : Int -> Int\nf n = 1\n", bound("2", "3", "n")},
		{"a lambda's parameter", "pub f : Int\nf = (\\n -> 1) 2\n", bound("2", "7", "n")},
		{"a let", "pub f : Int\nf =\n\tlet a = 1\n\t2\n", bound("3", "6", "a")},
		{"a part of a tuple", "pub f : Int\nf =\n\tlet (a, b) = (1, 2)\n\ta\n", bound("3", "10", "b")},
		{"an arm's name", "pub f : Option Int -> Int\nf o =\n\tmatch o\n\t\tSome n => 1\n\t\tNone => 0\n", bound("4", "8", "n")},
		{"a name after as", "pub f : [Int] -> Int\nf (_ as xs) = 1\n", bound("2", "9", "xs")},
		{"a punned field", "pub(all) type P = { x : Int }\npub f : P -> Int\nf (P { x }) = 1\n", bound("3", "8", "x")},
		{"a name that starts with _", "pub f : Int -> Int\nf _n = 1\n", bound("2", "3", "_n")},
		{"a test's variable", "test for n : Int\n\tTrue\n", "line 1, column 10: the test's variable n is never used: leave it out"},
		{"a mark's new value", "g : Int -> (Int, Int)\ng n = (n, n)\npub f : Int -> Int\nf n =\n\tlet a = g @n\n\ta\n", "line 5, column 12: the new n that @n binds is never used"},
		{"a constructor", "type T = A | B\ntest A is A\n", "line 1, column 14: the constructor B is never built"},
		{"a constructor only matched", "type T = A | B\npub f : Int\nf =\n\tmatch A\n\t\tA => 1\n\t\tB => 2\n", "line 1, column 14: the constructor B is never built"},
		{"a constructor of a pub type", "pub type T = A | B\ntest A is A\n", "line 1, column 18: the constructor B is never built"},
		{"a record", "type R = { a : Int }\npub f : Int\nf =\n\tlet g = \\(R { a }) -> a\n\tlet _ = g\n\t1\n", "line 1, column 1: the record R is never built"},
		{"a field", "type R = { a : Int, b : Int }\ntest (R { a = 1, b = 2 }).a == 1\n", "line 1, column 21: the field b of R is never read"},
		{"a field only compared", "type R = { a : Int }\ntest R { a = 1 } == R { a = 1 }\n", "line 1, column 12: the field a of R is never read"},
		{"a field only copied", "type R = { a : Int, b : Int }\ntest { R { a = 1, b = 2 } with b = 3 }.b == 3\n", "line 1, column 12: the field a of R is never read"},
		{"a field matched with _", "type R = { a : Int }\ntest R { a = 1 } is R { a = _ }\n", "line 1, column 12: the field a of R is never read"},
		{"another record's field of the name", "type R = { a : Int }\ntype S = { a : Int }\ntest (R { a = 1 }).a == 1 and S { a = 1 } == S { a = 1 }\n", "line 2, column 12: the field a of S is never read"},
		{"a field of a pub type", "pub type R = { a : Int }\npub r : R\nr = R { a = 1 }\n", "line 1, column 16: the field a of R is never read"},
		{"a type's parameter", "pub type T a = A\n", "line 1, column 1: the parameter a of T is never used: no value of T holds one"},
		{"a record's parameter", "pub(all) type P a = { x : Int }\n", "line 1, column 1: the parameter a of P is never used"},
		{"an alias's parameter", "pub alias A a = Int\n", "line 1, column 1: the parameter a of A is never used"},
		{"a parameter only passed to itself", "pub(all) type T a = N | M (T a)\n", "the parameter a of T is never used"},
		{"a parameter only passed round", "pub(all) type T a = N | M (U a)\npub(all) type U b = K (T b)\n", "line 1, column 1: the parameter a of T is never used"},
		{"a parameter passed to one that drops it", "pub(all) type T a = N | M (U a)\npub(all) type U b = K\n", "line 1, column 1: the parameter a of T is never used"},
		{"a type error comes first", "f : Int\nf = 1\npub g : Int\ng = \"\"\n", "line 4, column 5: expected Int, but this is Str"},
	}

	for _, c := range refused {
		_, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.name, err, c.want)
		}
	}

	// The unused things of a file used are reported with its name.
	_, err := compileL3(t, files(map[string]string{"a.l3": "use b\npub x : Int\nx = b.y\n", "b.l3": "pub y : Int\ny = 1\nz : Int\nz = 2\n"}), "a.l3")
	if err == nil || !strings.Contains(err.Error(), "b.l3: line 3, column 1: z "+reached) {
		t.Error(err)
	}

	accepted := []struct{ name, source string }{
		{"a use by a test only", "f : Int\nf = 1\ntest f == 1\n"},
		{"what pub leads to", "type T = A\nalias I = Int\nf : I -> Int\nf n =\n\tlet _ = A\n\tn\npub g : Int\ng = f 1\n"},
		{"a pub definition nobody calls", "pub f : Int\nf = 1\n"},
		{"the constructors and fields of a pub(all) type", "pub(all) type T = A | B\npub(all) type R = { a : Int }\n"},
		{"constructors that a property makes", "type T = A | B Int\ntest for t : (T)\n\tt == t\n"},
		{"a field read by a dot", "type R = { a : Int }\ntest (R { a = 1 }).a == 1\n"},
		{"a field read by a pattern that tests it", "type R = { a : Int }\ntest R { a = 1 } is R { a = 1 }\n"},
		{"a mark whose new value is read", "g : Int -> (Int, Int)\ng n = (n, n)\npub f : Int -> (Int, Int)\nf n =\n\tlet a = g @n\n\t(a, n)\n"},
		{"a parameter held through another type", "pub(all) type T a = N | M (U a)\npub(all) type U b = K b | J (T b)\n"},
		{"a parameter held by a function, a list, a map or a built-in", "pub(all) type F a b c d = F (a -> Int) [b] (Map Str c) (Option d)\n"},
		{"_ for what is not needed", "pub f : (Int, Int) -> Int\nf (a, _) = a\n"},
	}

	for _, c := range accepted {
		if _, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3"); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}
