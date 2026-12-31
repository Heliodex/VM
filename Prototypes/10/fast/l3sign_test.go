package fast

import (
	"fmt"
	"strings"
	"testing"
)

// The sign types (../l3/SPEC.md, "Sign types"): what is accepted and what is refused.
func TestL3Signs(t *testing.T) {
	t.Parallel()

	const head = "pub n : Natural\nn = 3\npub p : Positive\np = 2\npub z : NonZero\nz = -2\npub i : Int\ni = 5\n"

	// Each is an expression and the type it is to have.
	for _, c := range []struct{ typ, expr string }{
		{"Positive", "5"}, {"Natural", "0"}, {"NonZero", "-1"}, {"Int", "0"}, {"NonZero", "(-1)"},
		{"Positive", "p + p"}, {"Positive", "p + n"}, {"Positive", "n + p"}, {"Natural", "n + n"}, {"Int", "z + z"},
		{"Positive", "n + 1"}, {"Natural", "n + 1"}, {"Positive", "1 + n"}, {"Natural", "n + 0"}, {"Positive", "2 + 3"},
		{"Int", "n - n"}, {"Int", "n - 1"}, {"Int", "p - 1"}, {"Int", "z - z"}, {"Int", "i - 1"},
		{"Positive", "p * p"}, {"Natural", "n * n"}, {"Natural", "p * n"}, {"NonZero", "z * z"}, {"NonZero", "z * p"}, {"Natural", "n * 2"}, {"NonZero", "z * -3"},
		{"Int", "i / z"}, {"Int", "i / p"}, {"Int", "i / 2"}, {"Int", "i / -2"}, {"Int", "i / (2)"}, {"Int", "i % 10"}, {"Natural", "i % 10"}, {"Natural", "i % p"}, {"Int", "i % z"},
		{"Natural", "n / p"}, {"Natural", "p / p"}, {"Natural", "n / 2"}, {"Int", "n / z"}, {"Natural", "n % 10"}, {"Int", "n % 10"}, {"Int", "100 / p"},
		{"Int", "-i"}, {"NonZero", "-z"}, {"NonZero", "-p"}, {"Int", "-n"}, {"NonZero", "-(2)"},
		{"Bool", "n == 0"}, {"Bool", "0 == n"}, {"Bool", "p > 1"}, {"Bool", "n + 1 > 1"}, {"Bool", "i % 2 == 0"}, {"Bool", "i == n - 1"}, {"Bool", "p == n + 1"},
		{"Int", "int.value p"}, {"Int", "int.value n + int.value z"}, {"Natural", "int.as_natural p"}, {"NonZero", "int.as_non_zero p"},
		{"Option Positive", "int.positive i"}, {"Option Natural", "int.natural i"}, {"Option NonZero", "int.non_zero i"},
		{"[Int]", "list.map int.value [p, p]"},
		{"Bool", "match n\n\t\t0 => True\n\t\t1 | 2 => False\n\t\t_ => n is 3"},
		{"Bool", "i is -1 or z is -1 or p is 1"},
		{"Natural", "match n\n\t\t0 => 0\n\t\tm + 1 => m"},
		{"Bool", "match n\n\t\t0 => True\n\t\t1 => True\n\t\t_ + 1 => False"},
		{"Bool", "match n\n\t\t_ + 1 | 0 => True"},
		{"Bool", "n is _ + 1"},
		{"Int", "'a' + i"}, {"Positive", "if i > 0 then 1 else p"},
	} {
		use := ""
		if strings.Contains(c.expr, "list.") {
			use = "use list\n"
		}

		if strings.Contains(c.expr, "int.") {
			use += "use int\n"
		}

		source := use + head + "pub x : " + c.typ + "\nx = " + c.expr + "\n"
		if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err != nil {
			t.Errorf("x : %s = %s: %v", c.typ, c.expr, err)
		}
	}

	for _, c := range []struct{ typ, expr, want string }{
		{"Positive", "0", "0 is not a Positive"},
		{"Natural", "-1", "-1 is not a Natural"},
		{"NonZero", "0", "0 is not a NonZero"},
		{"Int", "p", "expected Int, but this is Positive; int.value makes it an Int"},
		{"Positive", "i", "int.positive makes an Option Positive of an Int"},
		{"Natural", "p", "int.as_natural makes it a Natural"},
		{"NonZero", "p", "int.as_non_zero makes it a NonZero"},
		{"Positive", "n", "expected Positive, but this is Natural"},
		{"Positive", "'a'", "expected Positive, but this is Int"},
		{"Positive", "2 - 1", "expected Positive, but this is Int"},
		{"Int", "n + i", "there is no rule for Natural + Int"},
		{"Int", "p + z", "there is no rule for Positive + NonZero"},
		{"Int", "n - p", "there is no rule for Natural - Positive"},
		{"Int", "n * z", "there is no rule for Natural * NonZero"},
		{"Natural", "n - 1", "expected Natural, but this is Int"},
		{"Int", "i / i", "the divisor of / must be a NonZero or a Positive, not Int"},
		{"Int", "i % n", "the divisor of % must be a NonZero or a Positive, not Natural"},
		{"Int", "i / 'a'", "not Int"},
		{"Int", "i / (1 + 1)", "not Int"},
		{"Int", "i / 0", "/ by 0 always fails"},
		{"Int", "i % -0", "% by 0 always fails"},
		{"Int", "i / (0)", "/ by 0 always fails"},
		{"Bool", "p == i", "expected Positive, but this is Int"},
		{"Bool", "p < n", "expected Positive, but this is Natural"},
		{"Bool", "n + 1 > 0", "a Positive is always above 0, so this is always True"},
		{"Bool", "z != 0", "a NonZero is never 0, so this is always True"},
		{"Int", "int.value i", "int.value takes a NonZero, a Natural or a Positive, not Int"},
		{"Int", "int.value 5", "not Int"},
		{"Bool", "p is 0", "a Positive is always above 0, so 0 never matches"},
		{"Bool", "n is -1", "a Natural is never below 0, so -1 never matches"},
		{"Bool", "p is 'a'", "expected Positive, but this is Int"},
		{"Int", "p + \"a\"", "expected Int, but this is Str"},
		{"Bool", "i is _ + 1", "matches only what is known to be a Natural, and this is Int"},
		{"Bool", "p is _ + 1", "this is Positive"},
		{"Bool", "z is _ + 1", "this is NonZero"},
		{"Bool", "\"a\" is _ + 1", "this is Str"},
		{"Bool", "n is _ + 2", "the only patterns with a + are"},
		{"Bool", "n is _ + 0", "the only patterns with a + are"},
		{"Bool", "n is _+ 1", "space"},
		{"Bool", "n is _ +1", "space"},
		{"Bool", "n is m + 1", "binds"},
		{"Bool", "match n\n\t\tm + 1 => True", "0"},
		{"Bool", "match n\n\t\t0 => True", "_"},
		{"Bool", "match n\n\t\t0 => True\n\t\t1 => True", "_"},
		{"Bool", "match n\n\t\t_ + 1 => True\n\t\t1 => False\n\t\t0 => False", "reached"},
		{"Bool", "match n\n\t\t0 => True\n\t\t_ + 1 => True\n\t\t_ => False", "reached"},
		{"Bool", "match n\n\t\t0 => True\n\t\tm + 1 as k => m == k", "as"},
		{"Bool", "match n\n\t\t0 => True\n\t\t(_ + 1) + 1 => False", "+"},
		{"Bool", "let m + 1 = n\n\tm == 0", "0"},
	} {
		use := ""
		if strings.Contains(c.expr, "int.") {
			use = "use int\n"
		}

		source := use + head + "pub x : " + c.typ + "\nx = " + c.expr + "\n"

		_, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("x : %s = %s: %v, not %s", c.typ, c.expr, err, c.want)
		}
	}

	for source, want := range map[string]string{
		"type Positive = P\n": "is a built-in type",
		"pub f : Sign a. a -> Int\nf _ = 1\n": "",
	} {
		_, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", source, err)
		}
	}
}

