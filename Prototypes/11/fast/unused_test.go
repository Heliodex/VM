package fast

import (
	"strings"
	"testing"
)

// What is written and not used is an error (../l3/SPEC.md, "Unused things").
func TestL3Unused(t *testing.T) {
	const reached = "is never used: nothing that is pub, main or a test reaches it"

	t.Parallel()

	bound := func(line, column, name string) string {
		return "line " + line + ", column " + column + ": " + name + " is never used: write _ in its place, or leave it out"
	}
	refused := []struct {
		name, source, want string
	}{
		{
			name: "a use",
			source: "use list\npub x : Int\nx = 1\n",
			want: "line 1, column 1: nothing of list is used: take this use out",
		},
		{
			name: "a definition",
			source: "f : Int\nf = 1\n",
			want: "line 1, column 1: f " + reached,
		},
		{
			name: "a definition that calls itself",
			source: "f : Int -> Int\nf n = f n\n",
			want: "line 1, column 1: f " + reached,
		},
		{
			name: "two that call each other",
			source: "f : Int -> Int\nf n = g n\ng : Int -> Int\ng n = f n\n",
			want: "line 1, column 1: f " + reached,
		},
		{
			name: "a main that is not pub",
			source: "main : Str -> Str\nmain t = t\n",
			want: "line 1, column 1: main " + reached,
		},
		{
			name: "a type",
			source: "type T = A\n",
			want: "line 1, column 1: type T " + reached,
		},
		{
			name: "a type that only refers to itself",
			source: "type T = A | B T\n",
			want: "line 1, column 1: type T " + reached,
		},
		{
			name: "an alias",
			source: "alias A = Int\n",
			want: "line 1, column 1: alias A " + reached,
		},
		{
			name: "a parameter",
			source: "pub f : Int -> Int\nf n = 1\n",
			want: bound("2", "3", "n"),
		},
		{
			name: "a lambda's parameter",
			source: "pub f : Int\nf = (\\n -> 1) 2\n",
			want: bound("2", "7", "n"),
		},
		{
			name: "a let",
			source: "pub f : Int\nf =\n\tlet a = 1\n\t2\n",
			want: bound("3", "6", "a"),
		},
		{
			name: "a part of a tuple",
			source: "pub f : Int\nf =\n\tlet (a, b) = (1, 2)\n\ta\n",
			want: bound("3", "10", "b"),
		},
		{
			name: "an arm's name",
			source: "pub f : Option Int -> Int\nf match\n\tSome n => 1\n\tNone => 0\n",
			want: bound("3", "7", "n"),
		},
		{
			name: "a name after as",
			source: "pub f : [Int] -> Int\nf (_ as xs) = 1\n",
			want: bound("2", "9", "xs"),
		},
		{
			name: "a punned field",
			source: "pub(all) type P = {\n\tx : Int,\n}\npub f : P -> Int\nf (P { x }) = 1\n",
			want: bound("5", "8", "x"),
		},
		{
			name: "a name that starts with _",
			source: "pub f : Int -> Int\nf _n = 1\n",
			want: bound("2", "3", "_n"),
		},
		{
			name: "a test's variable",
			source: "test for n : Int\n\tTrue\n",
			want: "line 1, column 10: the test's variable n is never used: leave it out",
		},
		{
			name: "a mark's new value",
			source: "g : Int -> (Int, Int)\ng n = (n, n)\npub f : Int -> Int\nf n =\n\tlet a = g @n\n\ta\n",
			want: "line 5, column 12: the new n that @n binds is never used",
		},
		{
			name: "a constructor",
			source: "type T = A | B\ntest T.A is T.A\n",
			want: "line 1, column 14: the constructor T.B is never built",
		},
		{
			name: "a constructor only matched",
			source: "type T = A | B\npub f : Int\nf =\n\tmatch T.A\n\t\tT.A => 1\n\t\tT.B => 2\n",
			want: "line 1, column 14: the constructor T.B is never built",
		},
		{
			name: "a constructor of a pub type",
			source: "pub type T = A | B\ntest T.A is T.A\n",
			want: "line 1, column 18: the constructor T.B is never built",
		},
		{
			name: "a record",
			source: "type R = {\n\ta : Int,\n}\npub f : Int\nf =\n\tlet g = \\(R { a }) -> a\n\tlet _ = g\n\t1\n",
			want: "line 1, column 1: the record R is never built",
		},
		{
			name: "a field",
			source: "type R = {\n\ta : Int,\n\tb : Int,\n}\ntest (R {\n\ta = 1,\n\tb = 2,\n}).a == 1\n",
			want: "line 3, column 2: the field b of R is never read",
		},
		{
			name: "a field only compared",
			source: "type R = {\n\ta : Int,\n}\ntest R {\n\ta = 1,\n} == R {\n\ta = 1,\n}\n",
			want: "line 2, column 2: the field a of R is never read",
		},
		{
			name: "a field only copied",
			source: "type R = {\n\ta : Int,\n\tb : Int,\n}\nr : R\nr = R {\n\ta = 1,\n\tb = 2,\n}\ntest { r with\n\tb = 3,\n}.b == 3\n",
			want: "line 2, column 2: the field a of R is never read",
		},
		{
			name: "a field matched with _",
			source: "type R = {\n\ta : Int,\n\tb : Int,\n}\ntest R {\n\ta = 1,\n\tb = 2,\n} is R { a = _, b = 2 }\n",
			want: "line 2, column 2: the field a of R is never read",
		},
		{
			name: "another record's field of the name",
			source: "type R = {\n\ta : Int,\n}\ntype S = {\n\ta : Int,\n}\ntest (R {\n\ta = 1,\n}).a == 1 and S {\n\ta = 1,\n} == S {\n\ta = 1,\n}\n",
			want: "line 5, column 2: the field a of S is never read",
		},
		{
			name: "a field of a pub type",
			source: "pub type R = {\n\ta : Int,\n}\npub r : R\nr = R {\n\ta = 1,\n}\n",
			want: "line 2, column 2: the field a of R is never read",
		},
		{
			name: "a type's parameter",
			source: "pub type T a = A\n",
			want: "line 1, column 1: the parameter a of T is never used: no value of T holds one",
		},
		{
			name: "a record's parameter",
			source: "pub(all) type P a = {\n\tx : Int,\n}\n",
			want: "line 1, column 1: the parameter a of P is never used",
		},
		{
			name: "an alias's parameter",
			source: "pub alias A a = Int\n",
			want: "line 1, column 1: the parameter a of A is never used",
		},
		{
			name: "a parameter only passed to itself",
			source: "pub(all) type T a = N | M (T a)\n",
			want: "the parameter a of T is never used",
		},
		{
			name: "a parameter only passed round",
			source: "pub(all) type T a = N | M (U a)\npub(all) type U b = K (T b)\n",
			want: "line 1, column 1: the parameter a of T is never used",
		},
		{
			name: "a parameter passed to one that drops it",
			source: "pub(all) type T a = N | M (U a)\npub(all) type U b = K\n",
			want: "line 1, column 1: the parameter a of T is never used",
		},
		{
			name: "a type error comes first",
			source: "f : Int\nf = 1\npub g : Int\ng = \"\"\n",
			want: "line 4, column 5: expected Int, but this is Str",
		},
	}

	for _, c := range refused {
		if _, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.name, err, c.want)
		}
	}

	// The unused things of a file used are reported with its name.
	_, err := compileL3(t, files({
		"a.l3": "use b\npub x : Int\nx = b.y\n",
		"b.l3": "pub y : Int\ny = 1\nz : Int\nz = 2\n",
	}), "a.l3")
	if err == nil || !strings.Contains(err.Error(), "b.l3: line 3, column 1: z "+reached) {
		t.Error(err)
	}

	accepted := []struct {
		name, source string
	}{
		{
			name: "a use by a test only",
			source: "f : Int\nf = 1\ntest f == 1\n",
		},
		{
			name: "what pub leads to",
			source: "type T = A\nalias I = Int\nf : I -> Int\nf n =\n\tlet _ = T.A\n\tn\npub g : Int\ng = f 1\n",
		},
		{
			name: "a pub definition nobody calls",
			source: "pub f : Int\nf = 1\n",
		},
		{
			name: "the constructors and fields of a pub(all) type",
			source: "pub(all) type T = A | B\npub(all) type R = {\n\ta : Int,\n}\n",
		},
		{
			name: "constructors that a property makes",
			source: "type T = A | B Int\ntest for t : (T)\n\tt == t\n",
		},
		{
			name: "a field read by a dot",
			source: "type R = {\n\ta : Int,\n}\ntest (R {\n\ta = 1,\n}).a == 1\n",
		},
		{
			name: "a field read by a pattern that tests it",
			source: "type R = {\n\ta : Int,\n}\ntest R {\n\ta = 1,\n} is R { a = 1 }\n",
		},
		{
			name: "a mark whose new value is read",
			source: "g : Int -> (Int, Int)\ng n = (n, n)\npub f : Int -> (Int, Int)\nf n =\n\tlet a = g @n\n\t(a, n)\n",
		},
		{
			name: "a parameter held through another type",
			source: "pub(all) type T a = N | M (U a)\npub(all) type U b = K b | J (T b)\n",
		},
		{
			name: "a parameter held by a function, a list, a map or a built-in",
			source: "pub(all) type F a b c d = F (a -> Int) [b] (Map Str c) (Option d)\n",
		},
		{
			name: "_ for what is not needed",
			source: "pub f : (Int, Int) -> Int\nf (a, _) = a\n",
		},
	}

	for _, c := range accepted {
		if _, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3"); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}
