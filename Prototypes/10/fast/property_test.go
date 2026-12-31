package fast

import (
	"strings"
	"testing"
)

const otherFile = "pub(all) type Color = Red | Green | Blue\npub type Box = Box Int\npub box : Int -> Box\nbox n = Box n\n"

// failures compiles a.l3 with the text, runs its tests, and gives for each the values it failed for and the status, or "pass".
func failures(t *testing.T, text string) []string {
	t.Helper()

	c, err := compileL3(t, files({
		"a.l3": text,
		"other.l3": otherFile,
	}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	var out []string

	for i := range c.Tests {
		o, values := c.RunTest(i)

		switch {
		case Passed(o):
			out = append(out, "pass")
		case o.Status == "value":
			out = append(out, values)
		default:
			out = append(out, values+": "+o.Status)
		}
	}

	return out
}

func TestProperties(t *testing.T) {
	t.Parallel()

	const header = `use list
use str
use other
type Tree = Leaf | Node Tree Int Tree
pub(all) type P = { name : Str, n : Int }
alias Pair a = (a, a)
type Nest a = Stop a | Deeper (Nest [a])
type Rose = Rose [Rose]

size : Tree -> Int
size t =
	match t
		Leaf => 0
		Node l _ r => size l + 1 + size r

down : Int -> Bool
down n = if n == 0 then True else down (n - 1)

loop : Int
loop = loop + 1

`
	cases := []struct{ test, want string }{
		{"test for xs : [Int]\n\tlist.reverse (list.reverse xs) == xs", "pass"},
		{"test for xs : [Int], n : Int\n\tlist.take n xs ++ list.drop n xs == xs", "pass"},
		{"test for xs : [Int], n : Int\n\tlist.length (list.drop n xs) < list.length xs", "xs = [], n = 0"},
		{"test for n : Int\n\tn < 1000000000000000000000000", "n = 1000000000000000000000000"},
		{"test for n : Int\n\tn > -40", "n = -40"},
		{"test for n : Int, m : Int\n\tn != m", "n = 0, m = 0"},
		{"test for b : Bool\n\tb", "b = False"},
		{"test for s : Str\n\tstr.length s < 3", `s = "aaa"`},
		{"test for p : (Pair Int)\n\tp == (0, 0)", "p = (1, 0)"},
		{"test for t : (Tree)\n\tsize t < 2", "t = Node (Node Leaf 0 Leaf) 0 Leaf"},
		{"test for p : (P)\n\tp.n < 5", `p = P { name = "", n = 5 }`},
		{"test for m : Map Int Str\n\tm == m and False", "m = {}"},
		{"test for o : Option Int\n\to == None", "o = Some 0"},
		{"test for r : Result Int Str\n\tr == Ok 0", "r = Ok 1"},
		{"test for n : (Nest Int)\n\tn == n", "pass"},
		{"test for r : (Rose)\n\tr == r", "pass"},
		{"test for c : (other.Color)\n\tc == other.Red", "c = Green"},
		{"test for n : Int\n\tother.box n == other.box n", "pass"},
		{"test for n : Int\n\tn == 0 or loop == 1", "n = 1: error"},
		{"test fuel 1000: for n : Int\n\tdown n", "n = 100: out_of_fuel"},
		{"test fuel 50: for n : Int\n\tmatch n\n\t\t0 => True\n\t\t_ => down (0 - 1)", "n = 1: out_of_fuel"},
	}

	text := header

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

func TestPropertyErrors(t *testing.T) {
	t.Parallel()

	const header = "use other\npub(all) type W = W W\npub(all) type E = L E E | M E\npub(all) type G a = G a (G (a, a))\n"

	cases := []struct{ test, want string }{
		{"test for x : a\n\tTrue", "type variable"},
		{"test for x : [Int -> Int]\n\tTrue", "function"},
		{"type F = F (Int -> Int)\ntest for x : (F)\n\tTrue", "function"},
		{"test for x : Map (Map Int Int) Int\n\tTrue", "map key"},
		{"test for x : (other.Box)\n\tTrue", "not pub(all)"},
		{"test for x : [(other.Box)]\n\tTrue", "not pub(all)"},
		{"test for x : (W)\n\tx == x", "no value of the type of x"},
		{"test for n : Int, x : (E)\n\tn == n and x == x", "no value of the type of x"},
		{"test for x : (G Int)\n\tx == x", "no value of the type of x"},
		{"test for x : Int, x : Int\n\tTrue", "declared twice"},
		{"test for True", "expected a name"},
		{"test for x : Int\n\tx", "expected Bool"},
		{"test for x : Int x > 0", "line 5, column 18: the body of a property goes on the line below"},
		{"test for x : Int (x > 0)", "line 5, column 18: the body of a property goes on the line below"},
		{"test for x : [Int] x == []", "line 5, column 20: the body of a property goes on the line below"},
		{"test for x : (other.Color) x == x", "line 5, column 28: the body of a property goes on the line below"},
		{"test for c : other.Color c != other.Red", "line 5, column 26: a property's types cannot hold a type variable; if the body starts here"},
		{"test for x : Int", "the body of a property goes on the line below"},
	}

	for _, c := range cases {
		// The use is there when the case names the file, and else a blank line keeps the lines.
		header := header
		if !strings.Contains(c.test, "other.") {
			header = strings.Replace(header, "use other", "", 1)
		}

		_, err := compileL3(t, files({
			"a.l3": header + c.test + "\n",
			"other.l3": otherFile,
		}), "a.l3")

		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.test, err, c.want)
		}
	}
}

// A property gives the same result compiled afresh, kept and read back.
func TestPropertyCached(t *testing.T) {
	t.Parallel()

	load := files({
		"a.l3": "type Tree = Leaf | Node Tree Int Tree\ntest for t : (Tree), m : Map Int Str\n\tt == Leaf and m == m\ntest for n : Int\n\tn == n\n",
	})
	cache := &Cache{
		Dir: t.TempDir(),
	}

	var first []string

	for i, kept := range []*Cache{nil, cache, cache} {
		c, err := CompileL3Cached(kept, []byte("test"), load, "a.l3")
		if err != nil {
			t.Fatal(err)
		}

		if c.Cached != (i == 2) {
			t.Errorf("run %d: cached is %v", i, c.Cached)
		}

		for j := range c.Tests {
			o, values := c.RunTest(j)
			got := o.Status + " " + values

			if i == 0 {
				first = append(first, got)
			} else if got != first[j] {
				t.Errorf("run %d: %q, not %q", i, got, first[j])
			}
		}
	}

	if first[0] != "value t = Node Leaf 0 Leaf, m = {}" {
		t.Error(first[0])
	}
}
