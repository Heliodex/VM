package fast

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// A test that is False says what the sides of the comparison that failed were.
func TestL3Compared(t *testing.T) {
	const head = `pub(all) type P = {
	name : Str,
	at : (Int, Int),
}
pub f : Int -> Int
f n = n + 1
pub forever : Int -> Int
forever n = forever n
`

	t.Parallel()

	long := `"` + strings.Repeat("a", 500) + `"`
	// Each is a test, and what it says: how many lines below the test the comparison is, its sides, and where long ones differ.
	cases := []struct {
		test, want string
	}{
		{
			test: "test f 1 == 3",
			want: "0: left 2, right 3",
		},
		{
			test: "test f 1 != 2",
			want: "0: left 2, right 2",
		},
		{
			test: "test f 1 > 5",
			want: "0: left 2, right 5",
		},
		{
			test: "test f 1 >= 5",
			want: "0: left 2, right 5",
		},
		{
			test: "test f 1 <= -5",
			want: "0: left 2, right -5",
		},
		{
			test: `test P {
	name = "é\n",
	at = (-1, 2),
} == P {
	name = "",
	at = (0, 0),
}`,
			want: `3: left P { name = "é\n", at = (-1, 2) }, right P { name = "", at = (0, 0) }`,
		},
		{
			test: "test Some [f 2] == None",
			want: "0: left Some [3], right None",
		},
		{
			test: `test Ok 'a' == Err "no"`,
			want: `0: left Ok 97, right Err "no"`,
		},
		{
			test: "test inner.make 1 == inner.make 2",
			want: "0: left inner.T.Node 1, right inner.T.Node 2",
		},
		{
			test: "test [] == [f 1]",
			want: "0: left [], right [2]",
		},
		{
			test: "test 0 <= f 11 < 10",
			want: "0: middle 12, right 10",
		},
		{
			test: "test 5 < f 1 < forever 0",
			want: "0: left 5, middle 2",
		},
		{
			test: "test f 1 == 3 and forever 0 == 0",
			want: "0: left 2, right 3",
		},
		{
			test: "test f 1 == 2 and f 2 == 4 and forever 0 == 0",
			want: "0: left 3, right 4",
		},
		{
			test: "test f 1 == 2 and f 2 == 3 and f 3 == 5",
			want: "0: left 4, right 5",
		},
		{
			test: "test\n\tlet a = f 1\n\tlet b = f a\n\ta == 2\n\t\tand b == 4",
			want: "4: left 3, right 4",
		},
		{
			test: "test if f 1 == 2 then f 2 == 4 else True",
			want: "0: left 3, right 4",
		},
		{
			test: "test match f 1\n\t2 => f 2 == 4\n\t_ => True",
			want: "1: left 3, right 4",
		},
		{
			test: "test for n : Int\n\tif n < 0 then True else n < 3",
			want: "1: left 3, right 3",
		},
		{
			test: "test " + long + ` == "` + strings.Repeat("a", 400) + `b"`,
			want: fmt.Sprintf(`0: left …%s", right …%sb", differ 402`, strings.Repeat("a", 160), strings.Repeat("a", 60)),
		},
		// Nothing is said of what no comparison makes.
		{
			test: "test f 1 == 3 or f 1 == 4",
			want: "",
		},
		{
			test: "test not (f 1 == 2)",
			want: "",
		},
		{
			test: "test f 1 is 3",
			want: "",
		},
	}

	for _, c := range cases {
		var use string

		if strings.Contains(c.test, "inner.") {
			use = "use inner\n"
		}

		load := files({
			"a.l3": use + head + c.test + "\n",
			"inner.l3": "pub(all) type T = | Leaf | Node Int\npub make : Int -> T\nmake n = T.Node n\n",
		})

		compiled, err := compileL3(t, load, "a.l3")
		if err != nil {
			t.Errorf("%s: %v", c.test, err)
			continue
		}

		compiled.Limit = 5 * time.Second
		o, _, _ := compiled.RunTest(0)

		if o.Status != "value" || Passed(o) {
			t.Errorf("%s: %s %v, want False", c.test, o.Status, o.Value)
			continue
		}

		said, err := compiled.Compared(0, o)
		if err != nil {
			t.Errorf("%s: %v", c.test, err)
			continue
		}

		var got string

		if said != nil {
			got = fmt.Sprintf("%d: %s %s, %s %s", said.Line-compiled.Tests[0].Line, said.Names[0], said.Values[0], said.Names[1], said.Values[1])

			if said.Differ > 0 {
				got += fmt.Sprintf(", differ %d", said.Differ)
			}
		}

		if got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.test, got, c.want)
		}
	}
}
