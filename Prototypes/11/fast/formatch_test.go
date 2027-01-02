package fast

import (
	"strings"
	"testing"
)

// A definition may end in match in place of its last parameter and of =, and is the only way to write one that only matches it.
func TestL3EndsInMatch(t *testing.T) {
	const (
		only string = "a definition that only matches its last parameter ends in match: write match in place of "
		top string = "only a top-level definition can end in match"
	)

	t.Parallel()

	for _, c := range []struct {
		name, source, want string
	}{
		{
			name: "one parameter named",
			source: "map : (a -> b) -> [a] -> [b]\nmap f match\n\t[] => []\n\tx :: xs => f x :: map f xs\n\ntest map (\\x -> x * 2) [1, 2] == [2, 4]\n",
		},
		{
			name: "none named",
			source: "size : [a] -> Int\nsize match\n\t[] => 0\n\t_ :: xs => 1 + size xs\n\ntest size [1, 2] == 2\n",
		},
		{
			name: "several named, guards, a comment and or-patterns",
			source: "f : Int -> Int -> Int -> Int\nf a b match\n\t; a comment\n\t0 => a\n\tn if n > b => n\n\t1\n\t| 2 => b\n\t_ => a + b\n\ntest f 5 6 0 == 5 and f 5 6 7 == 7 and f 5 6 2 == 6 and f 5 6 3 == 11\n",
		},
		{
			name: "a pattern as a named parameter",
			source: "f : (Int, Int) -> Option Int -> Int\nf (a, b) match\n\tSome n => n + a\n\tNone => b\n\ntest f (1, 2) None == 2\n",
		},
		{
			name: "a property",
			source: "f : Int -> Int\nf match\n\t0 => 0\n\tn => n\n\ntest for n : Int\n\tf n == n\n",
		},
		{
			name: "a block in an arm",
			source: "f : Option Int -> Int\nf match\n\tSome n =>\n\t\tlet m = n + 1\n\t\tm\n\tNone => 0\n\ntest f (Some 1) == 2\n",
		},
		{
			name: "state marks",
			source: "next : Int -> (Int, Int)\nnext n = (n, n + 1)\n\nf : Int -> Bool -> (Int, Int)\nf st match\n\tTrue =>\n\t\tlet a = next @st\n\t\t(a, st)\n\tFalse => (0, st)\n\ntest f 3 True == (3, 4) and f 3 False == (0, 3)\n",
		},
		{
			name: "a mark not at the end",
			source: "next : Int -> (Int, Int)\nnext n = (n, n + 1)\n\nf : Int -> Bool -> Int\nf st match\n\tTrue => next @st\n\tFalse => st\n",
			want: "line 6, column 15: a line with @st may not be the last",
		},
		{
			name: "the arms read the parameter",
			source: "f : [Int] -> [Int]\nf xs =\n\tmatch xs\n\t\t[] => []\n\t\t_ :: _ => xs\n\ntest f [] == []\n",
		},
		{
			name: "only the catch-all reads it",
			source: "f : [Int] -> [Int]\nf xs =\n\tmatch xs\n\t\t[] => []\n\t\t_ => xs\n",
			want: "line 3, column 2: " + only + "xs and of =, with the arms below, and xs in place of _ in the arm that reads it",
		},
		{
			name: "the catch-all's conditions read it",
			source: "f : Int -> Int\nf n =\n\tmatch n\n\t\t_\n\t\t\tif n > 0 => 1\n\t\t\telse => 0\n\ntest f 1 == 1\n",
			want: "n in place of _",
		},
		{
			name: "a field of it in the catch-all",
			source: "type R = {\n\tx : Int,\n}\nf : R -> Int\nf r =\n\tmatch r\n\t\tR { x = 0 } => 0\n\t\t_ => r.x\n\ntest f (R {\n\tx = 1,\n}) == 1\n",
			want: "r in place of _",
		},
		{
			name: "a mark of it in the catch-all",
			source: "next : Int -> (Int, Int)\nnext n = (n, n + 1)\n\nf : Int -> (Int, Int)\nf st =\n\tmatch st\n\t\t0 => (0, 0)\n\t\t_ =>\n\t\t\tlet a = next @st\n\t\t\t(a, st)\n",
			want: "st in place of _",
		},
		{
			name: "the catch-all binds it",
			source: "f : [Int] -> [Int]\nf match\n\t[] => [0]\n\txs => xs\n\ntest f [] == [0] and f [1] == [1]\n",
		},
		{
			name: "another arm reads it too",
			source: "f : Int -> Int\nf n =\n\tmatch n\n\t\t0 => n\n\t\t_ => n\n\ntest f 1 == 1\n",
		},
		{
			name: "a name that is a catch-all",
			source: "f : Int -> Int\nf n =\n\tmatch (n, 0)\n\t\t(0, _) => 0\n\t\t_ => n\n\ntest f 1 == 1\n",
		},
		{
			name: "not the last",
			source: "f : Int -> Int -> Int\nf a b =\n\tmatch a\n\t\t0 => b\n\t\t_ => 1\n\ntest f 0 1 == 1\n",
		},
		{
			name: "a tuple",
			source: "f : Int -> Int -> Int\nf a b =\n\tmatch (a, b)\n\t\t(0, n) => n\n\t\t_ => 1\n\ntest f 0 1 == 1\n",
		},
		{
			name: "after a let",
			source: "f : Int -> Int\nf n =\n\tlet m = 1\n\tmatch n\n\t\t0 => m\n\t\t_ => 1\n\ntest f 0 == 1\n",
		},
		{
			name: "a lambda's match",
			source: "f : Int -> Int\nf n =\n\tlet g = \\x ->\n\t\tmatch x\n\t\t\t0 => n\n\t\t\t_ => 1\n\tg 0\n\ntest f 2 == 2\n",
		},
		{
			name: "as before",
			source: "f : Int -> Int\nf n =\n\tmatch n\n\t\t0 => 1\n\t\t_ => 2\n",
			want: "line 3, column 2: " + only + "n and of =",
		},
		{
			name: "as before on one line",
			source: "f : Int -> Int -> Int\nf a n = match n\n\t0 => a\n\t_ => 2\n",
			want: "line 2, column 9: " + only + "n and of =",
		},
		{
			name: "as before, in a file used by none",
			source: "f : Int -> Int\nf n = match n\n\t_ => 2\n",
			want: only,
		},
		{
			name: "not covered",
			source: "f : Option Int -> Int\nf match\n\tSome n => n\n",
			want: "line 2, column 3: match does not cover None",
		},
		{
			name: "never reached",
			source: "f : Int -> Int\nf match\n\t_ => 1\n\t0 => 2\n",
			want: "line 4, column 2: this arm is never reached",
		},
		{
			name: "a name of an arm is a local's",
			source: "f : Int -> Int -> Int\nf n match\n\tn => n\n",
			want: "line 3, column 2: n is already a local",
		},
		{
			name: "too few arrows",
			source: "f : Int -> Int\nf a match\n\t_ => a\n",
			want: "f has more parameters than its signature has arrows: the match it ends in takes one more than it names",
		},
		{
			name: "a value's signature",
			source: "f : Int\nf match\n\t_ => 1\n",
			want: "the match it ends in takes one more",
		},
		{
			name: "no arms",
			source: "f : Int -> Int\nf match\n",
			want: "line 3, column 1: expected arms on the lines below, indented, but found the end of the declaration",
		},
		{
			name: "arms on its line",
			source: "f : Int -> Int\nf match _ => 1\n",
			want: "line 2, column 9: expected arms on the lines below, indented, but found _",
		},
		{
			name: "arms two tabs in",
			source: "f : Int -> Int\nf match\n\t\t_ => 1\n",
			want: "line 3, column 3: the arms of a definition that ends in match are indented by one tab",
		},
		{
			name: "= and match with no value",
			source: "f : Int -> Int\nf n = match\n\t_ => n\n",
			want: "line 2, column 7: match needs the value it matches here: " + top,
		},
		{
			name: "= after match",
			source: "f : Int -> Int\nf match =\n\t_ => 1\n",
			want: "expected arms on the lines below, indented, but found =",
		},
		{
			name: "a lambda",
			source: "f : Int -> Int\nf n =\n\tlet g = \\x match\n\t\t_ => x\n\tg n\n",
			want: "line 3, column 13: " + top + ", not a lambda",
		},
		{
			name: "a let",
			source: "f : Int -> Int\nf n =\n\tlet g match\n\t\t_ => n\n\tg n\n",
			want: "line 3, column 8: " + top + ", not a let",
		},
		{
			name: "a let with a parameter",
			source: "f : Int -> Int\nf n =\n\tlet g x match\n\t\t_ => n\n\tg n\n",
			want: top + ", not a let",
		},
		{
			name: "a test",
			source: "f : Int -> Int\nf n = n\n\ntest f match\n\t_ => True\n",
			want: "line 4, column 8: " + top + ", not a test",
		},
		{
			name: "a test of match alone",
			source: "test match\n\t_ => True\n",
			want: "line 1, column 6: match needs the value it matches here",
		},
		{
			name: "no signature",
			source: "f match\n\t_ => 1\n",
			want: "f has no signature directly above it",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			switch compiled, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3"); {
			case c.want != "":
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("%v, not %q", err, c.want)
				}
			case err != nil:
				t.Error(err)
			default:
				for _, report := range compiled.RunTests() {
					for _, f := range report.Failures {
						t.Errorf("test on line %d: %s %s", f.Line, f.Status, f.Message)
					}
				}
			}
		})
	}
}
