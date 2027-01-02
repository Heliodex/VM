package fast

import (
	"fmt"
	"strings"
	"testing"
)

// Arms that share a pattern write it once, with their conditions below it, and an is in a condition binds names.
func TestL3ConditionsUnderAPattern(t *testing.T) {
	const (
		// types is lines 1 to 9.
		types string = `check : Int -> Result Int Str
check n = if n > 0 then Ok n else Err "none"

half : Int -> Option Int
half n = if n % 2 == 0 then Some (n / 2) else None

type T = | A Int | B Int Int

`
		used string = `
test check 1 == Ok 1 and half 4 == Some 2 and all (T.A 1) + all (T.B 1 2) == 4

all : T -> Int
all match
	T.A n => n
	T.B n m => n + m
`
		same string = "write the pattern once, with its conditions below it"
		binds string = "the pattern after is binds no names"
		indent string = "the conditions under a pattern are indented by one tab more than it"
		inGuard string = "? cannot be used in a guard"
		inGroup string = "? cannot be used in a condition under a pattern"
	)

	t.Parallel()

	one := func(name, body, want string) l3Source {
		return {
			name: name,
			source: types + body + used,
			want: want,
		}
	}

	runSources(t, {
		one("conditions in turn", "f : [Int] -> Int\nf match\n\t[] => 0\n\tx :: rest\n\t\tif x < 0 => -1\n\t\tif x == 0 => 100\n\t\tif x < 10 => x + f rest\n\t\telse => 1\n\ntest f [] == 0 and f [-5] == -1 and f [0] == 100 and f [3, 20] == 4 and f [3, 4] == 7\n", ""),
		one("the names of the pattern in every line", "f : T -> Int\nf match\n\tT.B a b\n\t\tif a > b => a\n\t\tif a < b => b\n\t\telse => a + b\n\tT.A a => a\n\ntest f (T.B 2 1) == 2 and f (T.B 1 2) == 2 and f (T.B 3 3) == 6 and f (T.A 9) == 9\n", ""),
		one("bodies as blocks", "f : Int -> Int\nf match\n\tn\n\t\tif n > 0 =>\n\t\t\tlet a = n * 2\n\t\t\ta + 1\n\t\telse =>\n\t\t\t0\n\ntest f 2 == 5 and f 0 == 0\n", ""),
		one("two groups, and arms after", "f : [Int] -> Int\nf match\n\tx :: []\n\t\tif x > 0 => 1\n\t\telse => 2\n\tx :: _\n\t\tif x > 0 => 3\n\t\telse => 4\n\t[] => 5\n\ntest f [1] == 1 and f [0] == 2 and f [1, 1] == 3 and f [0, 1] == 4 and f [] == 5\n", ""),
		one("alternatives on lines of their own", "f : Int -> Int -> Int\nf n m =\n\tmatch n\n\t\t1\n\t\t| 2\n\t\t| 3\n\t\t\tif m > 0 => 10\n\t\t\telse => 20\n\t\t_ => 30\n\ntest f 2 1 == 10 and f 3 0 == 20 and f 4 1 == 30\n", ""),
		one("inside a lambda in brackets", "over : (Int -> Int) -> Int -> Int\nover g n = g n\n\nf : Int -> Int\nf n =\n\tover (\\m ->\n\t\tmatch m\n\t\t\tk\n\t\t\t\tif k > 0 => 1\n\t\t\t\telse => 2\n\t) n\n\ntest f 1 == 1 and f 0 == 2\n", ""),
		one("? in a body", "f : [Int] -> Result Int Str\nf xs =\n\tlet a =\n\t\tmatch xs\n\t\t\t[] => 0\n\t\t\tx :: _\n\t\t\t\tif x > 5 => check (x + 100) ?\n\t\t\t\telse => check x ?\n\tOk (a + 1)\n\ntest f [] == Ok 1 and f [6] == Ok 107 and f [2] == Ok 3 and f [0] == Err \"none\"\n", ""),
		one("marks in the bodies of arms that end the function", "inc : Int -> Int\ninc n = n + 1\n\nf : Int -> Int -> Int\nf k n =\n\tmatch k\n\t\tm\n\t\t\tif m > 0 =>\n\t\t\t\tinc @n\n\t\t\t\tn\n\t\t\telse => n\n\ntest f 1 0 == 1 and f 0 0 == 0\n", ""),
		one("is in a guard", "f : Int -> Int\nf n =\n\tmatch (n, 0)\n\t\t(m, _) if half m is Some h => h\n\t\t_ => n\n\ntest f 8 == 4 and f 7 == 7\n", ""),
		one("is in the condition of an if", "f : Int -> Int\nf n = if half n is Some h then h else n\n\ntest f 8 == 4 and f 7 == 7\n", ""),
		one("is in a line under a pattern", "f : [Int] -> Int\nf match\n\t[] => 0\n\tx :: rest\n\t\tif half x is Some h => h + f rest\n\t\tif check x is Ok y => y * 1000\n\t\telse => 1\n\ntest f [4, 6] == 5 and f [3] == 3000 and f [-1] == 1\n", ""),
		one("is in an if without else", "add : Int -> Int -> Int\nadd by s = s + by\n\nf : Int -> Int\nf n =\n\tif half n is Some h then\n\t\tadd h @n\n\tn\n\ntest f 8 == 12 and f 7 == 7\n", ""),
		one("names seen by the operands after", "f : Int -> Int\nf n = if half n is Some h and half h is Some g and g > 0 then g else -1\n\ntest f 8 == 2 and f 6 == -1 and f 7 == -1 and f 0 == -1\n", ""),
		one("names seen in a guard after an operand that does not bind", "f : Int -> Int\nf k =\n\tmatch (k, 0)\n\t\t(n, _) if n > 0 and half n is Some h and h > 1 => h\n\t\t_ => k\n\ntest f 8 == 4 and f 2 == 2 and f -4 == -4\n", ""),
		one("brackets round an and", "f : Int -> Int\nf n = if (half n is Some h and h > 0) and half h is Some g then g + h else 0\n\ntest f 8 == 6 and f 0 == 0\n", ""),
		one("an operand asked only when those before hold", "f : Int -> Int\nf n = if n > 0 and half (n - 1) is Some h and h > 2 then h else 0\n\ntest f 0 == 0 and f 9 == 4 and f 8 == 0\n", ""),
		one("the value is computed only when it is reached", "f : Int -> Int\nf n =\n\tlet a = [n]\n\tif a is [m] and m > 0 and half m is Some h then\n\t\th\n\telse\n\t\t0\n\ntest f 4 == 2 and f -4 == 0\n", ""),
		one("constructors and tuples", "f : T -> T -> Int\nf t u = if t is T.B a b and (u, a) is (T.A c, 1) then b + c else 0\n\ntest f (T.B 1 2) (T.A 3) == 5 and f (T.B 2 2) (T.A 3) == 0 and f (T.A 1) (T.A 3) == 0\n", ""),
		one("alternatives that bind one name", "f : T -> Int\nf t = if t is T.A n | T.B n 4 and n > 0 then n else 0\n\ntest f (T.A 2) == 2 and f (T.B 3 4) == 3 and f (T.A -1) == 0\n", ""),
		one("as", "f : [Int] -> [Int]\nf xs = if xs is (x :: _) as whole and x > 0 then whole else []\n\ntest f [1] == [1] and f [0] == []\n", ""),
		one("a Str", "f : Str -> Str\nf s = if s is \"-\" .. rest then rest else s\n\ntest f \"-a\" == \"a\" and f \"a\" == \"a\"\n", ""),
		one("? in the condition of an if with a binding", "f : Int -> Result Int Str\nf n =\n\tlet m =\n\t\tif half (check n ?) is Some h then h else 0\n\tOk (m + 1)\n\ng : Int -> Result Int Str\ng n = if half n is Some h and check h ? > 0 then Ok h else Ok 0\n\ntest f 8 == Ok 5 and f 7 == Ok 1 and f 0 == Err \"none\" and g 8 == Ok 4 and g 7 == Ok 0 and g 0 == Err \"none\"\n", ""),
		one("? in a branch of an if that binds", "f : Int -> Result Int Str\nf n =\n\tlet m =\n\t\tif half n is Some h then\n\t\t\tcheck h ?\n\t\telse\n\t\t\tcheck n ?\n\tOk (m + 1)\n\ntest f 8 == Ok 5 and f 7 == Ok 8 and f 0 == Err \"none\" and f -7 == Err \"none\"\n", ""),
		one("a binding guard among constructors", "f : T -> Int\nf match\n\tT.A n if half n is Some h => h\n\tT.B n _ if half n is Some h => h + 10\n\tT.A _ => -1\n\tT.B _ m\n\t\tif half m is Some h and h > 0 => h + 20\n\t\telse => -2\n\ntest f (T.A 4) == 2 and f (T.A 3) == -1 and f (T.B 4 0) == 12 and f (T.B 3 4) == 22 and f (T.B 3 3) == -2\n", ""),
		one("a binding guard in a match with ? that more follows", "f : Int -> Result Int Str\nf n =\n\tlet a =\n\t\tmatch (n, 0)\n\t\t\t(m, _) if half m is Some h => check h ?\n\t\t\t_ => n\n\tOk (a + 1)\n\ntest f 8 == Ok 5 and f 7 == Ok 8 and f 0 == Err \"none\"\n", ""),
		one("the same name in arms beside one another", "f : Int -> Int -> Int\nf n m =\n\tif half n is Some h then\n\t\th\n\telse if half m is Some h then\n\t\th\n\telse\n\t\t0\n\ntest f 2 4 == 1 and f 1 4 == 2\n", ""),
		one("is not still binds nothing", "f : Int -> Int\nf n = if half n is not Some _ and n > 0 then 1 else 0\n\ntest f 3 == 1 and f 4 == 0\n", ""),
		one("is under or", "f : Int -> Int\nf n = if half n is Some h or n > 0 then 1 else 0\n", binds),
		one("is under not", "f : Int -> Int\nf n = if not (half n is Some h) then 1 else 0\n", binds),
		one("is not", "f : Int -> Int\nf n = if half n is not Some h then 1 else 0\n", binds),
		one("is outside a condition", "f : Int -> Bool\nf n =\n\tlet b = half n is Some h\n\tb\n", binds),
		one("is in an and outside a condition", "f : Int -> Bool\nf n = half n is Some h and h > 0\n", binds),
		one("is compared", "f : Int -> Int\nf n = if (half n is Some h) == True then 1 else 0\n", binds),
		one("a name not read", "f : Int -> Int\nf n = if half n is Some h then 1 else 0\n\ntest f 1 == 0\n", "h is never used"),
		one("a name read only in else", "f : Int -> Int\nf n = if half n is Some h then 1 else h\n", "h is not defined"),
		one("a name before its is", "f : Int -> Int\nf n = if h > 0 and half n is Some h then 1 else 0\n", "h is not defined"),
		one("a name shadowing a local", "f : Int -> Int\nf n = if half n is Some n then n else 0\n", "n is already a local"),
		one("a name bound twice in one condition", "f : Int -> Int\nf n = if half n is Some h and half n is Some h then h else 0\n", "h is already a local"),
		one("a name of the pattern again", "f : [Int] -> Int\nf match\n\t[] => 0\n\tx :: _\n\t\tif half x is Some x => x\n\t\telse => 0\n", "x is already a local"),
		one("an alternative never reached", "f : Int -> Int\nf n = if half n is Some h | Some h then h else 0\n", "never reached"),
		one("the range rule", "f : Int -> Int\nf n = if n > 0 and n < 9 and half n is Some h then h else 0\n", "two comparisons bound n from below and from above"),
		one("the wrong type", "f : Int -> Int\nf n = if half n is Some h and h is \"\" then 1 else h\n", "expected"),
		one("? in a guard", "f : Int -> Result Int Str\nf match\n\tn if half (check n ?) is Some m => Ok m\n\tn => Ok n\n", inGuard),
		one("? in a line under a pattern", "f : Int -> Result Int Str\nf match\n\tn\n\t\tif check n ? > 0 => Ok 1\n\t\telse => Ok 0\n", inGroup),
		one("? in a binding line under a pattern", "f : Int -> Result Int Str\nf match\n\tn\n\t\tif half (check n ?) is Some m => Ok m\n\t\telse => Ok 0\n", inGroup),
		one("a mark in a condition under a pattern", "g : Int -> (Bool, Int)\ng n = (True, n)\n\nf : Int -> Int -> Int\nf k n =\n\tmatch k\n\t\t_\n\t\t\tif g @n => n\n\t\t\telse => n\n", "@n cannot be here"),
		one("a condition that is no Bool", "f : Int -> Int\nf match\n\tn\n\t\tif n => 1\n\t\telse => 0\n", "expected Bool"),
		one("one condition without else", "f : Int -> Int\nf match\n\tn\n\t\tif n > 0 => 1\n\t_ => 2\n", "line 12, column 3: one condition without else is a guard: write it on the line of the pattern, as pattern if condition => body"),
		one("only else", "f : Int -> Int\nf match\n\tn\n\t\telse => n\n", "a pattern has an if below it before else"),
		one("a line after else", "f : Int -> Int\nf match\n\tn\n\t\tif n > 0 => 1\n\t\telse => 2\n\t\tif n > 0 => 3\n", "else is the last of the lines under a pattern"),
		one("another line", "f : Int -> Int\nf match\n\tn\n\t\tif n > 0 => 1\n\t\tn => 2\n", "expected if or else"),
		one("two tabs more", "f : Int -> Int\nf match\n\tn\n\t\t\tif n > 0 => 1\n\t\t\telse => 2\n", indent),
		one("a guard and lines below", "f : Int -> Int\nf match\n\tn if n > 0\n\t\tif n > 1 => 1\n\t\telse => 2\n\t_ => 0\n", "a pattern with a guard has no conditions below it"),
		one("a group that does not cover", "f : [Int] -> Int\nf match\n\tx :: _\n\t\tif x > 0 => 1\n\t\telse => 2\n", "match does not cover []"),
		one("a group never reached", "f : Int -> Int\nf match\n\t_ => 0\n\tn\n\t\tif n > 0 => 1\n\t\telse => 2\n", "this arm is never reached"),
	})
}

