package fast

import (
	"strings"
	"testing"
)

// A value may not need itself (../l3/SPEC.md, "Values"), however far round and also from inside a lambda. Functions may call themselves and one another.
func TestL3ValueCycles(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name, source, want string
	}{
		{
			name:   "itself",
			source: "pub a : Int\na = a + 1\n",
			want:   "line 1, column 1: the value a needs itself: a -> a",
		},
		{
			name:   "two values",
			source: "pub a : Int\na = b\nb : Int\nb = a\n",
			want:   "line 1, column 1: the value a needs itself: a -> b -> a",
		},
		{
			name:   "through a function",
			source: "f : Int -> Int\nf n = n + a\npub a : Int\na = f 1\n",
			want:   "line 3, column 1: the value a needs itself: a -> f -> a",
		},
		{
			name:   "through functions that call each other",
			source: "pub a : Int\na = f 1\nf : Int -> Int\nf n = g n\ng : Int -> Int\ng n = if n == 0 then a else f (n - 1)\n",
			want:   "the value a needs itself: a -> f -> g -> a",
		},
		{
			name:   "in a lambda",
			source: "pub a : Int -> Int\na = \\n -> a n\n",
			want:   "the value a needs itself: a -> a",
		},
		{
			name:   "in a lambda, never run",
			source: "use list\npub a : [Int]\na = list.map (\\x -> x + list.length a) []\n",
			want:   "the value a needs itself: a -> a",
		},
		{
			name:   "in a branch never taken",
			source: "pub a : Int\na = if True then 1 else a\n",
			want:   "needs itself: a -> a",
		},
		{
			name:   "in a match arm",
			source: "pub a : Int\na =\n\tmatch 1\n\t\t1 => 2\n\t\t_ => a\n",
			want:   "needs itself: a -> a",
		},
		{
			name:   "the shortest way, and the first value written",
			source: "pub z : Int\nz = y\ny : Int\ny = x + z\nx : Int\nx = y\n",
			want:   "line 1, column 1: the value z needs itself: z -> y -> z",
		},
		{
			name:   "a value that only leads into one",
			source: "pub a : Int\na = b\nb : Int\nb = b\n",
			want:   "line 3, column 1: the value b needs itself: b -> b",
		},
	} {
		if _, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.name, err, c.want)
		}
	}

	// In a file that another uses, which is named.
	_, err := compileL3(t, files(map[string]string{"a.l3": "use b\npub x : Int\nx = b.y\n", "b.l3": "pub y : Int\ny = y\n"}), "a.l3")
	if err == nil || !strings.Contains(err.Error(), "b.l3: line 1, column 1: the value y needs itself: y -> y") {
		t.Errorf("another file: %v", err)
	}

	// None of these is a value that needs itself.
	for _, source := range []string{
		"pub f : Int -> Int\nf n = if n == 0 then 0 else g (n - 1)\ng : Int -> Int\ng n = f n\n",
		"even : Int -> Bool\neven n = n == 0 or odd (n - 1)\nodd : Int -> Bool\nodd n = n != 0 and even (n - 1)\npub a : Bool\na = even 4\npub b : Bool\nb = a\n",
		"const two = 2\nf : Int -> Int\nf n = if n < two then n else f (n - two)\npub a : Int\na = f 9 + two\n",
		"pub type R = { a : Int }\npub r : R\nr = R { a = 1 }\npub a : Int\na = r.a\n",
	} {
		if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err != nil {
			t.Errorf("%q: %v", source, err)
		}
	}
}