// A lambda that is an argument is checked after the other arguments of the call, and of the calls it is made of.
func TestL3LambdasLast(t *testing.T) {
	t.Parallel()

	const head = `use int
use list
pub type F a =
	| F (a -> a) a
type R = { x : Int }
pub p : Positive
p = 2
ps : [Positive]
ps = [p]
two : (Int -> Int) -> Int -> Int
two f n = f n
`

	compile := func(body string) error {
		source := head + body + "\ntest ps == ps and two (\\n -> n) 1 == 1 and F (\\n -> n) 1 is F _ _ and (R { x = 1 }).x == 1 and int.value p == 2 and list.length [p] == 1\n"
		_, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")

		return err
	}

	for _, body := range []string{
		"pub g : [Positive]\ng =\n\tlet a = list.map (\\x -> x * 2) ps\n\ta",
		"pub g : [Positive]\ng =\n\tlet a = ps |> list.map (\\x -> x * 2)\n\ta",
		"pub g : [Positive]\ng =\n\tlet a = ps |> list.map (\\x -> x * 2) |> list.map (\\y -> y + 1)\n\ta",
		"pub g : [Positive]\ng =\n\tlet a = (list.map (\\x -> x * 2)) ps\n\ta",
		"pub g : [Positive]\ng =\n\tlet a = list.map ((\\x -> x * 2)) ps\n\ta",
		"pub g : F Positive\ng =\n\tlet a = F (\\x -> x * 2) p\n\ta",
		"pub g : F Positive\ng =\n\tlet a = p |> F (\\x -> x * 2)\n\ta",
		"pub a : [Int]\na = [R { x = 1 }] |> list.map (\\r -> r.x)",
		// What is expected of the whole call still comes first.
		"pub a : Natural\na = list.fold (\\n x -> int.as_natural x + n) 0 ps",
	} {
		if err := compile(body); err != nil {
			t.Errorf("%q: %v", body, err)
		}
	}

	for _, c := range []struct{ body, want string }{
		// Not an argument of a call that says more: the parameter is an Int.
		{"pub g : [Positive]\ng =\n\tlet double = list.map (\\x -> x * 2)\n\tdouble ps", "expected"},
		{"pub a : Positive\na = p |> (\\x -> x * 2)", "expected"},
		// A number beside a lambda no longer learns its type from it.
		{"pub g : Natural\ng =\n\tlet a = list.fold (\\n x -> int.as_natural x + n) 0 ps\n\ta", "there is no rule for Natural + Int"},
		// The other arguments are reported first.
		{"pub a : Int\na = two (\\n -> n .. \"\") True", "this is Bool"},
	} {
		if err := compile(c.body); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, not %s", c.body, err, c.want)
		}
	}
}

