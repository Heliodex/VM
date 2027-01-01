package fast

import (
	"strings"
	"testing"
	"time"
)

const otherFile = "pub(all) type Color = Red | Green | Blue\npub type Box = Box Int\npub box : Int -> Box\nbox n = Box.Box n\n"

// A property gives the same result compiled afresh, kept and read back.
func TestPropertyCached(t *testing.T) {
	t.Parallel()

	load := files({
		"a.l3": "type Tree = Leaf | Node Tree Int Tree\ntest for t : (Tree), m : Map Int Str\n\tt == Tree.Leaf and m == m\ntest for n : Int\n\tn == n\n",
	})
	cache := &Cache{
		Dir: t.TempDir(),
	}

	var first []string

	for i, kept := range []*Cache{nil, cache, cache} {
		c, err := CompileCached(kept, []byte("test"), load, "a.l3")
		if err != nil {
			t.Fatal(err)
		}

		if c.Cached != (i == 2) {
			t.Errorf("run %d: cached is %v", i, c.Cached)
		}

		for j := range c.Tests {
			o, values, _ := c.RunTest(j)

			if got := o.Status + " " + values; i == 0 {
				first = append(first, got)
			} else if got != first[j] {
				t.Errorf("run %d: %q, not %q", i, got, first[j])
			}
		}
	}

	if first[0] != "value t = Tree.Node Tree.Leaf 0 Tree.Leaf, m = {}" {
		t.Error(first[0])
	}
}

func TestPropertyErrors(t *testing.T) {
	const header = "use other\npub(all) type W = W W\npub(all) type E = L E E | M E\npub(all) type G a = G a (G (a, a))\n"

	t.Parallel()

	cases := []struct {
		test, want string
	}{
		{
			test: "test for x : a\n\tTrue",
			want: "type variable",
		},
		{
			test: "test for x : [Int -> Int]\n\tTrue",
			want: "function",
		},
		{
			test: "type F = F (Int -> Int)\ntest for x : (F)\n\tTrue",
			want: "function",
		},
		{
			test: "test for x : Map (Map Int Int) Int\n\tTrue",
			want: "map key",
		},
		{
			test: "test for x : (other.Box)\n\tTrue",
			want: "not pub(all)",
		},
		{
			test: "test for x : [(other.Box)]\n\tTrue",
			want: "not pub(all)",
		},
		{
			test: "test for x : (W)\n\tx == x",
			want: "no value of the type of x",
		},
		{
			test: "test for n : Int, x : (E)\n\tn == n and x == x",
			want: "no value of the type of x",
		},
		{
			test: "test for x : (G Int)\n\tx == x",
			want: "no value of the type of x",
		},
		{
			test: "test for x : Int, x : Int\n\tTrue",
			want: "declared twice",
		},
		{
			test: "test for True",
			want: "expected a name",
		},
		{
			test: "test for x : Int\n\tx",
			want: "expected Bool",
		},
		{
			test: "test for x : Int x > 0",
			want: "line 5, column 18: the body of a property goes on the line below",
		},
		{
			test: "test for x : Int (x > 0)",
			want: "line 5, column 18: the body of a property goes on the line below",
		},
		{
			test: "test for x : [Int] x == []",
			want: "line 5, column 20: the body of a property goes on the line below",
		},
		{
			test: "test for x : (other.Color) x == x",
			want: "line 5, column 28: the body of a property goes on the line below",
		},
		{
			test: "test for c : other.Color c != other.Color.Red",
			want: "line 5, column 26: a property's types cannot hold a type variable; if the body starts here",
		},
		{
			test: "test for x : Int",
			want: "the body of a property goes on the line below",
		},
	}

	for _, c := range cases {
		// The use is there when the case names the file, and else a blank line keeps the lines.
		header := header

		if !strings.Contains(c.test, "other.") {
			header = strings.Replace(header, "use other", "", 1)
		}

		if _, err := compileL3(t, files({
			"a.l3": header + c.test + "\n",
			"other.l3": otherFile,
		}), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.test, err, c.want)
		}
	}
}

