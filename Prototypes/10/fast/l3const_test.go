package fast

import (
	"strings"
	"testing"
)

// const name = number (../l3/SPEC.md, "Constants"): each use is as if the number were written there.
func TestL3Const(t *testing.T) {
	t.Parallel()

	const lib = "pub const size = 10\nconst hidden = 1\npub const below = -3\npub x : Int\nx = hidden\n"

	for _, source := range []string{
		"const n = 5\npub p : Positive\np = n\npub i : Int\ni = n + 1\npub d : Int -> Int\nd a = a / n + a % n\n",
		"const n = -5\npub z : NonZero\nz = n\npub d : Int -> Int\nd a = a / n + -n\n",
		"const n = 0\npub z : Natural\nz = n\npub b : Positive -> Bool\nb _ = n is 0\n",
		"const n = 2\npub a : Natural -> Positive\na m = m + n\npub b : Natural -> Bool\nb m = n == m\n",
		"pub d : Int -> Int\nd a = a % n\nconst n = 7\n",
		"use lib\npub p : Positive\np = lib.size\npub d : Int -> Int\nd a = a / lib.size + lib.below\n",
		"type R = { n : Int }\nconst n = 1\npub f : Int\nf =\n\tmatch R { n }\n\t\tR { n = 1 } => n\n\t\t_ => 0\n",
		"const n = 3\ntest fuel 100: n == 3\n",
	} {
		if _, err := compileL3(t, files(map[string]string{"a.l3": source, "lib.l3": lib}), "a.l3"); err != nil {
			t.Errorf("%q: %v", source, err)
		}
	}

	for _, c := range []struct{ source, want string }{
		{"const n = 1 + 1\n", "line 1, column 11: a const is one integer literal"},
		{"const n = m\nconst m = 1\n", "line 1, column 11: a const is one integer literal"},
		{"const n = (1)\n", "a const is one integer literal"},
		{"const n = - 1\n", "a const is one integer literal"},
		{"const n = 'a'\n", "a const is one integer literal"},
		{"const n = \"a\"\n", "a const is one integer literal"},
		{"const n = True\n", "a const is one integer literal"},
		{"const N = 1\n", "expected a name"},
		{"const n : Int = 1\n", "expected"},
		{"pub(all) const n = 1\n", "pub(all) is for types"},
		{"const n = 1\n", "n is never used"},
		{"const n = 1\nconst n = 2\n", "line 2, column 1: n is defined twice"},
		{"const n = 1\npub n : Int\nn = 2\n", "n is defined twice"},
		{"pub n : Int\nn = 2\nconst n = 1\n", "n is defined twice"},
		{"const n = 1\npub f : Int -> Int\nf n = n\n", "n is already a top-level definition"},
		{"const n = 1\npub f : Int -> Int\nf x =\n\tlet n = x\n\tn\n", "n is already a top-level definition"},
		{"const n = 1\npub f : Int -> Int\nf x =\n\tmatch x\n\t\tn => 1\n", "n is already a top-level definition"},
		{"const n = 1\ntest for n : Int\n\tn == n\n", "n is already a top-level definition"},
		{"const not = 1\n", "not is already a built-in value"},
		{"use lib\nconst lib = 1\n", "lib is already the prefix of a file"},
		{"pub const main = 1\n", "p10 runs only a main of type"},
		{"const n = 0\npub p : Positive\np = n\n", "line 3, column 5: 0 is not a Positive"},
		{"const n = 0\npub d : Int -> Int\nd a = a / n\n", "line 3, column 11: / by 0 always fails"},
		{"const n = -1\npub p : Natural\np = n\n", "-1 is not a Natural"},
		{"const n = 1\npub f : Str\nf = n\n", "expected Str, but this is Int"},
		{"const n = 1\npub f : Int\nf = n 2\n", "does not take"},
		{"const n = 1\npub f : Int\nf = n.x\n", "Int"},
		{"use lib\npub f : Int\nf = lib.hidden\n", "lib.hidden is not pub"},
		{"const n = 1\npub f : Int -> Int\nf const = const\n", "expected"},
	} {
		_, err := compileL3(t, files(map[string]string{"a.l3": c.source, "lib.l3": lib}), "a.l3")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, not %s", c.source, err, c.want)
		}
	}
}
