package fast

import (
	"strings"
	"testing"
)

// Strings, characters and comments are not looked at for commas.
func TestL3CommaNotLookedAt(t *testing.T) {
	const source string = "use io\npub main : Str -> io.Step\nmain _ =\n\tlet _ = [\n\t\t; a , comment\n\t\t' ',\n\t\t',',\n\t]\n\tio.Step.Write \" ,\" io.Step.Done\n"

	t.Parallel()

	if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err != nil {
		t.Fatal(err)
	}
}

// Each case is refused with a message that names the file, the line, the column and the mistake.
func TestL3Errors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, source, want string
	}{
		{
			name: "space before a comma",
			source: "f : [Int]\nf = [1 , 2]\n",
			want: "line 2, column 8: no space goes before ,",
		},
		{
			name: "a tab before a comma",
			source: "f : (Int, Int)\nf = (1\t, 2)\n",
			want: "line 2, column 8: no space goes before ,",
		},
		{
			name: "space before a comma in constraints",
			source: "f : Ord a , Ord b. a -> b -> Int\nf x y = 1\n",
			want: "line 1, column 11: no space goes before ,",
		},
		{
			name: "space before a comma in a record",
			source: "type P = { x : Int , y : Int }\n",
			want: "line 1, column 20: no space goes before ,",
		},
		{
			name: "space before a comma after a line's first",
			source: "f : [Int]\nf = [1\n\t, 2 , 3]\n",
			want: "line 3, column 6: no space goes before ,",
		},
		{
			name: "an alternative twice",
			source: "f : Int -> Int\nf match\n\t1 | 1 => 1\n\t_ => 0\n",
			want: "line 3, column 6: this alternative is never reached",
		},
		{
			name: "an alternative after _",
			source: "f : Int -> Int\nf match\n\t_ | 1 => 0\n",
			want: "line 3, column 6: this alternative is never reached",
		},
		{
			name: "an alternative that an arm above takes",
			source: "f : Int -> Int\nf match\n\t1 => 1\n\t2 | 1 => 2\n\t_ => 0\n",
			want: "line 4, column 6: this alternative is never reached",
		},
		{
			name: "a string alternative an arm above takes",
			source: "f : Str -> Int\nf match\n\t\"a\" | \"b\" => 1\n\t\"c\" | \"a\" => 2\n\t_ => 0\n",
			want: "line 4, column 8: this alternative is never reached",
		},
		{
			name: "an alternative on its own line",
			source: "f : Int -> Int\nf match\n\t1 | 2\n\t| 1 => 1\n\t_ => 0\n",
			want: "line 4, column 4: this alternative is never reached",
		},
		{
			name: "a nested alternative",
			source: "f : Option Int -> Int\nf match\n\tSome 1 => 1\n\tSome (1 | 2) => 2\n\t_ => 0\n",
			want: "line 4, column 8: this alternative is never reached",
		},
		{
			name: "a nested alternative under one already covered",
			source: "f : Option Int -> Int\nf match\n\tSome _ | Some (1 | 2) => 0\n\t_ => 1\n",
			want: "line 3, column 11: this alternative is never reached",
		},
		{
			name: "a nested alternative in a tuple",
			source: "f : (Bool, Int) -> Int\nf match\n\t(_, 3) => 1\n\t(True | False, 2 | 3) => 2\n\t_ => 0\n",
			want: "line 4, column 21: this alternative is never reached",
		},
		{
			name: "constructors all taken",
			source: "type T = A | B | C Int\nf : T -> Int\nf match\n\tT.A | T.B => 1\n\tT.C _ | T.B => 2\n",
			want: "line 5, column 10: this alternative is never reached",
		},
		{
			name: "an alternative in a let",
			source: "f : Int -> Int\nf n =\n\tlet (_ | 1) = n\n\t0\n",
			want: "line 3, column 11: this alternative is never reached",
		},
		{
			name: "an alternative in a parameter",
			source: "f : Int -> Int\nf (_ | 1) = 0\n",
			want: "line 2, column 8: this alternative is never reached",
		},
		{
			name: "an alternative in a lambda's parameter",
			source: "f : Int\nf = (\\(_ | 1) -> 0) 2\n",
			want: "line 2, column 12: this alternative is never reached",
		},
		{
			name: "an alternative after is",
			source: "f : Int -> Bool\nf n = n is 1 | 2 | 1\n",
			want: "line 2, column 20: this alternative is never reached",
		},
		{
			name: "_ before an alternative after is",
			source: "f : Int -> Bool\nf n = n is _ | 1\n",
			want: "line 2, column 16: this alternative is never reached",
		},
		{
			name: "not x is",
			source: "f : Bool -> Bool\nf b = not b is True\n",
			want: "line 2, column 7: not takes only what is right after it, so this could be read two ways: write x is not P (or not (x is P))",
		},
		{
			name: "not after and",
			source: "f : Bool -> Bool\nf b = b and not b is True\n",
			want: "line 2, column 13: not takes only what is right after it, so this could be read two ways: write x is not P (or not (x is P))",
		},
		{
			name: "not (x) is",
			source: "f : Bool -> Bool\nf b = not (b) is True\n",
			want: "line 2, column 7: not takes only what is right after it, so this could be read two ways: write x is not P (or not (x is P))",
		},
		{
			name: "not x ? is",
			source: "f : Option Bool -> Option Bool\nf o = Some (not o? is True)\n",
			want: "line 2, column 13: not takes only what is right after it, so this could be read two ways: write x is not P (or not (x is P))",
		},
		{
			name: "not of a call is",
			source: "f : [Int] -> Bool\nf l = not list.any (\\n -> n == 1) l is False\n",
			want: "line 2, column 7: not takes only what is right after it, so this could be read two ways: write x is not P (or not (x is P))",
		},
		{
			name: "not x is not",
			source: "f : Bool -> Bool\nf b = not b is not True\n",
			want: "line 2, column 7: not takes only what is right after it",
		},
		{
			name: "is not binds",
			source: "f : Option Int -> Bool\nf o = o is not Some x\n",
			want: "line 2, column 21: the pattern after is binds no names",
		},
		{
			name: "is not chains",
			source: "f : Int -> Bool\nf n = n is not 1 is True\n",
			want: "line 2, column 18: comparisons do not chain",
		},
		{
			name: "== after is not",
			source: "f : Int -> Bool\nf n = n is not 1 == True\n",
			want: "line 2, column 18: comparisons do not chain",
		},
		{
			name: "is not without a space",
			source: "f : Option Int -> Bool\nf o = o is not(Some _)\n",
			want: "line 2, column 9: put a space on both sides of is not",
		},
		{
			name: "is not without a pattern",
			source: "f : Int -> Bool\nf n = n is not + 1\n",
			want: "line 2, column 16: expected a pattern, but found +",
		},
		{
			name: "is not twice",
			source: "f : Int -> Bool\nf n = n is not not 1\n",
			want: "line 2, column ",
		},
		{
			name: "is not of another type",
			source: "f : Int -> Bool\nf n = n is not \"a\"\n",
			want: "line 2, column 16: expected Int, but this is Str",
		},
		{
			name: "is not where no Bool goes",
			source: "f : Int -> Int\nf n = n is not 1\n",
			want: "line 2, column 9: expected Int, but this is Bool",
		},
		{
			name: "an alternative after is not",
			source: "f : Int -> Bool\nf n = n is not 1 | 1\n",
			want: "line 2, column 20: this alternative is never reached",
		},
		{
			name: "comma in a list",
			source: "f : [Int]\nf = [1,2]\n",
			want: "line 2, column 7: put a space or a new line after ,",
		},
		{
			name: "comma in a tuple",
			source: "f : (Int, Int)\nf = (1,2)\n",
			want: "line 2, column 7: put a space or a new line after ,",
		},
		{
			name: "comma in a tuple's type",
			source: "f : (Int,Int)\nf = (1, 2)\n",
			want: "line 1, column 9: put a space or a new line after ,",
		},
		{
			name: "comma in a record type",
			source: "type P = { x : Int,y : Int }\n",
			want: "line 1, column 19: put a space or a new line after ,",
		},
		{
			name: "comma in constraints",
			source: "f : Ord a,Ord b. a -> b -> Int\nf x y = 1\n",
			want: "line 1, column 10: put a space or a new line after ,",
		},
		{
			name: "comma in a property",
			source: "test for x : Int,y : Int\n\tx + y == y + x\n",
			want: "line 1, column 17: put a space or a new line after ,",
		},
		{
			name: "comma before a comment",
			source: "f : [Int]\nf = [1,; one\n\t2]\n",
			want: "line 2, column 7: put a space or a new line after ,",
		},
		{
			name: "comma before a bracket",
			source: "f : [Int]\nf = [1,]\n",
			want: "line 2, column 7: put a space or a new line after ,",
		},
		{
			name: "comma at the end of the file",
			source: "f : [Int]\nf = [1,",
			want: "line 2, column 7: put a space or a new line after ,",
		},
		{
			name: "comma first of all",
			source: ",a\n",
			want: "line 1, column 1: put a space or a new line after ,",
		},
		{
			name: "comment after code",
			source: "f : Int ; one\nf = 1\n",
			want: "line 1, column 9: a comment goes on a line of its own",
		},
		{
			name: "comment after a body",
			source: "f : Int\nf = 1;\n",
			want: "line 2, column 6: a comment goes on a line of its own",
		},
		{
			name: "comment in brackets",
			source: "f : [Int]\nf = [1, ; one\n\t2]\n",
			want: "line 2, column 9: a comment goes on a line of its own",
		},
		{
			name: "comment after a bracket",
			source: "f : [Int]\nf = (; one\n\t[1])\n",
			want: "line 2, column 6: a comment goes on a line of its own",
		},
		{
			name: "comment after a lambda's arrow",
			source: "f : Int\nf = g (\\x -> ; one\n\tx)\n",
			want: "line 2, column 14: a comment goes on a line of its own",
		},
		{
			name: "as after a constructor's value",
			source: "f : Option Int -> Int\nf match\n\tSome x as y => x\n\t_ => 0\n",
			want: "line 3, column 9: as follows a pattern that needs no brackets",
		},
		{
			name: "as after ::",
			source: "f : [Int] -> Int\nf match\n\th :: t as xs => h\n\t_ => 0\n",
			want: "line 3, column 9: as follows a pattern that needs no brackets",
		},
		{
			name: "as after |",
			source: "f : Int -> Int\nf match\n\t1 | 2 as m => m\n\t_ => 0\n",
			want: "line 3, column 8: as follows a pattern that needs no brackets",
		},
		{
			name: "| after as",
			source: "f : Int -> Int\nf match\n\t1 as m | 2 => m\n\t_ => 0\n",
			want: "line 3, column 9: as follows a pattern that needs no brackets",
		},
		{
			name: "| below as",
			source: "f : Int -> Int\nf match\n\t1 as m\n\t| 2 => m\n\t_ => 0\n",
			want: "line 4, column 2: as follows a pattern that needs no brackets",
		},
		{
			name: ":: after as",
			source: "f : [Int] -> Int\nf match\n\th as x :: t => h\n\t_ => 0\n",
			want: "line 3, column 9: as follows a pattern that needs no brackets",
		},
		{
			name: "as twice",
			source: "f : Int -> Int\nf n =\n\tlet a as b as c = n\n\tc\n",
			want: "line 3, column 13: as follows a pattern that needs no brackets",
		},
		{
			name: "as on a parameter",
			source: "f : Int -> Int\nf x as y = x\n",
			want: "line 2, column 5: as follows a pattern that needs no brackets",
		},
		{
			name: "as on a lambda's parameter",
			source: "f : Int\nf = (\\x as y -> x) 1\n",
			want: "line 2, column 9: as follows a pattern that needs no brackets",
		},
		{
			name: "as after :. says what to write",
			source: "f : Str -> Int\nf match\n\tc :. _ as s => c\n\t_ => 0\n",
			want: "line 3, column 9: as follows a pattern that needs no brackets, and no ::, :. or | follows its name: write (c :. _) as s",
		},
		{
			name: "as on a value before alternatives",
			source: "f : Option Int -> Int\nf match\n\tSome 1 as y | None => 1\n\t_ => 0\n",
			want: "line 3, column 9: as follows a pattern that needs no brackets, and no ::, :. or | follows its name: write (Some 1 | …) as y",
		},
		{
			name: "a library file that is not used",
			source: "x : Int\nx = str.length \"\"\n",
			want: "line 2, column 5: str is not defined: add use str, a file of the library",
		},
		{
			name: "no file of the library",
			source: "x : Int\nx = strr.length \"\"\n",
			want: "line 2, column 5: strr is not defined",
		},
		{
			name: "as with no name",
			source: "f : Int -> Int\nf n =\n\tlet a as _ = n\n\ta\n",
			want: "line 3, column 11: expected a name, but found _",
		},
		{
			name: "as binds twice",
			source: "f : (Int, Int) -> Int\nf t =\n\tlet (a, b) as a = t\n\tb\n",
			want: "line 3, column 16: a is bound twice",
		},
		{
			name: "as in one alternative",
			source: "f : Int -> Int\nf match\n\t(1 as m) | 2 => 0\n\t_ => 0\n",
			want: "every alternative must bind the same names",
		},
		{
			name: "as does not cover",
			source: "f : Option Int -> Int\nf match\n\t(Some _) as s => 0\n",
			want: "match does not cover None",
		},
		{
			name: "as is not reached",
			source: "f : Int -> Int\nf match\n\t_ => 1\n\t0 as z => z\n",
			want: "line 4, column 2: this arm is never reached",
		},
		{
			name: "refutable let with as",
			source: "f : Option Int -> Int\nf o =\n\tlet (Some x) as s = o\n\tx\n",
			want: "a let takes a pattern that every value matches",
		},
		{
			name: "is binds a name",
			source: "f : Int -> Bool\nf n = n is m\n",
			want: "line 2, column 12: every value matches the pattern after is, so it tests nothing: to compare with a value, use ==, and to name the value or its parts, use let, or write the value where a name is used",
		},
		{
			name: "is binds in a constructor",
			source: "f : Option Int -> Bool\nf o = o is Some x\n",
			want: "line 2, column 17: the pattern after is binds no names: write _ in place of x, or compare with ==",
		},
		{
			name: "is binds with as",
			source: "f : Int -> Bool\nf n = n is 1 as one\n",
			want: "line 2, column 17: the pattern after is binds no names: write _ in place of one, or compare with ==",
		},
		{
			name: "is binds in one alternative",
			source: "f : [Int] -> Bool\nf l = l is [] | h :: _\n",
			want: "line 2, column 12: every value matches the pattern after is, so it tests nothing: to compare with a value, use ==, and to name the value or its parts, use let, or write the value where a name is used",
		},
		{
			name: "is binds a punned field",
			source: "type P = {\n\tx : Int,\n}\nf : P -> Bool\nf p = p is P { x }\n",
			want: "every value matches the pattern after is, so it tests nothing: to compare with a value, use ==, and to name the value or its parts, use let, or write the value where a name is used",
		},
		{
			name: "is twice",
			source: "f : Int -> Bool\nf n = n is 1 is True\n",
			want: "line 2, column 14: comparisons do not chain",
		},
		{
			name: "is after ==",
			source: "f : Int -> Bool\nf n = n == 1 is True\n",
			want: "line 2, column 14: comparisons do not chain",
		},
		{
			name: "== after is",
			source: "f : Int -> Bool\nf n = n is 1 == True\n",
			want: "line 2, column 14: comparisons do not chain",
		},
		{
			name: "is without a space",
			source: "f : Option Int -> Bool\nf o = o is(Some _)\n",
			want: "line 2, column 9: put a space on both sides of is",
		},
		{
			name: "is with no pattern",
			source: "f : Int -> Bool\nf n = n is + 1\n",
			want: "line 2, column 12: expected a pattern, but found +",
		},
		{
			name: "is of another type",
			source: "f : Int -> Bool\nf n = n is \"a\"\n",
			want: "line 2, column 12: expected Int, but this is Str",
		},
		{
			name: "not without brackets",
			source: "f : Option Int -> Bool\nf o = not o is None\n",
			want: "line 2, column 7: not takes only what is right after it",
		},
		{
			name: "a name called is",
			source: "f : Int\nf =\n\tlet is = 1\n\t2\n",
			want: "line 3, column 6: expected a pattern, but found is",
		},
		{
			name: "spaces",
			source: "f : Int\nf =\n  1\n",
			want: "line 3, column 1: a line is indented with tabs, not spaces",
		},
		{
			name: "no signature",
			source: "f = 1\n",
			want: "line 1, column 1: f has no signature directly above it",
		},
		{
			name: "signature apart",
			source: "f : Int\ng : Int\ng = 1\nf = 2\n",
			want: "line 1, column 1: f has a signature but no definition directly below it",
		},
		{
			name: "signature alone",
			source: "f : Int\n",
			want: "line 1, column 1: f has a signature but no definition",
		},
		{
			name: "unbound",
			source: "f : Int\nf = g\n",
			want: "line 2, column 5: g is not defined",
		},
		{
			name: "mismatch",
			source: "f : Int\nf = \"a\"\n",
			want: "line 2, column 5: expected Int, but this is Str",
		},
		{
			name: "fixed variable",
			source: "f : a -> a\nf x = 1\n",
			want: "line 2, column 7: expected a, but this is Int",
		},
		{
			name: "missing constraint",
			source: "f : a -> a -> Bool\nf x y = x < y\n",
			want: "line 2, column 11: this needs Ord a in the signature",
		},
		{
			name: "comparing functions",
			source: "f : Bool\nf = (\\x -> x) == (\\y -> y)\n",
			want: "line 2, column 15: _ -> _ cannot be compared: it holds a function",
		},
		{
			name: "map as key",
			source: "use map\nf : Int\nf =\n\tlet m = map.put map.empty (map.put map.empty 1 1) 2\n\t1\n",
			want: "cannot be a map key",
		},
		{
			name: "not covered",
			source: "type T = A | B Int\nf : T -> Int\nf match\n\tT.A => 1\n",
			want: "line 3, column 3: match does not cover (T.B _)",
		},
		{
			name: "tuple not covered",
			source: "f : ([Int], Bool) -> Int\nf match\n\t([], _) => 1\n\t(_ :: _, True) => 1\n",
			want: "match does not cover ((_ :: _), False)",
		},
		{
			name: "guard does not cover",
			source: "f : Int -> Int\nf match\n\tn if n > 0 => 1\n",
			want: "match does not cover _",
		},
		{
			name: "unreachable",
			source: "f : Int -> Int\nf match\n\t_ => 1\n\t0 => 2\n",
			want: "line 4, column 2: this arm is never reached",
		},
		{
			name: "or binds differently",
			source: "type S = R Int Int | C Int\nf : S -> Int\nf match\n\tS.R w h | S.C w => w\n",
			want: "every alternative must bind the same names",
		},
		{
			name: "refutable parameter",
			source: "f : Option Int -> Int\nf (Some x) = x\n",
			want: "line 2, column 4: a parameter is a name or a pattern that every value matches",
		},
		{
			name: "private type in pub",
			source: "type T = A\npub f : T -> Int\nf x = 1\n",
			want: "line 2, column 1: f is pub, but mentions the type T, which is not",
		},
		{
			name: "chained comparison",
			source: "f : Bool\nf = 3 > 2 > 1\n",
			want: "line 2, column 11: comparisons do not chain",
		},
		{
			name: "arrow in an arm",
			source: "f : Int -> Int\nf match\n\t_ -> 1\n",
			want: "line 3, column 4: an arm uses =>",
		},
		{
			name: "block ends in let",
			source: "f : Int\nf =\n\tlet x = 1\n",
			want: "line 3, column 2: a block ends in an expression",
		},
		{
			name: "two expressions",
			source: "f : Int\nf =\n\t1\n\t2\n",
			want: "line 4, column 2: a block is any number of lets",
		},
		{
			name: "alias cycle",
			source: "alias A = [A]\nf : A\nf = []\n",
			want: "the alias A refers to itself",
		},
		{
			name: "defined twice",
			source: "f : Int\nf = 1\nf : Int\nf = 2\n",
			want: "line 3, column 1: f is defined twice",
		},
		{
			name: "unknown record",
			source: "type P = {\n\tx : Int,\n}\nf : Int\nf =\n\tlet g = \\p -> p.x\n\t1\n",
			want: "line 6, column 16: the record whose field this reads must have a known type",
		},
		{
			name: "question in the wrong function",
			source: "f : Int -> Int\nf x = (Ok x)?\n",
			want: "? returns an Err",
		},
		{
			name: "infinite type",
			source: "f : Int\nf =\n\tlet g = \\x -> x x\n\t1\n",
			want: "would need a type that holds itself",
		},
		{
			name: "let is not generic",
			source: "f : Int\nf =\n\tlet id = \\x -> x\n\tlet a = id \"s\"\n\tid 1\n",
			want: "line 5, column 2: expected Int, but this is Str",
		},
		{
			name: "let is not recursive",
			source: "f : Int\nf =\n\tlet g = \\x -> g x\n\t1\n",
			want: "line 3, column 16: g is not defined",
		},
		{
			name: "too many arguments",
			source: "g : Int -> Int\ng x = x\nf : Int\nf = g 1 2\n",
			want: "does not take 2 arguments",
		},
		{
			name: "unclosed bracket",
			source: "f : Int\nf = (1 +\n",
			want: "a bracket is never closed",
		},
		{
			name: "unclosed string",
			source: "f : Str\nf = \"abc\n",
			want: "line 2, column 5: a string or character is never closed",
		},
		{
			name: "unknown type",
			source: "f : Nope\nf = 1\n",
			want: "line 1, column 5: Nope is not a type",
		},
		{
			name: "test not Bool",
			source: "test 1 + 1\n",
			want: "line 1, column 8: expected Bool, but this is Int",
		},
		{
			name: "main type",
			source: "pub main : Int -> Int\nmain x = x\n",
			want: "p11 runs only a main of type Str -> io.Step",
		},
		{
			name: "question in a guard",
			source: "f : Option Int -> Option Int\nf x =\n\tmatch (x, 0)\n\t\t(_, _) if x? > 0 => x\n\t\t_ => x\n",
			want: "? cannot be used in a guard",
		},
		{
			name: "missing field",
			source: "type P = {\n\tx : Int,\n\ty : Int,\n}\nf : P\nf = P {\n\tx = 1,\n}\n",
			want: "P needs the field y",
		},
		{
			name: "or defined",
			source: "or : Int\nor = 1\n",
			want: "line 1, column 1: expected a declaration, but found or",
		},
		{
			name: "Eq through a type",
			source: "type F = F (Int -> Int)\nf : F -> Bool\nf x = x == x\n",
			want: "line 3, column 9: Int -> Int cannot be compared",
		},
		{
			name: "constraint of nothing",
			source: "f : Ord b. Int -> Int\nf x = x\n",
			want: "line 1, column 5: b is not in the signature",
		},
		{
			name: "refutable let",
			source: "f : [Int] -> Int\nf xs =\n\tlet x :: _ = xs\n\tx\n",
			want: "line 3, column 8: a let takes a pattern that every value matches",
		},
		{
			name: "refutable let of a constructor",
			source: "f : Option Int -> Int\nf o =\n\tlet Some x = o\n\tx\n",
			want: "a let takes a pattern that every value matches",
		},
		{
			name: "let with parameters",
			source: "f : Int\nf =\n\tlet g x = x\n\t1\n",
			want: "line 3, column 8: expected =",
		},
		{
			name: "lambda body not indented",
			source: "f : [Int]\nf = list.map (\\x ->\nx) []\n",
			want: "line 3, column 1: the lines of a lambda's body inside brackets are indented more",
		},
		{
			name: "lambda body dedents",
			source: "f : Int\nf =\n\tg (\\x ->\n\t\tx\n\t1)\n",
			want: "line 5, column 2: the lines of a lambda's body inside brackets are indented more",
		},
		{
			name: "operator line not indented",
			source: "f : Int\nf =\n\tg (\\x ->\n\t\tx\n\t+ 1)\n",
			want: "line 5, column 2: the lines of a lambda's body inside brackets are indented more",
		},
		{
			name: "comma after a lambda's body",
			source: "f : Int\nf =\n\t(\\x ->\n\t\tx, 1\n\t)\n",
			want: "line 3, column 3: nothing follows the opening bracket",
		},
		{
			name: "lambda body never closed",
			source: "f : Int\nf = (\\x ->\n\tx\n",
			want: "a bracket is never closed",
		},
		{
			name: "spaces in a lambda's body",
			source: "f : Int\nf = (\\x ->\n  x)\n",
			want: "line 3, column 1: a line is indented with tabs, not spaces",
		},
		{
			name: "no layout for other brackets",
			source: "f : Int\nf = (match 1\n\t_ => 1\n)\n",
			want: "expected arms on the lines below",
		},
		{
			name: "built-in type",
			source: "type Option = A\n",
			want: "Option is a built-in type",
		},
		{
			name: "a type's parameter twice",
			source: "type T a a = A a\n",
			want: "line 1, column 10: a is a parameter already: each parameter of a type needs a name of its own",
		},
		{
			name: "an alias's parameter twice",
			source: "pub alias A a b a = (a, b)\n",
			want: "line 1, column 17: a is a parameter already: each parameter of a type needs a name of its own",
		},
		{
			name: "a record's parameter twice",
			source: "pub(all) type P a a = { x : a }\n",
			want: "line 1, column 19: a is a parameter already: each parameter of a type needs a name of its own",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if _, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "a.l3: line ") {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}

// Names from other files are written with their file's prefix, and each level of a type shows what it says.
func TestL3Files(t *testing.T) {
	const (
		shapes string = `pub(all) type Pair a = Pair a a

pub(all) type Point = {
	x : Int,
	y : Int,
}

pub type Counter = Counter Int

type Hidden = Hidden

pub start : Counter
start = Counter.Counter 0

pub bump : Counter -> Counter
bump (Counter.Counter n) = Counter.Counter (n + 1)

pub read : Counter -> Int
read (Counter.Counter n) = n

pub swap : Pair a -> Pair a
swap (Pair.Pair a b) = Pair.Pair b a

pub max : Ord a. a -> a -> a
max a b = if a < b then b else a

pub alias Both = Pair Int

secret : Int
secret = 1

pub peek : Int
peek =
	match Hidden.Hidden
		Hidden.Hidden => secret
`
		good string = `use deep/shapes as sh
use deep/private
use io
use list

p : sh.Point
p = sh.Point {
	x = 1,
	y = 2,
}

both : sh.Both
both = sh.Pair.Pair 1 2

first : sh.Point -> Int
first match
	sh.Point { x } => x

test sh.swap both == sh.Pair.Pair 2 1
test first p + p.y == 3
test sh.read (sh.bump sh.start) == 1
test sh.bump sh.start != sh.start
test sh.max "a" "b" == "b" and sh.max 2 1 == 2
test (list.map sh.swap [both] |> list.length) == 1
test private.z == 1

; The name a prefix replaces is free, and fields and types' parameters are apart from values.
type Held list = {
	sh : list,
}

pub shapes : Int -> Int
shapes deep = deep + (Held {
	sh = 1,
}).sh

pub main : Str -> io.Step
main _ = io.filter (\text -> text)
`
	)

	t.Parallel()

	load := func(main string) Loader {
		return files({
			"a.l3": main,
			"deep/private.l3": "pub z : Int\nz = 1\ntest False\n",
			"deep/shapes.l3": shapes,
			"loop.l3": "use loop2\n",
			"loop2.l3": "use loop\n",
		})
	}

	c, err := compileL3(t, load(good), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	// The tests of the files used are run too, before those of the file that uses them. deep/private's one is False.
	if len(c.Tests) != 8 || c.Tests[0].File != "deep/private.l3" {
		t.Fatalf("%d tests, want 8, the first of deep/private", len(c.Tests))
	}

	for i, test := range c.Tests {
		if o, _, _ := c.RunTest(i); Passed(o) != (test.File == "a.l3") {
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
		{
			name: "opaque constructor",
			source: "use deep/shapes\nf : Int\nf = shapes.read (shapes.Counter.Counter 1)\n",
			want: "shapes.Counter.Counter belongs to a type that is not pub(all)",
		},
		{
			name: "opaque pattern",
			source: "use deep/shapes\nf : shapes.Counter -> Int\nf (shapes.Counter.Counter n) = n\n",
			want: "shapes.Counter.Counter belongs to a type that is not pub(all)",
		},
		{
			name: "private type",
			source: "use deep/shapes\nf : shapes.Hidden -> Int\nf x = 1\n",
			want: "a.l3: line 2, column 5: shapes.Hidden is not pub",
		},
		{
			name: "private value",
			source: "use deep/shapes\nf : Int\nf = shapes.secret\n",
			want: "a.l3: line 3, column 5: shapes.secret is not pub",
		},
		{
			name: "no such value",
			source: "use deep/shapes\nf : Int\nf = shapes.nothing\n",
			want: "deep/shapes has no value nothing",
		},
		{
			name: "no prefix",
			source: "use deep/shapes\nf : Int\nf = bump\n",
			want: "bump is not defined",
		},
		{
			name: "file not used",
			source: "f : Int\nf = shapes.secret\n",
			want: "shapes is not defined",
		},
		{
			name: "a parameter named as a prefix",
			source: "use list\nf : Int -> Int\nf list = 1\n",
			want: "a.l3: line 3, column 3: list is already the prefix of a file: a name may not be shadowed",
		},
		{
			name: "a definition named as a prefix",
			source: "use list\nlist : Int\nlist = 1\n",
			want: "a.l3: line 2, column 1: list is already the prefix of a file: a name may not be shadowed",
		},
		{
			name: "a definition ahead of its use",
			source: "list : Int\nlist = 1\nuse list\n",
			want: "a.l3: line 1, column 1: list is already the prefix of a file: a name may not be shadowed",
		},
		{
			name: "a let named as a prefix",
			source: "use list\nf : Int\nf =\n\tlet list = 1\n\tlist\n",
			want: "a.l3: line 4, column 6: list is already the prefix of a file: a name may not be shadowed",
		},
		{
			name: "a lambda's parameter named as a prefix",
			source: "use list\nf : Int\nf = (\\list -> 1) 2\n",
			want: "a.l3: line 3, column 7: list is already the prefix of a file: a name may not be shadowed",
		},
		{
			name: "an arm's name named as a prefix",
			source: "use list\nf : Int -> Int\nf match\n\tlist => 1\n",
			want: "a.l3: line 4, column 2: list is already the prefix of a file: a name may not be shadowed",
		},
		{
			name: "as named as a prefix",
			source: "use list\nf : Int -> Int\nf (n as list) = n\n",
			want: "a.l3: line 3, column 9: list is already the prefix of a file: a name may not be shadowed",
		},
		{
			name: "a punned field named as a prefix",
			source: "use list\ntype P = {\n\tlist : Int,\n}\nf : P -> Int\nf (P { list }) = 1\n",
			want: "a.l3: line 6, column 8: list is already the prefix of a file: a name may not be shadowed",
		},
		{
			name: "a property's variable named as a prefix",
			source: "use list\ntest for list : Int\n\tTrue\n",
			want: "a.l3: line 2, column 10: list is already the prefix of a file: a name may not be shadowed",
		},
		{
			name: "the name after as",
			source: "use deep/shapes as sh\nf : Int -> Int\nf sh = 1\n",
			want: "a.l3: line 3, column 3: sh is already the prefix of a file: a name may not be shadowed",
		},
		{
			name: "generic stays",
			source: "use deep/shapes\nf : Bool\nf = shapes.max True False == True\n",
			want: "Bool cannot be ordered",
		},
		{
			name: "cycle",
			source: "use loop\n",
			want: "loop uses itself",
		},
		{
			name: "missing",
			source: "use nothing\n",
			want: "cannot find nothing.l3",
		},
	}

	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if _, err := compileL3(t, load(c.source), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}

// The files of the library that a message says to use are those there are, but the prelude.
func TestL3LibraryNames(t *testing.T) {
	t.Parallel()

	entries, err := stdFiles.ReadDir("std")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".l3")
		if name == "prelude" {
			continue
		}

		_, err := compileL3(t, files(map[string]string{
			"a.l3": "x : Int\nx = " + name + ".nothing\ntest x == 1\n",
		}), "a.l3")

		if err == nil || !strings.Contains(err.Error(), "add use "+name+",") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