// Conditions with no else leave a value that meets none of them to the arms that follow.
func TestL3ConditionsWithoutElse(t *testing.T) {
	const (
		// types is lines 1 to 9.
		types string = `pub check : Int -> Result Int Str
check n = if n > 0 then Ok n else Err "none"

pub half : Int -> Option Int
half n = if n % 2 == 0 then Some (n / 2) else None

pub(all) type T = | A Int | B Int | C

`
		asElse string = "this arm has the pattern of the group above, which has no else: it belongs in that group, as else => body, or, if it has conditions, as more if lines"
		twoLines string = "\tn\n\t\tif n > 0 => 1\n\t\tif n < 0 => 2\n"
	)

	t.Parallel()

	one := func(name, body, want string) l3Source {
		return {
			name: name,
			source: types + body,
			want: want,
		}
	}

	runSources(t, {
		one("on to the next arm", "f : [Int] -> Int\nf match\n\tx :: _\n\t\tif x < 0 => -1\n\t\tif x == 0 => 0\n\t_ :: _ :: _ => 2\n\t_ => 3\n\ntest f [-5] == -1 and f [0, 1] == 0 and f [1, 1] == 2 and f [1] == 3 and f [] == 3\n", ""),
		one("on to another group", "f : Int -> Int -> Int\nf n m =\n\tmatch n\n\t\t0\n\t\t\tif m > 0 => 1\n\t\t\tif m < 0 => 2\n\t\t_\n\t\t\tif m > 5 => 3\n\t\t\tif m < -5 => 4\n\t\t0 => 5\n\t\t_ => 6\n\ntest f 0 1 == 1 and f 0 -9 == 2 and f 0 0 == 5 and f 1 9 == 3 and f 1 -9 == 4 and f 1 0 == 6\n", ""),
		one("among constructors", "f : T -> Int -> Int\nf t m =\n\tmatch t\n\t\tT.A n\n\t\t\tif n > 0 => 1\n\t\t\tif m > 0 => 2\n\t\tT.B n\n\t\t\tif n > 0 => 3\n\t\t\tif m > 0 => 4\n\t\tT.C => 5\n\t\t_ => 6\n\ntest f (T.A 1) 0 == 1 and f (T.A 0) 1 == 2 and f (T.A 0) 0 == 6 and f (T.B 1) 0 == 3 and f (T.B 0) 1 == 4 and f (T.B 0) 0 == 6 and f T.C 0 == 5\n", ""),
		one("a group between two constructors of one tag run", "f : T -> Int\nf match\n\tT.A n\n\t\tif n > 0 => 1\n\t\tif n < 0 => 2\n\tT.B n => n\n\tT.A _ => 3\n\tT.C => 4\n\ntest f (T.A 1) == 1 and f (T.A -1) == 2 and f (T.A 0) == 3 and f (T.B 7) == 7 and f T.C == 4\n", ""),
		one("is in the conditions", "f : Int -> Int\nf n =\n\tmatch (n, 0)\n\t\t(m, _)\n\t\t\tif half m is Some h and h > 1 => h\n\t\t\tif check m is Ok y => y * 100\n\t\t_ => -1\n\ntest f 8 == 4 and f 2 == 200 and f 3 == 300 and f -3 == -1\n", ""),
		one("? in bodies, in a match that more follows", "f : Int -> Result Int Str\nf n =\n\tlet a =\n\t\tmatch (n, 0)\n\t\t\t(m, _)\n\t\t\t\tif m > 5 => check (m + 100) ?\n\t\t\t\tif half m is Some h => check h ?\n\t\t\t_ => n + 1000\n\tOk (a + 1)\n\ntest f 6 == Ok 107 and f 4 == Ok 3 and f 3 == Ok 1004 and f 0 == Err \"none\"\n", ""),
		one("? in what follows", "f : Int -> Result Int Str\nf n =\n\tlet a =\n\t\tmatch (n, 0)\n\t\t\t(m, _)\n\t\t\t\tif m > 5 => 1\n\t\t\t\tif half m is Some h => h\n\t\t\t_ => check n ?\n\tOk (a + 1)\n\ntest f 6 == Ok 2 and f 4 == Ok 3 and f 3 == Ok 4 and f -3 == Err \"none\"\n", ""),
		one("marks in the bodies of arms that end the function", "inc : Int -> Int\ninc n = n + 1\n\nf : Int -> Int -> Int\nf k n =\n\tmatch (k, 0)\n\t\t(m, _)\n\t\t\tif m > 0 =>\n\t\t\t\tinc @n\n\t\t\t\tn\n\t\t\tif m < 0 => n - 1\n\t\t_ => n\n\ntest f 1 0 == 1 and f -1 0 == -1 and f 0 0 == 0\n", ""),
		one("a name of the pattern in one line", "f : [Int] -> Int\nf match\n\tx :: rest\n\t\tif x > 0 => 1\n\t\tif rest == [] => 2\n\t_ => 3\n\ntest f [1] == 1 and f [0] == 2 and f [0, 0] == 3\n", ""),
		one("not covering", "f : Int -> Int\nf match\n"+twoLines, "match does not cover"),
		one("not covering, with constructors", "f : T -> Int\nf match\n\tT.A n\n\t\tif n > 0 => 1\n\t\tif n < 0 => 2\n\tT.B n => n\n\tT.C => 0\n", "match does not cover (T.A _)"),
		one("never reached", "f : Int -> Int\nf match\n\t_ => 0\n"+twoLines, "this arm is never reached"),
		one("the same pattern after", "f : Int -> Int\nf match\n"+twoLines+"\tn => n\n", "line 14, column 2: "+asElse),
		one("the same pattern after, guarded", "f : Int -> Int\nf match\n"+twoLines+"\tn if n == 0 => n\n\t_ => 0\n", asElse),
		one("the same pattern after, grouped", "f : Int -> Int\nf match\n"+twoLines+twoLines+"\t_ => 0\n", asElse),
		one("only else after ifs is still the last", "f : Int -> Int\nf match\n\tn\n\t\tif n > 0 => 1\n\t\telse => 2\n\t\tif n < 0 => 3\n", "else is the last of the lines under a pattern"),
		one("a name not read", "f : [Int] -> Int\nf match\n\tx :: rest\n\t\tif x > 0 => 1\n\t\tif x < 0 => 2\n\t_ => 3\n\ntest f [] == 3\n", "rest is never used"),
		one("? in a line", "f : Int -> Result Int Str\nf n =\n\tmatch (n, 0)\n\t\t(m, _)\n\t\t\tif m > 0 => Ok 1\n\t\t\tif check m ? > 0 => Ok 2\n\t\t_ => Ok 3\n", "? cannot be used in a condition under a pattern"),
	})
}