// A property whose run does not end is stopped by its limit, and says the values it was trying: there is no time left to shrink them.
func TestPropertyTimeout(t *testing.T) {
	const source = "down : Int -> Bool\ndown n = if n == 0 then True else down (n - 1)\n\ntest for n : Int\n\tdown n\n"

	t.Parallel()

	c, err := compileL3(t, files({
		"a.l3": source,
	}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	c.Limit = 200 * time.Millisecond

	if o, values, machine := c.RunTest(0); o.Status != "timeout" || !strings.HasPrefix(values, "n = -") || !machine {
		t.Errorf("%s %q %v", o.Status, values, machine)
	}
}

// failures compiles a.l3 with the text, runs its tests, and gives for each the values it failed for and the status, or "pass".
func failures(t *testing.T, text string) (out []string) {
	t.Helper()

	c, err := compileL3(t, files({
		"a.l3": text,
		"other.l3": otherFile,
	}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	for i := range c.Tests {
		switch o, values, _ := c.RunTest(i); {
		case Passed(o):
			out = append(out, "pass")
		case o.Status == "value":
			out = append(out, values)
		default:
			out = append(out, values+": "+o.Status)
		}
	}

	return
}

func TestProperties(t *testing.T) {
	const header = `use list
use str
use other
type Tree = Leaf | Node Tree Int Tree
pub(all) type P = {
	name : Str,
	n : Int,
}
alias Pair a = (a, a)
type Nest a = Stop a | Deeper (Nest [a])
type Rose = Rose [Rose]

size : Tree -> Int
size match
	Tree.Leaf => 0
	Tree.Node l _ r => size l + 1 + size r

`

	t.Parallel()

	cases := []struct {
		test, want string
	}{
		{
			test: "test for xs : [Int]\n\tlist.reverse (list.reverse xs) == xs",
			want: "pass",
		},
		{
			test: "test for xs : [Int], n : Int\n\tlist.take n xs ++ list.drop n xs == xs",
			want: "pass",
		},
		{
			test: "test for xs : [Int], n : Int\n\tlist.length (list.drop n xs) < list.length xs",
			want: "xs = [], n = 0",
		},
		{
			test: "test for n : Int\n\tn < 1000000000000000000000000",
			want: "n = 1000000000000000000000000",
		},
		{
			test: "test for n : Int\n\tn > -40",
			want: "n = -40",
		},
		{
			test: "test for n : Int, m : Int\n\tn != m",
			want: "n = 0, m = 0",
		},
		{
			test: "test for b : Bool\n\tb",
			want: "b = False",
		},
		{
			test: "test for s : Str\n\tstr.length s < 3",
			want: `s = "aaa"`,
		},
		{
			test: "test for p : (Pair Int)\n\tp == (0, 0)",
			want: "p = (1, 0)",
		},
		{
			test: "test for t : (Tree)\n\tsize t < 2",
			want: "t = Tree.Node (Tree.Node Tree.Leaf 0 Tree.Leaf) 0 Tree.Leaf",
		},
		{
			test: "test for p : (P)\n\tp.n < 5",
			want: `p = P { name = "", n = 5 }`,
		},
		{
			test: "test for m : Map Int Str\n\tm == m and False",
			want: "m = {}",
		},
		{
			test: "test for o : Option Int\n\to == None",
			want: "o = Some 0",
		},
		{
			test: "test for r : Result Int Str\n\tr == Ok 0",
			want: "r = Ok 1",
		},
		{
			test: "test for n : (Nest Int)\n\tn == n",
			want: "pass",
		},
		{
			test: "test for r : (Rose)\n\tr == r",
			want: "pass",
		},
		{
			test: "test for c : (other.Color)\n\tc == other.Color.Red",
			want: "c = other.Color.Green",
		},
		{
			test: "test for n : Int\n\tother.box n == other.box n",
			want: "pass",
		},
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
