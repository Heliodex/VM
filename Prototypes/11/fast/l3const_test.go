package fast

import (
	"strings"
	"testing"
)

// const name = number (../l3/SPEC.md, "Constants"): each use is as if the number were written there.
func TestL3Const(t *testing.T) {
	const lib = "pub const size = 10\nconst hidden = 1\npub const below = -3\npub x : Int\nx = hidden\n"

	t.Parallel()

	for _, source := range []string{
		"const n = 5\npub p : Positive\np = n\npub i : Int\ni = n + 1\npub d : Int -> Int\nd a = a / n + a % n\n",
		"const n = -5\npub z : NonZero\nz = n\npub d : Int -> Int\nd a = a / n + -n\n",
		"const n = 0\npub z : Natural\nz = n\npub b : Positive -> Bool\nb _ = n is 0\n",
		"const n = 2\npub a : Natural -> Positive\na m = m + n\npub b : Natural -> Bool\nb m = n == m\n",
		"pub d : Int -> Int\nd a = a % n\nconst n = 7\n",
		"use lib\npub p : Positive\np = lib.size\npub d : Int -> Int\nd a = a / lib.size + lib.below\n",
		"type R = { n : Int }\nconst n = 1\npub f : Int\nf =\n\tmatch R { n }\n\t\tR { n = 1 } => n\n\t\t_ => 0\n",
		"const n = 3\ntest n == 3\n",
	} {
		if _, err := compileL3(t, files(map[string]string{"a.l3": source, "lib.l3": lib}), "a.l3"); err != nil {
			t.Errorf("%q: %v", source, err)
		}
	}

	for _, c := range []struct {
		source, want string
	}{
		{
			source: "const n = 1 + 1\n",
			want:   "line 1, column 11: a const is one integer literal",
		},
		{
			source: "const n = m\nconst m = 1\n",
			want:   "line 1, column 11: a const is one integer literal",
		},
		{
			source: "const n = (1)\n",
			want:   "a const is one integer literal",
		},
		{
			source: "const n = - 1\n",
			want:   "a const is one integer literal",
		},
		{
			source: "const n = 'a'\n",
			want:   "a const is one integer literal",
		},
		{
			source: "const n = \"a\"\n",
			want:   "a const is one integer literal",
		},
		{
			source: "const n = True\n",
			want:   "a const is one integer literal",
		},
		{
			source: "const N = 1\n",
			want:   "expected a name",
		},
		{
			source: "const n : Int = 1\n",
			want:   "expected",
		},
		{
			source: "pub(all) const n = 1\n",
			want:   "pub(all) is for types",
		},
		{
			source: "const n = 1\n",
			want:   "n is never used",
		},
		{
			source: "const n = 1\nconst n = 2\n",
			want:   "line 2, column 1: n is defined twice",
		},
		{
			source: "const n = 1\npub n : Int\nn = 2\n",
			want:   "n is defined twice",
		},
		{
			source: "pub n : Int\nn = 2\nconst n = 1\n",
			want:   "n is defined twice",
		},
		{
			source: "const n = 1\npub f : Int -> Int\nf n = n\n",
			want:   "n is already a top-level definition",
		},
		{
			source: "const n = 1\npub f : Int -> Int\nf x =\n\tlet n = x\n\tn\n",
			want:   "n is already a top-level definition",
		},
		{
			source: "const n = 1\npub f : Int -> Int\nf x =\n\tmatch x\n\t\tn => 1\n",
			want:   "n is already a top-level definition",
		},
		{
			source: "const n = 1\ntest for n : Int\n\tn == n\n",
			want:   "n is already a top-level definition",
		},
		{
			source: "const not = 1\n",
			want:   "not is already a built-in value",
		},
		{
			source: "use lib\nconst lib = 1\n",
			want:   "lib is already the prefix of a file",
		},
		{
			source: "pub const main = 1\n",
			want:   "p11 runs only a main of type",
		},
		{
			source: "const n = 0\npub p : Positive\np = n\n",
			want:   "line 3, column 5: 0 is not a Positive",
		},
		{
			source: "const n = 0\npub d : Int -> Int\nd a = a / n\n",
			want:   "line 3, column 11: / by 0 always fails",
		},
		{
			source: "const n = -1\npub p : Natural\np = n\n",
			want:   "-1 is not a Natural",
		},
		{
			source: "const n = 1\npub f : Str\nf = n\n",
			want:   "expected Str, but this is Int",
		},
		{
			source: "const n = 1\npub f : Int\nf = n 2\n",
			want:   "does not take",
		},
		{
			source: "const n = 1\npub f : Int\nf = n.x\n",
			want:   "Int",
		},
		{
			source: "use lib\npub f : Int\nf = lib.hidden\n",
			want:   "lib.hidden is not pub",
		},
		{
			source: "const n = 1\npub f : Int -> Int\nf const = const\n",
			want:   "expected",
		},
	} {
		if _, err := compileL3(t, files(map[string]string{"a.l3": c.source, "lib.l3": lib}), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, not %s", c.source, err, c.want)
		}
	}
}
