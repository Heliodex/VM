package fast

import (
	"strings"
	"testing"
)

// Two comparisons, each < or <=, chain, and are the only way to write a range.
func TestL3Chains(t *testing.T) {
	const (
		chains string = "comparisons do not chain"
		bounds string = "two comparisons bound "
	)

	t.Parallel()

	for _, c := range []struct {
		name, source, want string
	}{
		{
			name: "each mix",
			source: "f : Int -> Int -> Int -> (Bool, Bool, Bool, Bool)\nf a b c = (a < b < c, a <= b < c, a < b <= c, a <= b <= c)\n\ntest f 1 2 3 == (True, True, True, True)\ntest f 1 1 1 == (False, False, False, True)\ntest f 1 1 2 == (False, True, False, True)\ntest f 1 2 2 == (False, False, True, True)\ntest f 2 1 3 == (False, False, False, False)\n",
		},
		{
			name: "numbers, characters and strings",
			source: "f : Int -> Str -> Bool\nf c s = '0' <= c <= '9' and \"a\" <= s < \"b\"\n\ntest f '5' \"ab\" and not (f 'a' \"ab\") and not (f '5' \"b\")\ntest 1 < 2 < 3\n",
		},
		{
			name: "a number in the middle",
			source: "f : Int -> Int -> Bool\nf a c = a < 5 <= c\n\ntest f 4 5 and not (f 5 5) and not (f 4 4)\n",
		},
		{
			name: "the middle computed",
			source: "f : Int -> Int -> Bool\nf a n = a < n * 2 <= a + 10\n\ntest f 1 3 and not (f 1 9) and not (f 7 3)\n",
		},
		{
			name: "the last only after the first holds",
			source: "spin : Int -> Int\nspin n = spin n\n\ntest not (1 < 0 < spin 0)\n",
		},
		{
			name: "a ? in each",
			source: "f : Option Int -> Option Int -> Option Int -> Option Bool\nf a b c = Some (a? <= b? < c?)\n\ntest f (Some 1) (Some 1) (Some 2) == Some True\ntest f (Some 2) (Some 1) None == Some False\ntest f (Some 1) (Some 2) None == None\ntest f (Some 1) None (Some 2) == None\n",
		},
		{
			name: "as a value of and",
			source: "f : Int -> Bool -> Bool\nf n p = p and 0 < n < 9 and n != 5\n\ntest f 1 True and not (f 5 True)\n",
		},
		{
			name: "a property",
			source: "test for n : Int\n\t(0 <= n < 10) == (not (n < 0) and n != 10 and n < 11)\n",
			want: "",
		},
		{
			name: "downwards",
			source: "test 3 > 2 > 1\n",
			want: "line 1, column 12: " + chains,
		},
		{
			name: "then downwards",
			source: "test 1 < 2 > 1\n",
			want: "line 1, column 12: " + chains,
		},
		{
			name: "after >=",
			source: "test 3 >= 2 < 4\n",
			want: "line 1, column 13: " + chains,
		},
		{
			name: "==",
			source: "test 1 < 2 == True\n",
			want: chains,
		},
		{
			name: "!=",
			source: "test True != 1 < 2\n",
			want: chains,
		},
		{
			name: "is",
			source: "test 1 < 2 is True\n",
			want: chains,
		},
		{
			name: "three",
			source: "test 1 < 2 < 3 < 4\n",
			want: "line 1, column 16: " + chains,
		},
		{
			name: "types",
			source: "test 1 < 2 < \"a\"\n",
			want: "expected",
		},
		{
			name: "not ordered",
			source: "test () < () < ()\n",
			want: "expected a value",
		},
		{
			name: "a sign type settles the first",
			source: "f : Natural -> Natural -> Bool\nf n m = -1 < n < m\n",
			want: "line 2, column 12: a Natural is never below 0, so this is always True",
		},
		{
			name: "a sign type settles the second",
			source: "f : Natural -> Natural -> Bool\nf n m = m < n < 0\n",
			want: "line 2, column 15: a Natural is never below 0, so this is always False",
		},
		{
			name: "a sign type settles a number in the middle",
			source: "f : Natural -> Natural -> Bool\nf n m = n < 0 <= m\n",
			want: "line 2, column 11: a Natural is never below 0, so this is always False",
		},
		{
			name: "from below and above",
			source: "f : Int -> Bool\nf c = c >= 'A' and c <= 'Z'\n",
			want: "line 2, column 22: " + bounds + "c from below and from above: write 'A' <= c <= 'Z'",
		},
		{
			name: "the name on either side",
			source: "f : Int -> Int -> Int -> Bool\nf a b c = a < c and b >= c\n",
			want: "write a < c <= b",
		},
		{
			name: "above first",
			source: "f : Int -> Bool\nf n = 10 > n and 0 < n\n",
			want: "write 0 < n < 10",
		},
		{
			name: "strings and calls",
			source: "g : Str -> Str\ng s = s\n\nf : Str -> Bool\nf s = \"a\" < s and s < g (g \"z\")\n",
			want: `write "a" < s < g (g "z")`,
		},
		{
			name: "a top-level value",
			source: "top : Int\ntop = 5\n\ntest 0 < top and top < 9\n",
			want: "write 0 < top < 9",
		},
		{
			name: "beside one another in a longer and",
			source: "f : Int -> Bool -> Bool\nf n p = p and n > 0 and n < 9 and p\n",
			want: "write 0 < n < 9",
		},
		{
			name: "across brackets",
			source: "f : Int -> Bool -> Bool\nf n p = (p and n > 0) and (n < 9 and p)\n",
			want: "write 0 < n < 9",
		},
		{
			name: "not beside",
			source: "f : Int -> Bool -> Bool\nf n p = n > 0 and p and n < 9\n",
			want: "line 2, column 27: " + bounds + "n from below and from above: write 0 < n < 9",
		},
		{
			name: "with a comparison between",
			source: "f : Int -> Bool\nf c = c >= 0 and c != 5 and c <= 9\n",
			want: "write 0 <= c <= 9",
		},
		{
			name: "first and last of brackets",
			source: "f : Int -> Bool -> Bool\nf n p = (n > 0 and p) and (p and n < 9)\n",
			want: "write 0 < n < 9",
		},
		{
			name: "under or between",
			source: "f : Int -> Bool -> Bool\nf n p = n > 0 and (p or n < 9) and p\n\ntest f 1 True\n",
		},
		{
			name: "in different operands of or",
			source: "f : Int -> Bool -> Bool\nf n p = p and n > 0 or p and n < 9\n\ntest f 1 True\n",
		},
		{
			name: "in a test",
			source: "test 1 > 0 and True and 1 < 9\n\none : Int\none = 1\n\ntest 0 < one and True and one < 9\n",
			want: "line 6, column 31: " + bounds + "one from below and from above: write 0 < one < 9",
		},
		{
			name: "in a guard",
			source: "f : Int -> Bool -> Int\nf n p =\n\tmatch (n, p)\n\t\t(m, q) if m > 0 and q and m < 9 => 1\n\t\t_ => n\n",
			want: "write 0 < m < 9",
		},
		{
			name: "around an is that binds nothing of it",
			source: "f : Int -> Option Int -> Int\nf n o = if n > 0 and o is Some h and n < 9 then h else 0\n",
			want: "write 0 < n < 9",
		},
		{
			name: "a bound that an is between binds",
			source: "f : Int -> Option Int -> Int\nf n o = if n > 0 and o is Some h and n < h then h else 0\n",
			want: "write 0 < n < h, after the is that binds h",
		},
		{
			name: "a bound that an is between binds, below",
			source: "f : Int -> Option Int -> Int\nf n o = if n < 9 and o is Some h and h < n then h else 0\n",
			want: "write h < n < 9, after the is that binds h",
		},
		{
			name: "written as said, after the is",
			source: "f : Int -> Option Int -> Int\nf n o = if o is Some h and 0 < n < h then h else 0\n\ntest f 1 (Some 2) == 2\n",
		},
		{
			name: "a name bound before the first of the two",
			source: "f : Option Int -> Int\nf o = if o is Some n and n > 0 and n != 2 and n < 9 then n else 0\n",
			want: "write 0 < n < 9",
		},
		{
			name: "the same side",
			source: "f : Int -> Bool\nf n = n > 0 and n > 5 and 9 >= n and 8 >= n\n\ntest f 6\n",
			want: "write 5 < n <= 9",
		},
		{
			name: "only the same side",
			source: "f : Int -> Bool\nf n = n > 0 and n > 5 and 3 < n\n\ntest f 6\n",
		},
		{
			name: "not a name",
			source: "type R = {\n\tx : Int,\n}\n\nf : R -> [Int] -> Bool\nf r xs = 0 < r.x and r.x < 9 and 0 < len xs and len xs < 9\n\nlen : [Int] -> Int\nlen match\n\t[] => 0\n\t_ :: xs => 1 + len xs\n\ntest f (R {\n\tx = 1,\n}) [1]\n",
		},
		{
			name: "or",
			source: "f : Int -> Bool\nf n = n > 9 or n < 0\n\ntest f 10\n",
		},
		{
			name: "a chain beside a comparison",
			source: "f : Int -> Int -> Bool\nf n m = 0 < n < m and m < 9\n\ntest f 1 2\n",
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
						t.Errorf("test on line %d: %s %s %s", f.Line, f.Status, f.Message, f.Values)
					}
				}
			}
		})
	}
}

