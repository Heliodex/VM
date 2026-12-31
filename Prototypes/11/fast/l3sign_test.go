package fast

import (
	"fmt"
	"strings"
	"testing"
)

// A lambda that is an argument is checked after the other arguments of the call, and of the calls it is made of.
func TestL3LambdasLast(t *testing.T) {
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

	t.Parallel()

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

	for _, c := range []struct {
		body, want string
	}{
		// Not an argument of a call that says more: the parameter is an Int.
		{
			body: "pub g : [Positive]\ng =\n\tlet double = list.map (\\x -> x * 2)\n\tdouble ps",
			want: "expected",
		},
		{
			body: "pub a : Positive\na = p |> (\\x -> x * 2)",
			want: "expected",
		},
		// A number beside a lambda no longer learns its type from it.
		{
			body: "pub g : Natural\ng =\n\tlet a = list.fold (\\n x -> int.as_natural x + n) 0 ps\n\ta",
			want: "there is no rule for Natural + Int",
		},
		// The other arguments are reported first.
		{
			body: "pub a : Int\na = two (\\n -> n .. \"\") True",
			want: "this is Bool",
		},
	} {
		if err := compile(c.body); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, not %s", c.body, err, c.want)
		}
	}
}

// name + 1 matches a Natural above 0 and binds what is one less, wherever the pattern is.
func TestL3Predecessor(t *testing.T) {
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

	t.Parallel()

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

// A comparison of a sign type with a number is refused where the type alone settles it, on either side, and else allowed.
func TestL3SettledComparisons(t *testing.T) {
	t.Parallel()

	var count int

	mirrored := map[string]string{"!=": "!=", "<": ">", "<=": ">=", "==": "==", ">": "<", ">=": "<="}

	// The allowed ones are compiled together, as one that is refused would say which it is.
	var allowed strings.Builder

	// For each type, numbers around its edge, and the values that stand for all of it there.
	for typ, values := range map[string][]int{
		"Natural":  {0, 1, 2, 3, 100},
		"NonZero":  {-100, -3, -2, -1, 1, 2, 3, 100},
		"Positive": {1, 2, 3, 4, 100},
	} {
		for n := -2; n <= 2; n++ {
			for op, back := range mirrored {
				answers := map[bool]bool{}

				for _, x := range values {
					answers[map[string]bool{"!=": x != n, "<": x < n, "<=": x <= n, "==": x == n, ">": x > n, ">=": x >= n}[op]] = true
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

					if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err == nil || !strings.Contains(err.Error(), want) {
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

// A property's values of a sign type are of it, also as they are made simpler.
func TestL3SignProperties(t *testing.T) {
	t.Parallel()

	cases := []struct {
		test, want string
	}{
		{
			test: "test for a : Natural, b : Positive, c : NonZero\n\tint.value a >= 0 and int.value b >= 1 and int.value c != 0",
			want: "pass",
		},
		{
			test: "test for n : Natural\n\tint.value n < 40",
			want: "n = 40",
		},
		{
			test: "test for n : Natural\n\tn != n",
			want: "n = 0",
		},
		{
			test: "test for n : Positive\n\tint.value n > 40",
			want: "n = 1",
		},
		{
			test: "test for n : Positive\n\tint.value n < 40",
			want: "n = 40",
		},
		{
			test: "test for n : NonZero\n\tn != n",
			want: "n = 1",
		},
		{
			test: "test for n : NonZero\n\tint.value n > 0",
			want: "n = -1",
		},
		{
			test: "test for n : NonZero\n\tint.value n > -40",
			want: "n = -40",
		},
		{
			test: "test for xs : [Positive]\n\txs == []",
			want: "xs = [1]",
		},
		{
			test: "test for p : (Natural, NonZero)\n\tp != p",
			want: "p = (0, 1)",
		},
		{
			test: "test for m : Map Positive Natural\n\tlist.length (map.entries m) < 1",
			want: "m = {1: 0}",
		},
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

// The sign types (../l3/SPEC.md, "Sign types"): what is accepted and what is refused.
func TestL3Signs(t *testing.T) {
	const head = "pub n : Natural\nn = 3\npub p : Positive\np = 2\npub z : NonZero\nz = -2\npub i : Int\ni = 5\n"

	t.Parallel()
	// Each is an expression and the type it is to have.
	for _, c := range []struct {
		typ, expr string
	}{
		{
			typ:  "Positive",
			expr: "5",
		},
		{
			typ:  "Natural",
			expr: "0",
		},
		{
			typ:  "NonZero",
			expr: "-1",
		},
		{
			typ:  "Int",
			expr: "0",
		},
		{
			typ:  "NonZero",
			expr: "(-1)",
		},
		{
			typ:  "Positive",
			expr: "p + p",
		},
		{
			typ:  "Positive",
			expr: "p + n",
		},
		{
			typ:  "Positive",
			expr: "n + p",
		},
		{
			typ:  "Natural",
			expr: "n + n",
		},
		{
			typ:  "Int",
			expr: "z + z",
		},
		{
			typ:  "Positive",
			expr: "n + 1",
		},
		{
			typ:  "Natural",
			expr: "n + 1",
		},
		{
			typ:  "Positive",
			expr: "1 + n",
		},
		{
			typ:  "Natural",
			expr: "n + 0",
		},
		{
			typ:  "Positive",
			expr: "2 + 3",
		},
		{
			typ:  "Int",
			expr: "n - n",
		},
		{
			typ:  "Int",
			expr: "n - 1",
		},
		{
			typ:  "Int",
			expr: "p - 1",
		},
		{
			typ:  "Int",
			expr: "z - z",
		},
		{
			typ:  "Int",
			expr: "i - 1",
		},
		{
			typ:  "Positive",
			expr: "p * p",
		},
		{
			typ:  "Natural",
			expr: "n * n",
		},
		{
			typ:  "Natural",
			expr: "p * n",
		},
		{
			typ:  "NonZero",
			expr: "z * z",
		},
		{
			typ:  "NonZero",
			expr: "z * p",
		},
		{
			typ:  "Natural",
			expr: "n * 2",
		},
		{
			typ:  "NonZero",
			expr: "z * -3",
		},
		{
			typ:  "Int",
			expr: "i / z",
		},
		{
			typ:  "Int",
			expr: "i / p",
		},
		{
			typ:  "Int",
			expr: "i / 2",
		},
		{
			typ:  "Int",
			expr: "i / -2",
		},
		{
			typ:  "Int",
			expr: "i / (2)",
		},
		{
			typ:  "Int",
			expr: "i % 10",
		},
		{
			typ:  "Natural",
			expr: "i % 10",
		},
		{
			typ:  "Natural",
			expr: "i % p",
		},
		{
			typ:  "Int",
			expr: "i % z",
		},
		{
			typ:  "Natural",
			expr: "n / p",
		},
		{
			typ:  "Natural",
			expr: "p / p",
		},
		{
			typ:  "Natural",
			expr: "n / 2",
		},
		{
			typ:  "Int",
			expr: "n / z",
		},
		{
			typ:  "Natural",
			expr: "n % 10",
		},
		{
			typ:  "Int",
			expr: "n % 10",
		},
		{
			typ:  "Int",
			expr: "100 / p",
		},
		{
			typ:  "Int",
			expr: "-i",
		},
		{
			typ:  "NonZero",
			expr: "-z",
		},
		{
			typ:  "NonZero",
			expr: "-p",
		},
		{
			typ:  "Int",
			expr: "-n",
		},
		{
			typ:  "NonZero",
			expr: "-(2)",
		},
		{
			typ:  "Bool",
			expr: "n == 0",
		},
		{
			typ:  "Bool",
			expr: "0 == n",
		},
		{
			typ:  "Bool",
			expr: "p > 1",
		},
		{
			typ:  "Bool",
			expr: "n + 1 > 1",
		},
		{
			typ:  "Bool",
			expr: "i % 2 == 0",
		},
		{
			typ:  "Bool",
			expr: "i == n - 1",
		},
		{
			typ:  "Bool",
			expr: "p == n + 1",
		},
		{
			typ:  "Int",
			expr: "int.value p",
		},
		{
			typ:  "Int",
			expr: "int.value n + int.value z",
		},
		{
			typ:  "Natural",
			expr: "int.as_natural p",
		},
		{
			typ:  "NonZero",
			expr: "int.as_non_zero p",
		},
		{
			typ:  "Option Positive",
			expr: "int.positive i",
		},
		{
			typ:  "Option Natural",
			expr: "int.natural i",
		},
		{
			typ:  "Option NonZero",
			expr: "int.non_zero i",
		},
		{
			typ:  "[Int]",
			expr: "list.map int.value [p, p]",
		},
		{
			typ:  "Bool",
			expr: "match n\n\t\t0 => True\n\t\t1 | 2 => False\n\t\t_ => n is 3",
		},
		{
			typ:  "Bool",
			expr: "i is -1 or z is -1 or p is 1",
		},
		{
			typ:  "Natural",
			expr: "match n\n\t\t0 => 0\n\t\tm + 1 => m",
		},
		{
			typ:  "Bool",
			expr: "match n\n\t\t0 => True\n\t\t1 => True\n\t\t_ + 1 => False",
		},
		{
			typ:  "Bool",
			expr: "match n\n\t\t_ + 1 | 0 => True",
		},
		{
			typ:  "Bool",
			expr: "n is _ + 1",
		},
		{
			typ:  "Int",
			expr: "'a' + i",
		},
		{
			typ:  "Positive",
			expr: "if i > 0 then 1 else p",
		},
	} {
		var use string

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

	for _, c := range []struct {
		typ, expr, want string
	}{
		{
			typ:  "Positive",
			expr: "0",
			want: "0 is not a Positive",
		},
		{
			typ:  "Natural",
			expr: "-1",
			want: "-1 is not a Natural",
		},
		{
			typ:  "NonZero",
			expr: "0",
			want: "0 is not a NonZero",
		},
		{
			typ:  "Int",
			expr: "p",
			want: "expected Int, but this is Positive; int.value makes it an Int",
		},
		{
			typ:  "Positive",
			expr: "i",
			want: "int.positive makes an Option Positive of an Int",
		},
		{
			typ:  "Natural",
			expr: "p",
			want: "int.as_natural makes it a Natural",
		},
		{
			typ:  "NonZero",
			expr: "p",
			want: "int.as_non_zero makes it a NonZero",
		},
		{
			typ:  "Positive",
			expr: "n",
			want: "expected Positive, but this is Natural",
		},
		{
			typ:  "Positive",
			expr: "'a'",
			want: "expected Positive, but this is Int",
		},
		{
			typ:  "Positive",
			expr: "2 - 1",
			want: "expected Positive, but this is Int",
		},
		{
			typ:  "Int",
			expr: "n + i",
			want: "there is no rule for Natural + Int",
		},
		{
			typ:  "Int",
			expr: "p + z",
			want: "there is no rule for Positive + NonZero",
		},
		{
			typ:  "Int",
			expr: "n - p",
			want: "there is no rule for Natural - Positive",
		},
		{
			typ:  "Int",
			expr: "n * z",
			want: "there is no rule for Natural * NonZero",
		},
		{
			typ:  "Natural",
			expr: "n - 1",
			want: "expected Natural, but this is Int",
		},
		{
			typ:  "Int",
			expr: "i / i",
			want: "the divisor of / must be a NonZero or a Positive, not Int",
		},
		{
			typ:  "Int",
			expr: "i % n",
			want: "the divisor of % must be a NonZero or a Positive, not Natural",
		},
		{
			typ:  "Int",
			expr: "i / 'a'",
			want: "not Int",
		},
		{
			typ:  "Int",
			expr: "i / (1 + 1)",
			want: "not Int",
		},
		{
			typ:  "Int",
			expr: "i / 0",
			want: "/ by 0 always fails",
		},
		{
			typ:  "Int",
			expr: "i % -0",
			want: "% by 0 always fails",
		},
		{
			typ:  "Int",
			expr: "i / (0)",
			want: "/ by 0 always fails",
		},
		{
			typ:  "Bool",
			expr: "p == i",
			want: "expected Positive, but this is Int",
		},
		{
			typ:  "Bool",
			expr: "p < n",
			want: "expected Positive, but this is Natural",
		},
		{
			typ:  "Bool",
			expr: "n + 1 > 0",
			want: "a Positive is always above 0, so this is always True",
		},
		{
			typ:  "Bool",
			expr: "z != 0",
			want: "a NonZero is never 0, so this is always True",
		},
		{
			typ:  "Int",
			expr: "int.value i",
			want: "int.value takes a NonZero, a Natural or a Positive, not Int",
		},
		{
			typ:  "Int",
			expr: "int.value 5",
			want: "not Int",
		},
		{
			typ:  "Bool",
			expr: "p is 0",
			want: "a Positive is always above 0, so 0 never matches",
		},
		{
			typ:  "Bool",
			expr: "n is -1",
			want: "a Natural is never below 0, so -1 never matches",
		},
		{
			typ:  "Bool",
			expr: "p is 'a'",
			want: "expected Positive, but this is Int",
		},
		{
			typ:  "Int",
			expr: `p + "a"`,
			want: "expected Int, but this is Str",
		},
		{
			typ:  "Bool",
			expr: "i is _ + 1",
			want: "matches only what is known to be a Natural, and this is Int",
		},
		{
			typ:  "Bool",
			expr: "p is _ + 1",
			want: "this is Positive",
		},
		{
			typ:  "Bool",
			expr: "z is _ + 1",
			want: "this is NonZero",
		},
		{
			typ:  "Bool",
			expr: `"a" is _ + 1`,
			want: "this is Str",
		},
		{
			typ:  "Bool",
			expr: "n is _ + 2",
			want: "the only patterns with a + are",
		},
		{
			typ:  "Bool",
			expr: "n is _ + 0",
			want: "the only patterns with a + are",
		},
		{
			typ:  "Bool",
			expr: "n is _+ 1",
			want: "space",
		},
		{
			typ:  "Bool",
			expr: "n is _ +1",
			want: "space",
		},
		{
			typ:  "Bool",
			expr: "n is m + 1",
			want: "binds",
		},
		{
			typ:  "Bool",
			expr: "match n\n\t\tm + 1 => True",
			want: "0",
		},
		{
			typ:  "Bool",
			expr: "match n\n\t\t0 => True",
			want: "_",
		},
		{
			typ:  "Bool",
			expr: "match n\n\t\t0 => True\n\t\t1 => True",
			want: "_",
		},
		{
			typ:  "Bool",
			expr: "match n\n\t\t_ + 1 => True\n\t\t1 => False\n\t\t0 => False",
			want: "reached",
		},
		{
			typ:  "Bool",
			expr: "match n\n\t\t0 => True\n\t\t_ + 1 => True\n\t\t_ => False",
			want: "reached",
		},
		{
			typ:  "Bool",
			expr: "match n\n\t\t0 => True\n\t\tm + 1 as k => m == k",
			want: "as",
		},
		{
			typ:  "Bool",
			expr: "match n\n\t\t0 => True\n\t\t(_ + 1) + 1 => False",
			want: "+",
		},
		{
			typ:  "Bool",
			expr: "let m + 1 = n\n\tm == 0",
			want: "0",
		},
	} {
		var use string

		if strings.Contains(c.expr, "int.") {
			use = "use int\n"
		}

		source := use + head + "pub x : " + c.typ + "\nx = " + c.expr + "\n"

		if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("x : %s = %s: %v, not %s", c.typ, c.expr, err, c.want)
		}
	}

	for source, want := range map[string]string{
		"pub f : Sign a. a -> Int\nf _ = 1\n": "",
		"type Positive = P\n":                 "is a built-in type",
	} {
		if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", source, err)
		}
	}
}