// A comparison of a sign type with a number is refused where the type alone settles it, on either side, and else allowed.
func TestL3SettledComparisons(t *testing.T) {
	t.Parallel()

	mirrored := map[string]string{"==": "==", "!=": "!=", "<": ">", ">": "<", "<=": ">=", ">=": "<="}

	count := 0

	// The allowed ones are compiled together, as one that is refused would say which it is.
	var allowed strings.Builder

	// For each type, numbers around its edge, and the values that stand for all of it there.
	for typ, values := range map[string][]int{"Positive": {1, 2, 3, 4, 100}, "Natural": {0, 1, 2, 3, 100}, "NonZero": {-100, -3, -2, -1, 1, 2, 3, 100}} {
		for n := -2; n <= 2; n++ {
			for op, back := range mirrored {
				answers := map[bool]bool{}

				for _, x := range values {
					answers[map[string]bool{"==": x == n, "!=": x != n, "<": x < n, ">": x > n, "<=": x <= n, ">=": x >= n}[op]] = true
				}

				for _, expr := range []string{fmt.Sprintf("x %s %d", op, n), fmt.Sprintf("%d %s x", n, back)} {
					if len(answers) == 2 {
						count++
						fmt.Fprintf(&allowed, "pub f%d : %s -> Bool\nf%d x = %s\n", count, typ, count, expr)

						continue
					}

					want := "so this is always False"
					if answers[true] {
						want = "so this is always True"
					}

					source := "pub f : " + typ + " -> Bool\nf x = " + expr + "\n"
					_, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
					if err == nil || !strings.Contains(err.Error(), want) {
						t.Errorf("%s, %s: %v, not %s", typ, expr, err, want)
					}
				}
			}
		}
	}

	if _, err := compileL3(t, files(map[string]string{"a.l3": allowed.String()}), "a.l3"); err != nil {
		t.Errorf("%v in\n%s", err, allowed.String())
	}

	// A const is its number, and what is allowed runs as it reads.
	_, err := compileL3(t, files(map[string]string{"a.l3": "const none = 0\npub f : Positive -> Bool\nf x = x > none\n"}), "a.l3")
	if err == nil || !strings.Contains(err.Error(), "so this is always True") {
		t.Errorf("const: %v", err)
	}

	got := failures(t, `f : Positive -> Natural -> NonZero -> [Bool]
f p n z = [p > 1, p == 1, 1 < p, n == 0, 0 >= n, z > 0, 0 < z, z >= -1]

test f 1 0 -1 == [False, True, False, True, True, False, False, True]
test f 2 1 1 == [True, False, True, False, False, True, True, True]
`)
	for _, g := range got {
		if g != "pass" {
			t.Errorf("run: %q", g)
		}
	}
}