// The chain that a refused range is to be written as holds the bounds in full, and compiles where the and stood.
func TestL3RangeWrittenInFull(t *testing.T) {
	const (
		head = "use str\n\npub(all) type R = {\n\tx : Int,\n\ty : R2,\n}\npub(all) type R2 = {\n\tz : Int,\n}\n\npub g : Int -> Int\ng n = n\n\npub h : Int -> Int -> Int\nh a b = a + b\n\npub sum : [Int] -> Int\nsum match\n\t[] => 0\n\tx :: xs => x + sum xs\n\n" + "pub size : R -> Int\nsize r = r.x\n\npub fst : (Int, Int) -> Int\nfst (a, _) = a\n\npub apply : (Int -> Int) -> Int -> Int\napply k n = k n\n\npub b2i : Bool -> Int\nb2i b = if b then 1 else 0\n\npub get : Option Int -> Int\nget o = if o is Some n then n else 0\n\n" + "f : Int -> Int -> Int -> R -> Option Int -> Str -> Option Bool\nf n a b r o s = Some ("
		tail = ")\n\nbig : R\nbig = R {\n\tx = 1,\n\ty = R2 {\n\t\tz = 2,\n\t},\n}\n\ntest f 1 2 3 big (Some 1) \"s\" is Some _\n"
		mark = ": write "
		used string = "n < a + b + r.x + get o + str.length s"
		// What takes lines cannot be put on one: a lambda with a block, a record and an update.
		types = "pub(all) type R = {\n\tx : Int,\n\ty : Int,\n}\npub apply : (Int -> Int) -> Int -> Int\napply k n = k n\n\npub size : R -> Int\nsize r = r.x + r.y\n\n"
	)

	t.Parallel()

	for _, c := range []struct {
		// low is a bound as it is written, and want as the message writes it.
		low, want string
	}{
		{
			low: "a + b * 2",
			want: "a + b * 2",
		},
		{
			low: "(a + 1) * 2",
			want: "(a + 1) * 2",
		},
		{
			low: "a - (b - 1)",
			want: "a - (b - 1)",
		},
		{
			low: "a - b - 1",
			want: "a - b - 1",
		},
		{
			low: "-a",
			want: "-a",
		},
		{
			low: "-(a + 1)",
			want: "-(a + 1)",
		},
		{
			low: "a - -1",
			want: "a - -1",
		},
		{
			low: "g (g 1)",
			want: "g (g 1)",
		},
		{
			low: "h -a (g b)",
			want: "h -a (g b)",
		},
		{
			low: "[1, a] |> sum",
			want: "sum [1, a]",
		},
		{
			low: "b |> h a",
			want: "h a b",
		},
		{
			low: "r.y.z",
			want: "r.y.z",
		},
		{
			low: "fst (a, b + 1)",
			want: "fst (a, b + 1)",
		},
		{
			low: "sum (a :: [b] ++ [1])",
			want: "sum (a :: [b] ++ [1])",
		},
		{
			low: `apply (\m -> m + 1) a`,
			want: `apply (\m -> m + 1) a`,
		},
		{
			low: "(if a > 0 and b > 0 or a < 0 then 1 else 2)",
			want: "(if a > 0 and b > 0 or a < 0 then 1 else 2)",
		},
		{
			low: "b2i (not (a < b))",
			want: "b2i (not (a < b))",
		},
		{
			low: "b2i (0 < a <= 5)",
			want: "b2i (0 < a <= 5)",
		},
		{
			low: "b2i (o is not Some 1)",
			want: "b2i (o is not Some 1)",
		},
		{
			low: "get (Some a)",
			want: "get (Some a)",
		},
		{
			low: "str.length `a\\{{s}\\}\\`` + str.length (s .. \"\\n\")",
			want: "str.length `a\\{{s}\\}\\`` + str.length (s .. \"\\n\")",
		},
		{
			low: "g (o?)",
			want: "g (o?)",
		},
		{
			low: "(Some a)?",
			want: "Some a?",
		},
		{
			low: "o? + g 1",
			want: "o? + g 1",
		},
	} {
		t.Run(c.low, func(t *testing.T) {
			t.Parallel()

			source := head + c.low + " < n and " + used + tail

			_, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
			if err == nil {
				t.Fatal("accepted")
			}

			_, chain, found := strings.Cut(err.Error(), mark)
			if want := c.want + " < " + used; !found || chain != want {
				t.Fatalf("%v, not to write %q", err, want)
			}

			if _, err := compileL3(t, files(map[string]string{"a.l3": head + chain + tail}), "a.l3"); err != nil {
				t.Errorf("%q: %v", chain, err)
			}
		})
	}

	for _, bound := range []string{
		"apply (\\m ->\n\tmatch m\n\t\t0 => 1\n\t\t_ => 2\n) a",
		"size (R {\n\tx = a,\n\ty = a,\n})",
		"size { r with\n\tx = a,\n}",
	} {
		const want string = "write low < a < r.x, where a let before it names the bound that takes lines"

		source := types + "pub f : Int -> R -> Bool\nf a r = " + bound + " < a and a < r.x\n"

		if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("%q: %v, not %q", bound, err, want)
		}
	}
}
