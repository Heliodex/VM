package fast

import (
	"strings"
	"testing"
)

// ~, the type with one value: what it does when a program runs. That both compilers give the same for it is checked by the differential tests, which have these sources too.
const l3UnitProgram = `use list
use map
use option
use str

type Box a = Box a Int

type R = { a : ~, b : Int, c : ~ }

type Both = Both ~ ~

alias Done = ~

nothing : ~
nothing = ~

check : Int -> Result ~ Str
check n = if n > 0 then Ok ~ else Err "no"

all : [Int] -> Result ~ Str
all xs =
	match xs
		[] => Ok ~
		x :: rest =>
			let ~ = check x ?
			all rest

named : ~ -> Done
named (~ as u) = u

swap : (~, Int) -> (Int, ~)
swap (~, n) = (n, ~)

words : [Str] -> Map Str ~
words ws = list.fold (\seen w -> map.put seen w ~) map.empty ws

test nothing == ~
test ~ == ~ and not (~ != ~)
test named ~ is ~
test all [1, 2] == Ok ~
test all [1, 0] == Err "no"
test check 1 is Ok ~
test swap (~, 3) == (3, ~)
test (\~ -> 1) ~ == 1
test list.map (\_ -> ~) [1, 2] == [~, ~]
test list.contains ~ [~]
test map.entries (words ["b", "a", "b"]) == [("a", ~), ("b", ~)]
test map.get (map.put map.empty ~ 1) ~ == Some 1
test map.entries (map.put (map.put map.empty (1, ~) 2) (1, ~) 3) == [((1, ~), 3)]
test option.or_else ~ None == ~
test Box ~ 2 == Box nothing 2
test (R { a = ~, b = 1, c = ~ }).c == ~
test (R { a = ~, b = 1, c = ~ }).a == ~
test { R { a = ~, b = 1, c = ~ } with a = nothing }.b == 1
test Both ~ ~ is Both ~ _
test for u : ~, xs : [~], p : (Int, ~), b : Box ~, m : Map ~ Int, both : Both, r : Result ~ Str
	u == ~ and list.length xs >= 0 and both == Both ~ ~ and p == p and b == b and m == m and r == r

pub main : Str -> Str
main text =
	match all (str.chars text)
		Ok ~ => text
		Err e => e
`

var l3UnitErrors = map[string]string{
	"f : Bool\nf = ~ < ~\n":        "~ cannot be ordered",
	"f : Int\nf = -~\n":            "expected Int, but this is ~",
	"f : Option ~ Int\nf = None\n": "Option takes 1 types",
	"f : [Int]\nf = 1 :: ~\n":      "expected [Int], but this is ~; the empty list is []",
	"f : [Int]\nf = ~\n":           "expected [Int], but this is ~; the empty list is []",
	"f : [Int] -> Int\nf xs =\n\tmatch xs\n\t\t~ => 0\n\t\t_ => 1\n": "expected [Int], but this is ~; the empty list is []",
	"f : ~\nf = 1\n":   "expected ~, but this is Int",
	"f : ~\nf = []\n":  "expected ~, but this is [_]; the empty list is []",
	"f : ~\nf = m.~\n": "expected a name, but found ~",
	"f : ~\nf = ~ 1\n": "~ takes no values",
	"f : ~ -> Int\nf n =\n\tmatch n\n\t\t~ => 1\n\t\t_ => 2\n": "this arm is never reached",
	"f : ~ Int\nf = ~\n":                     "expected the end of the declaration, but found Int",
	"pub main : Str -> ~\nmain s = ~\n":      "p11 runs only a main",
	"use list\nf : [~]\nf = list.sort [~]\n": "~ cannot be ordered",
}

func TestL3Unit(t *testing.T) {
	t.Parallel()

	c, err := compileL3(t, files(map[string]string{"a.l3": l3UnitProgram}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	for i, test := range c.Tests {
		if o, values, _ := c.RunTest(i); !Passed(o) {
			t.Errorf("line %d: %s %s %s", test.Line, o.Status, o.Message, values)
		}
	}

	o, err := c.Main([]byte("hi"))
	if err != nil || o.Status != "value" || pipeText(o.Value) != "hi" {
		t.Errorf("main: %v %s %s", err, o.Status, o.Message)
	}
}

func TestL3UnitErrors(t *testing.T) {
	t.Parallel()

	for source, want := range l3UnitErrors {
		if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, not %q", source, err, want)
		}
	}
}

// A property that fails writes ~ as it is written, and shrinks what is beside it.
func TestL3UnitProperty(t *testing.T) {
	t.Parallel()

	for source, want := range map[string]string{
		"test for u : ~\n\tu != ~\n":                                                     "u = ~",
		"test for xs : [~], n : Int\n\tn > 0 and xs == []\n":                             "xs = [], n = 0",
		"type T = A ~ Int\ntest for t : T, r : Result ~ ~\n\tr == Ok ~ and t == A ~ 1\n": "t = A ~ 0, r = Ok ~",
		"use list\ntest for xs : [(~, ~)]\n\tlist.length xs < 2\n":                       "xs = [(~, ~), (~, ~)]",
		"use map\ntest for m : Map Str ~\n\tmap.entries m == []\n":                       `m = {"": ~}`,
	} {
		c, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
		if err != nil {
			t.Fatal(source, err)
		}

		if o, values, _ := c.RunTest(0); Passed(o) || values != want {
			t.Errorf("%q: %s, failed for %q, not %q", source, o.Status, values, want)
		}
	}
}
