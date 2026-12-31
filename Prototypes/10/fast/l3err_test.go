package fast

import (
	"strings"
	"testing"
)

const l3Main = "pub main : Str -> Str\nmain t = t\n\n"

// Each case is refused with a message that names the file, the line, the column and the mistake.
func TestL3Errors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, source, want string
	}{
		{"space before a comma", "f : [Int]\nf = [1 , 2]\n", "line 2, column 8: no space goes before ,"},
		{"a tab before a comma", "f : (Int, Int)\nf = (1\t, 2)\n", "line 2, column 8: no space goes before ,"},
		{"space before a comma in constraints", "f : Ord a , Ord b. a -> b -> Int\nf x y = 1\n", "line 1, column 11: no space goes before ,"},
		{"space before a comma in a record", "type P = { x : Int , y : Int }\n", "line 1, column 20: no space goes before ,"},
		{"space before a comma after a line's first", "f : [Int]\nf = [1\n\t, 2 , 3]\n", "line 3, column 6: no space goes before ,"},
		{"an alternative twice", "f : Int -> Int\nf n =\n\tmatch n\n\t\t1 | 1 => 1\n\t\t_ => 0\n", "line 4, column 7: this alternative is never reached"},
		{"an alternative after _", "f : Int -> Int\nf n =\n\tmatch n\n\t\t_ | 1 => 0\n", "line 4, column 7: this alternative is never reached"},
		{"an alternative that an arm above takes", "f : Int -> Int\nf n =\n\tmatch n\n\t\t1 => 1\n\t\t2 | 1 => 2\n\t\t_ => 0\n", "line 5, column 7: this alternative is never reached"},
		{"a string alternative an arm above takes", "f : Str -> Int\nf s =\n\tmatch s\n\t\t\"a\" | \"b\" => 1\n\t\t\"c\" | \"a\" => 2\n\t\t_ => 0\n", "line 5, column 9: this alternative is never reached"},
		{"an alternative on its own line", "f : Int -> Int\nf n =\n\tmatch n\n\t\t1 | 2\n\t\t| 1 => 1\n\t\t_ => 0\n", "line 5, column 5: this alternative is never reached"},
		{"a nested alternative", "f : Option Int -> Int\nf o =\n\tmatch o\n\t\tSome 1 => 1\n\t\tSome (1 | 2) => 2\n\t\t_ => 0\n", "line 5, column 9: this alternative is never reached"},
		{"a nested alternative under one already covered", "f : Option Int -> Int\nf o =\n\tmatch o\n\t\tSome _ | Some (1 | 2) => 0\n\t\t_ => 1\n", "line 4, column 12: this alternative is never reached"},
		{"a nested alternative in a tuple", "f : (Bool, Int) -> Int\nf t =\n\tmatch t\n\t\t(_, 3) => 1\n\t\t(True | False, 2 | 3) => 2\n\t\t_ => 0\n", "line 5, column 22: this alternative is never reached"},
		{"constructors all taken", "type T = A | B | C Int\nf : T -> Int\nf t =\n\tmatch t\n\t\tA | B => 1\n\t\tC _ | B => 2\n", "line 6, column 9: this alternative is never reached"},
		{"an alternative in a let", "f : Int -> Int\nf n =\n\tlet (_ | 1) = n\n\t0\n", "line 3, column 11: this alternative is never reached"},
		{"an alternative in a parameter", "f : Int -> Int\nf (_ | 1) = 0\n", "line 2, column 8: this alternative is never reached"},
		{"an alternative in a lambda's parameter", "f : Int\nf = (\\(_ | 1) -> 0) 2\n", "line 2, column 12: this alternative is never reached"},
		{"an alternative after is", "f : Int -> Bool\nf n = n is 1 | 2 | 1\n", "line 2, column 20: this alternative is never reached"},
		{"_ before an alternative after is", "f : Int -> Bool\nf n = n is _ | 1\n", "line 2, column 16: this alternative is never reached"},
		{"not x is", "f : Bool -> Bool\nf b = not b is True\n", "line 2, column 7: not takes only what is right after it, so this could be read two ways: write x is not P (or not (x is P))"},
		{"not after and", "f : Bool -> Bool\nf b = b and not b is True\n", "line 2, column 13: not takes only what is right after it, so this could be read two ways: write x is not P (or not (x is P))"},
		{"not (x) is", "f : Bool -> Bool\nf b = not (b) is True\n", "line 2, column 7: not takes only what is right after it, so this could be read two ways: write x is not P (or not (x is P))"},
		{"not x ? is", "f : Option Bool -> Option Bool\nf o = Some (not o? is True)\n", "line 2, column 13: not takes only what is right after it, so this could be read two ways: write x is not P (or not (x is P))"},
		{"not of a call is", "f : [Int] -> Bool\nf l = not list.any (\\n -> n == 1) l is False\n", "line 2, column 7: not takes only what is right after it, so this could be read two ways: write x is not P (or not (x is P))"},
		{"not x is not", "f : Bool -> Bool\nf b = not b is not True\n", "line 2, column 7: not takes only what is right after it"},
		{"is not binds", "f : Option Int -> Bool\nf o = o is not Some x\n", "line 2, column 21: the pattern after is binds no names"},
		{"is not chains", "f : Int -> Bool\nf n = n is not 1 is True\n", "line 2, column 18: comparisons do not chain"},
		{"== after is not", "f : Int -> Bool\nf n = n is not 1 == True\n", "line 2, column 18: comparisons do not chain"},
		{"is not without a space", "f : Option Int -> Bool\nf o = o is not(Some _)\n", "line 2, column 9: put a space on both sides of is not"},
		{"is not without a pattern", "f : Int -> Bool\nf n = n is not + 1\n", "line 2, column 16: expected a pattern, but found +"},
		{"is not twice", "f : Int -> Bool\nf n = n is not not 1\n", "line 2, column "},
		{"is not of another type", "f : Int -> Bool\nf n = n is not \"a\"\n", "line 2, column 16: expected Int, but this is Str"},
		{"is not where no Bool goes", "f : Int -> Int\nf n = n is not 1\n", "line 2, column 9: expected Int, but this is Bool"},
		{"an alternative after is not", "f : Int -> Bool\nf n = n is not 1 | 1\n", "line 2, column 20: this alternative is never reached"},
		{"comma in a list", "f : [Int]\nf = [1,2]\n", "line 2, column 7: put a space or a new line after ,"},
		{"comma in a tuple", "f : (Int, Int)\nf = (1,2)\n", "line 2, column 7: put a space or a new line after ,"},
		{"comma in a tuple's type", "f : (Int,Int)\nf = (1, 2)\n", "line 1, column 9: put a space or a new line after ,"},
		{"comma in a record type", "type P = { x : Int,y : Int }\n", "line 1, column 19: put a space or a new line after ,"},
		{"comma in constraints", "f : Ord a,Ord b. a -> b -> Int\nf x y = 1\n", "line 1, column 10: put a space or a new line after ,"},
		{"comma in a property", "test for x : Int,y : Int\n\tx + y == y + x\n", "line 1, column 17: put a space or a new line after ,"},
		{"comma before a comment", "f : [Int]\nf = [1,; one\n\t2]\n", "line 2, column 7: put a space or a new line after ,"},
		{"comma before a bracket", "f : [Int]\nf = [1,]\n", "line 2, column 7: put a space or a new line after ,"},
		{"comma at the end of the file", "f : [Int]\nf = [1,", "line 2, column 7: put a space or a new line after ,"},
		{"comma first of all", ",a\n", "line 1, column 1: put a space or a new line after ,"},
		{"comment after code", "f : Int ; one\nf = 1\n", "line 1, column 9: a comment goes on a line of its own"},
		{"comment after a body", "f : Int\nf = 1;\n", "line 2, column 6: a comment goes on a line of its own"},
		{"comment in brackets", "f : [Int]\nf = [1, ; one\n\t2]\n", "line 2, column 9: a comment goes on a line of its own"},
		{"comment after a bracket", "f : [Int]\nf = (; one\n\t[1])\n", "line 2, column 6: a comment goes on a line of its own"},
		{"comment after a lambda's arrow", "f : Int\nf = g (\\x -> ; one\n\tx)\n", "line 2, column 14: a comment goes on a line of its own"},
		{"as after a constructor's value", "f : Option Int -> Int\nf o =\n\tmatch o\n\t\tSome x as y => x\n\t\t_ => 0\n", "line 4, column 10: as follows a pattern that needs no brackets"},
		{"as after ::", "f : [Int] -> Int\nf l =\n\tmatch l\n\t\th :: t as xs => h\n\t\t_ => 0\n", "line 4, column 10: as follows a pattern that needs no brackets"},
		{"as after |", "f : Int -> Int\nf n =\n\tmatch n\n\t\t1 | 2 as m => m\n\t\t_ => 0\n", "line 4, column 9: as follows a pattern that needs no brackets"},
		{"| after as", "f : Int -> Int\nf n =\n\tmatch n\n\t\t1 as m | 2 => m\n\t\t_ => 0\n", "line 4, column 10: as follows a pattern that needs no brackets"},
		{"| below as", "f : Int -> Int\nf n =\n\tmatch n\n\t\t1 as m\n\t\t| 2 => m\n\t\t_ => 0\n", "line 5, column 3: as follows a pattern that needs no brackets"},
		{":: after as", "f : [Int] -> Int\nf l =\n\tmatch l\n\t\th as x :: t => h\n\t\t_ => 0\n", "line 4, column 10: as follows a pattern that needs no brackets"},
		{"as twice", "f : Int -> Int\nf n =\n\tlet a as b as c = n\n\tc\n", "line 3, column 13: as follows a pattern that needs no brackets"},
		{"as on a parameter", "f : Int -> Int\nf x as y = x\n", "line 2, column 5: as follows a pattern that needs no brackets"},
		{"as on a lambda's parameter", "f : Int\nf = (\\x as y -> x) 1\n", "line 2, column 9: as follows a pattern that needs no brackets"},
		{"as with no name", "f : Int -> Int\nf n =\n\tlet a as _ = n\n\ta\n", "line 3, column 11: expected a name, but found _"},
		{"as binds twice", "f : (Int, Int) -> Int\nf t =\n\tlet (a, b) as a = t\n\tb\n", "line 3, column 16: a is bound twice"},
		{"as in one alternative", "f : Int -> Int\nf n =\n\tmatch n\n\t\t(1 as m) | 2 => 0\n\t\t_ => 0\n", "every alternative must bind the same names"},
		{"as does not cover", "f : Option Int -> Int\nf o =\n\tmatch o\n\t\t(Some _) as s => 0\n", "match does not cover None"},
		{"as is not reached", "f : Int -> Int\nf n =\n\tmatch n\n\t\t_ => 1\n\t\t0 as z => z\n", "line 5, column 3: this arm is never reached"},
		{"refutable let with as", "f : Option Int -> Int\nf o =\n\tlet (Some x) as s = o\n\tx\n", "a let takes a pattern that every value matches"},
		{"is binds a name", "f : Int -> Bool\nf n = n is m\n", "line 2, column 12: the pattern after is binds no names: write _ in place of m, or compare with =="},
		{"is binds in a constructor", "f : Option Int -> Bool\nf o = o is Some x\n", "line 2, column 17: the pattern after is binds no names: write _ in place of x, or compare with =="},
		{"is binds with as", "f : Int -> Bool\nf n = n is 1 as one\n", "line 2, column 17: the pattern after is binds no names: write _ in place of one, or compare with =="},
		{"is binds in one alternative", "f : [Int] -> Bool\nf l = l is [] | h :: _\n", "line 2, column 17: the pattern after is binds no names: write _ in place of h, or compare with =="},
		{"is binds a punned field", "type P = { x : Int }\nf : P -> Bool\nf p = p is P { x }\n", "the pattern after is binds no names: write _ in place of x, or compare with =="},
		{"is twice", "f : Int -> Bool\nf n = n is 1 is True\n", "line 2, column 14: comparisons do not chain"},
		{"is after ==", "f : Int -> Bool\nf n = n == 1 is True\n", "line 2, column 14: comparisons do not chain"},
		{"== after is", "f : Int -> Bool\nf n = n is 1 == True\n", "line 2, column 14: comparisons do not chain"},
		{"is without a space", "f : Option Int -> Bool\nf o = o is(Some _)\n", "line 2, column 9: put a space on both sides of is"},
		{"is with no pattern", "f : Int -> Bool\nf n = n is + 1\n", "line 2, column 12: expected a pattern, but found +"},
		{"is of another type", "f : Int -> Bool\nf n = n is \"a\"\n", "line 2, column 12: expected Int, but this is Str"},
		{"not without brackets", "f : Option Int -> Bool\nf o = not o is None\n", "line 2, column 7: not takes only what is right after it"},
		{"a name called is", "f : Int\nf =\n\tlet is = 1\n\t2\n", "line 3, column 6: expected a pattern, but found is"},
		{"spaces", "f : Int\nf =\n  1\n", "line 3, column 1: a line is indented with tabs, not spaces"},
		{"no signature", "f = 1\n", "line 1, column 1: f has no signature directly above it"},
		{"signature apart", "f : Int\ng : Int\ng = 1\nf = 2\n", "line 1, column 1: f has a signature but no definition directly below it"},
		{"signature alone", "f : Int\n", "line 1, column 1: f has a signature but no definition"},
		{"unbound", "f : Int\nf = g\n", "line 2, column 5: g is not defined"},
		{"mismatch", "f : Int\nf = \"a\"\n", "line 2, column 5: expected Int, but this is Str"},
		{"fixed variable", "f : a -> a\nf x = 1\n", "line 2, column 7: expected a, but this is Int"},
		{"missing constraint", "f : a -> a -> Bool\nf x y = x < y\n", "line 2, column 11: this needs Ord a in the signature"},
		{"comparing functions", "f : Bool\nf = (\\x -> x) == (\\y -> y)\n", "line 2, column 15: _ -> _ cannot be compared: it holds a function"},
		{"map as key", "use map\nf : Int\nf =\n\tlet m = map.put map.empty (map.put map.empty 1 1) 2\n\t1\n", "cannot be a map key"},
		{"not covered", "type T = A | B Int\nf : T -> Int\nf t =\n\tmatch t\n\t\tA => 1\n", "line 4, column 2: match does not cover (B _)"},
		{"tuple not covered", "f : ([Int], Bool) -> Int\nf t =\n\tmatch t\n\t\t([], _) => 1\n\t\t(_ :: _, True) => 1\n", "match does not cover ((_ :: _), False)"},
		{"guard does not cover", "f : Int -> Int\nf n =\n\tmatch n\n\t\t_ if n > 0 => 1\n", "match does not cover _"},
		{"unreachable", "f : Int -> Int\nf n =\n\tmatch n\n\t\t_ => 1\n\t\t0 => 2\n", "line 5, column 3: this arm is never reached"},
		{"or binds differently", "type S = R Int Int | C Int\nf : S -> Int\nf s =\n\tmatch s\n\t\tR w h | C w => w\n", "every alternative must bind the same names"},
		{"refutable parameter", "f : Option Int -> Int\nf (Some x) = x\n", "line 2, column 4: a parameter is a name or a pattern that every value matches"},
		{"private type in pub", "type T = A\npub f : T -> Int\nf x = 1\n", "line 2, column 1: f is pub, but mentions the type T, which is not"},
		{"chained comparison", "f : Bool\nf = 1 < 2 < 3\n", "line 2, column 11: comparisons do not chain"},
		{"arrow in an arm", "f : Int -> Int\nf n =\n\tmatch n\n\t\t_ -> 1\n", "line 4, column 5: an arm uses =>"},
		{"block ends in let", "f : Int\nf =\n\tlet x = 1\n", "line 3, column 2: a block ends in an expression"},
		{"two expressions", "f : Int\nf =\n\t1\n\t2\n", "line 4, column 2: a block is any number of lets"},
		{"alias cycle", "alias A = [A]\nf : A\nf = []\n", "the alias A refers to itself"},
		{"defined twice", "f : Int\nf = 1\nf : Int\nf = 2\n", "line 3, column 1: f is defined twice"},
		{"unknown record", "type P = { x : Int }\nf : Int\nf =\n\tlet g = \\p -> p.x\n\t1\n", "line 4, column 16: the record whose field this reads must have a known type"},
		{"question in the wrong function", "f : Int -> Int\nf x = (Ok x)?\n", "? returns an Err"},
		{"infinite type", "f : Int\nf =\n\tlet g = \\x -> x x\n\t1\n", "would need a type that holds itself"},
		{"let is not generic", "f : Int\nf =\n\tlet id = \\x -> x\n\tlet a = id \"s\"\n\tid 1\n", "line 5, column 2: expected Int, but this is Str"},
		{"let is not recursive", "f : Int\nf =\n\tlet g = \\x -> g x\n\t1\n", "line 3, column 16: g is not defined"},
		{"too many arguments", "g : Int -> Int\ng x = x\nf : Int\nf = g 1 2\n", "does not take 2 arguments"},
		{"unclosed bracket", "f : Int\nf = (1 +\n", "a bracket is never closed"},
		{"unclosed string", "f : Str\nf = \"abc\n", "line 2, column 5: a string or character is never closed"},
		{"unknown type", "f : Nope\nf = 1\n", "line 1, column 5: Nope is not a type"},
		{"test not Bool", "test 1 + 1\n", "line 1, column 8: expected Bool, but this is Int"},
		{"main type", "pub main : Int -> Int\nmain x = x\n", "p10 runs only a main of type Str -> Str"},
		{"question in a guard", "f : Option Int -> Option Int\nf x =\n\tmatch x\n\t\t_ if x? > 0 => x\n\t\t_ => x\n", "? cannot be used in a guard"},
		{"missing field", "type P = { x : Int, y : Int }\nf : P\nf = P { x = 1 }\n", "P needs the field y"},
		{"or defined", "or : Int\nor = 1\n", "line 1, column 1: expected a declaration, but found or"},
		{"Eq through a type", "type F = F (Int -> Int)\nf : F -> Bool\nf x = x == x\n", "line 3, column 9: Int -> Int cannot be compared"},
		{"constraint of nothing", "f : Ord b. Int -> Int\nf x = x\n", "line 1, column 5: b is not in the signature"},
		{"refutable let", "f : [Int] -> Int\nf xs =\n\tlet x :: _ = xs\n\tx\n", "line 3, column 8: a let takes a pattern that every value matches"},
		{"refutable let of a constructor", "f : Option Int -> Int\nf o =\n\tlet Some x = o\n\tx\n", "a let takes a pattern that every value matches"},
		{"let with parameters", "f : Int\nf =\n\tlet g x = x\n\t1\n", "line 3, column 8: expected ="},
		{"lambda body not indented", "f : [Int]\nf = list.map (\\x ->\nx) []\n", "line 3, column 1: the lines of a lambda's body inside brackets are indented more"},
		{"lambda body dedents", "f : Int\nf =\n\tg (\\x ->\n\t\tx\n\t1)\n", "line 5, column 2: the lines of a lambda's body inside brackets are indented more"},
		{"operator line not indented", "f : Int\nf =\n\tg (\\x ->\n\t\tx\n\t+ 1)\n", "line 5, column 2: the lines of a lambda's body inside brackets are indented more"},
		{"comma after a lambda's body", "f : Int\nf =\n\t(\\x ->\n\t\tx, 1)\n", "line 4, column 4: expected"},
		{"lambda body never closed", "f : Int\nf = (\\x ->\n\tx\n", "a bracket is never closed"},
		{"spaces in a lambda's body", "f : Int\nf = (\\x ->\n  x)\n", "line 3, column 1: a line is indented with tabs, not spaces"},
		{"no layout for other brackets", "f : Int\nf = (match 1\n\t_ => 1)\n", "expected arms on the lines below"},
		{"built-in type", "type Option = A\n", "Option is a built-in type"},
		{"a type's parameter twice", "type T a a = A a\n", "line 1, column 10: a is a parameter already: each parameter of a type needs a name of its own"},
		{"an alias's parameter twice", "pub alias A a b a = (a, b)\n", "line 1, column 17: a is a parameter already: each parameter of a type needs a name of its own"},
		{"a record's parameter twice", "pub(all) type P a a = { x : a }\n", "line 1, column 19: a is a parameter already: each parameter of a type needs a name of its own"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			_, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3")
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "a.l3: line ") {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}

// Names from other files are written with their file's prefix, and each level of a type shows what it says.
func TestL3Files(t *testing.T) {
	t.Parallel()

	shapes := `pub(all) type Pair a = Pair a a

pub(all) type Point = { x : Int, y : Int }

pub type Counter = Counter Int

type Hidden = Hidden

pub start : Counter
start = Counter 0

pub bump : Counter -> Counter
bump (Counter n) = Counter (n + 1)

pub read : Counter -> Int
read (Counter n) = n

pub swap : Pair a -> Pair a
swap (Pair a b) = Pair b a

pub max : Ord a. a -> a -> a
max a b = if a < b then b else a

pub alias Both = Pair Int

secret : Int
secret = 1

pub peek : Int
peek =
	match Hidden
		Hidden => secret
`
	load := func(main string) Loader {
		return files(map[string]string{
			"a.l3":            main,
			"deep/shapes.l3":  shapes,
			"loop.l3":         "use loop2\n",
			"loop2.l3":        "use loop\n",
			"deep/private.l3": "pub z : Int\nz = 1\ntest False\n",
		})
	}
	good := `use deep/shapes as sh
use deep/private
use list

p : sh.Point
p = sh.Point { x = 1, y = 2 }

both : sh.Both
both = sh.Pair 1 2

first : sh.Point -> Int
first point =
	match point
		sh.Point { x } => x

test sh.swap both == sh.Pair 2 1
test first p + p.y == 3
test sh.read (sh.bump sh.start) == 1
test sh.bump sh.start != sh.start
test sh.max "a" "b" == "b" and sh.max 2 1 == 2
test (list.map sh.swap [both] |> list.length) == 1
test private.z == 1

; The name a prefix replaces is free, and fields and types' parameters are apart from values.
type Held list = { sh : list }

pub shapes : Int -> Int
shapes deep = deep + (Held { sh = 1 }).sh

pub main : Str -> Str
main text = text
`
	c, err := compileL3(t, load(good), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	// The tests of the files used are run too, before those of the file that uses them. deep/private's one is False.
	if len(c.Tests) != 8 || c.Tests[0].File != "deep/private.l3" {
		t.Fatalf("%d tests, want 8, the first of deep/private", len(c.Tests))
	}

	for i, test := range c.Tests {
		if o := c.Test(i); Passed(o) != (test.File == "a.l3") {
			t.Errorf("%s line %d: %s %s", test.File, test.Line, o.Status, o.Message)
		}
	}

	// A file may not take the name of one of the standard library.
	_, err = compileL3(t, files(map[string]string{"a.l3": "use list\n", "list.l3": ""}), "a.l3")
	if err == nil || !strings.Contains(err.Error(), "name of a file of the standard library") {
		t.Fatalf("got %v", err)
	}

	bad := []struct {
		name, source, want string
	}{
		{"opaque constructor", "use deep/shapes\nf : Int\nf = shapes.read (shapes.Counter 1)\n", "shapes.Counter belongs to a type that is not pub(all)"},
		{"opaque pattern", "use deep/shapes\nf : shapes.Counter -> Int\nf (shapes.Counter n) = n\n", "shapes.Counter belongs to a type that is not pub(all)"},
		{"private type", "use deep/shapes\nf : shapes.Hidden -> Int\nf x = 1\n", "a.l3: line 2, column 5: shapes.Hidden is not pub"},
		{"private value", "use deep/shapes\nf : Int\nf = shapes.secret\n", "a.l3: line 3, column 5: shapes.secret is not pub"},
		{"no such value", "use deep/shapes\nf : Int\nf = shapes.nothing\n", "deep/shapes has no value nothing"},
		{"no prefix", "use deep/shapes\nf : Int\nf = bump\n", "bump is not defined"},
		{"file not used", "f : Int\nf = shapes.secret\n", "shapes is not defined"},
		{"a parameter named as a prefix", "use list\nf : Int -> Int\nf list = 1\n", "a.l3: line 3, column 3: list is already the prefix of a file: a name may not be shadowed"},
		{"a definition named as a prefix", "use list\nlist : Int\nlist = 1\n", "a.l3: line 2, column 1: list is already the prefix of a file: a name may not be shadowed"},
		{"a definition ahead of its use", "list : Int\nlist = 1\nuse list\n", "a.l3: line 1, column 1: list is already the prefix of a file: a name may not be shadowed"},
		{"a let named as a prefix", "use list\nf : Int\nf =\n\tlet list = 1\n\tlist\n", "a.l3: line 4, column 6: list is already the prefix of a file: a name may not be shadowed"},
		{"a lambda's parameter named as a prefix", "use list\nf : Int\nf = (\\list -> 1) 2\n", "a.l3: line 3, column 7: list is already the prefix of a file: a name may not be shadowed"},
		{"an arm's name named as a prefix", "use list\nf : Int -> Int\nf n =\n\tmatch n\n\t\tlist => 1\n", "a.l3: line 5, column 3: list is already the prefix of a file: a name may not be shadowed"},
		{"as named as a prefix", "use list\nf : Int -> Int\nf (n as list) = n\n", "a.l3: line 3, column 9: list is already the prefix of a file: a name may not be shadowed"},
		{"a punned field named as a prefix", "use list\ntype P = { list : Int }\nf : P -> Int\nf (P { list }) = 1\n", "a.l3: line 4, column 8: list is already the prefix of a file: a name may not be shadowed"},
		{"a property's variable named as a prefix", "use list\ntest for list : Int\n\tTrue\n", "a.l3: line 2, column 10: list is already the prefix of a file: a name may not be shadowed"},
		{"the name after as", "use deep/shapes as sh\nf : Int -> Int\nf sh = 1\n", "a.l3: line 3, column 3: sh is already the prefix of a file: a name may not be shadowed"},
		{"generic stays", "use deep/shapes\nf : Bool\nf = shapes.max True False == True\n", "Bool cannot be ordered"},
		{"cycle", "use loop\n", "loop uses itself"},
		{"missing", "use nothing\n", "cannot find nothing.l3"},
	}

	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			_, err := compileL3(t, load(c.source), "a.l3")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}

// A line may start with a comma, and strings, characters and comments are not looked at.
func TestL3CommaStartsLine(t *testing.T) {
	t.Parallel()

	source := "pub main : Str -> Str\nmain _ =\n\tlet _ = [1\n\t\t, 2\n  , 3\n\t; a , comment\n\t\t, ' ', ',']\n\t\" ,\"\n"
	if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err != nil {
		t.Fatal(err)
	}
}