// name + 1 matches a Natural above 0 and binds what is one less, wherever the pattern is.
func TestL3Predecessor(t *testing.T) {
	t.Parallel()

	const head = `count : Natural -> Natural -> Natural
count n acc =
	match n
		0 => acc
		before + 1 => count before (acc + 1)

pick : (Natural, [Natural]) -> Int
pick pair =
	match pair
		(0, [] | 0 :: _) => 0
		(0, ((below + 1) as whole) :: _) => int.value whole * 100 + int.value below
		(_ + 1, (_ + 1) :: _) => 1
		(a + 1, 0 :: _ | []) => int.value a

`

	cases := []string{
		"count 100000 0 == 100000",
		"pick (0, []) == 0 and pick (0, [0]) == 0 and pick (0, [5]) == 504",
		"pick (3, []) == 2 and pick (3, [0]) == 2 and pick (1, [1]) == 1",
		"count 3 0 is _ + 1 and count 0 0 is not _ + 1",
	}

	text := "use int\n" + head
	for _, c := range cases {
		text += "test " + c + "\n"
	}

	got := failures(t, text)

	for i, c := range cases {
		if got[i] != "pass" {
			t.Errorf("%s: %q", c, got[i])
		}
	}
}

// A property's values of a sign type are of it, also as they are made simpler.
func TestL3SignProperties(t *testing.T) {
	t.Parallel()

	cases := []struct{ test, want string }{
		{"test for a : Natural, b : Positive, c : NonZero\n\tint.value a >= 0 and int.value b >= 1 and int.value c != 0", "pass"},
		{"test for n : Natural\n\tint.value n < 40", "n = 40"},
		{"test for n : Natural\n\tn != n", "n = 0"},
		{"test for n : Positive\n\tint.value n > 40", "n = 1"},
		{"test for n : Positive\n\tint.value n < 40", "n = 40"},
		{"test for n : NonZero\n\tn != n", "n = 1"},
		{"test for n : NonZero\n\tint.value n > 0", "n = -1"},
		{"test for n : NonZero\n\tint.value n > -40", "n = -40"},
		{"test for xs : [Positive]\n\txs == []", "xs = [1]"},
		{"test for p : (Natural, NonZero)\n\tp != p", "p = (0, 1)"},
		{"test for m : Map Positive Natural\n\tlist.length (map.entries m) < 1", "m = {1: 0}"},
	}

	text := "use int\nuse list\nuse map\n"
	for _, c := range cases {
		text += c.test + "\n"
	}

	got := failures(t, text)

	for i, c := range cases {
		if got[i] != c.want {
			t.Errorf("%s: %q, not %q", c.test, got[i], c.want)
		}
	}
}