// A pattern may have as many conditions below it as are written.
func TestL3LongGroup(t *testing.T) {
	t.Parallel()

	var b strings.Builder

	b.WriteString("f : Int -> Int\nf match\n\tn\n")

	for i := range 1_000 {
		fmt.Fprintf(&b, "\t\tif n == %d => %d\n", i, i*2)
	}

	b.WriteString("\t\telse => -1\n\ntest f 0 == 0 and f 999 == 1998 and f 1000 == -1\n")
	runSources(t, {
		{
			name: "a thousand",
			source: b.String(),
		},
	})
}

// Two neighbouring arms with patterns of one shape, the first with a guard, are to be a group.
func TestL3SamePatternGrouped(t *testing.T) {
	const same string = "write the pattern once, with its conditions below it"

	t.Parallel()
	runSources(t, {
		{
			name: "a guard and no guard",
			source: "f : [Int] -> Int\nf match\n\t[] => 0\n\tx :: _ if x > 0 => 1\n\tx :: _ => x\n",
			want: "line 5, column 2: this arm has the pattern of the one above",
		},
		{
			name: "two guards",
			source: "f : Int -> Int\nf match\n\tn if n > 0 => 1\n\tn if n < 0 => 2\n\t_ => 0\n",
			want: same,
		},
		{
			name: "a guard and a group",
			source: "f : Int -> Int\nf match\n\tn if n > 0 => 1\n\tn\n\t\tif n < 0 => 2\n\t\telse => 0\n",
			want: same,
		},
		{
			name: "a wildcard",
			source: "f : Bool -> Int\nf match\n\t_ if True => 1\n\t_ => 2\n",
			want: same,
		},
		{
			name: "alternatives",
			source: "f : Int -> Int -> Int\nf m match\n\t1 | 2 if m > 0 => 1\n\t1 | 2 => 2\n\t_ => 3\n",
			want: same,
		},
		{
			name: "a field left out is _",
			source: "type R = {\n\ta : Int,\n\tb : Int,\n}\n\nf : R -> Int\nf match\n\tR { a } if a > 0 => 1\n\tR { a, b = _ } => a\n",
			want: same,
		},
		{
			name: "names that differ",
			source: "f : [Int] -> Int\nf match\n\t[] => 0\n\tx :: _ if x > 0 => 1\n\ty :: _ => y\n",
			want: same,
		},
		{
			name: "names that differ, one of them _",
			source: "f : [Int] -> Int\nf match\n\t[] => 0\n\tx :: rest if x > 0 => 1\n\t_ :: rest => 2\n",
			want: same,
		},
		{
			name: "a name and _ in a guarded arm",
			source: "f : Int -> Int\nf match\n\tn if n > 0 => 1\n\t_ => 0\n",
			want: "line 4, column 2: this arm has the pattern of the one above",
		},
		{
			name: "as",
			source: "f : [Int] -> [Int]\nf match\n\t(x :: _) as whole if x > 0 => whole\n\t_ :: rest => rest\n\t[] => []\n",
			want: same,
		},
		{
			name: "a field with a name",
			source: "type R = {\n\ta : Int,\n\tb : Int,\n}\n\nf : R -> Int\nf match\n\tR { a } if a > 0 => 1\n\tR { b } => b\n",
			want: same,
		},
		{
			name: "a name and _ in a constructor",
			source: "f : Option Int -> Int\nf match\n\tSome n if n > 0 => 1\n\tSome _ => 2\n\tNone => 3\n",
			want: same,
		},
		{
			name: "alternatives with other names",
			source: "f : Option Int -> Option Int -> Int\nf a match\n\tSome n | Ok n if n > 0 => 1\n\tSome m | Ok m => m\n",
			want: "expected",
		},
		{
			name: "another shape",
			source: "f : [Int] -> Int\nf match\n\tx :: _ if x > 0 => 1\n\t_ :: [] => 2\n\t_ => 3\n\ntest f [1] == 1 and f [0] == 2 and f [] == 3\n",
		},
		{
			name: "not neighbours",
			source: "f : Int -> Int -> Int\nf m match\n\t1 if m > 0 => 1\n\t2 => 2\n\t1 => 3\n\t_ => 4\n\ntest f 1 1 == 1 and f 0 1 == 3\n",
		},
		{
			name: "one guard",
			source: "f : [Int] -> Int\nf match\n\tx :: _ if x > 0 => 1\n\t_ => 0\n\ntest f [1] == 1 and f [] == 0\n",
		},
		{
			name: "no guard first",
			source: "f : Int -> Int\nf match\n\tn => n\n\tn if n > 0 => 1\n",
			want: "this arm is never reached",
		},
	})
}
