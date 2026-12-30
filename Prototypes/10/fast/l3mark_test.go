package fast

import (
	"fmt"
	"strings"
	"testing"
)

// The state marks, @name (../l3/SPEC.md section 3). What they mean is in ../l3/programs/behaviour/states.l3; these are the programs they refuse.

const l3MarkPreamble = `type St = { n : Int }
f : St -> (Int, St)
f st = (st.n, st)
g : St -> Int -> St
g st k = St { n = k }
two : Int -> Int -> (Int, Int, Int)
two a b = (a, b, a)
pass : Int -> Int -> (Int, Int)
pass a b = (a, b)
r : St -> Result (Int, St) Str
r st = Ok (st.n, st)
o : St -> Option St
o st = Some st
`

// Each case is refused at this line and column.
func TestL3MarkErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, source string
		line, column int
		want string
	}{
		{"space after @", "h : St -> Int -> Int\nh st k =\n\tlet v = f @ st\n\tv\n", 16, 12, "@ is written against the name it marks"},
		{"@ before a bracket", "h : St -> Int -> Int\nh st k =\n\tlet v = f @(st)\n\tv\n", 16, 12, "@ is written against the name it marks"},
		{"@ before a number", "h : St -> Int -> Int\nh st k =\n\tlet v = f @1\n\tv\n", 16, 12, "only a local's name may be marked with @"},
		{"@ twice", "h : St -> Int -> Int\nh st k =\n\tlet v = f @@st\n\tv\n", 16, 12, "@ is written against the name it marks"},
		{"@ after a name", "h : St -> Int -> Int\nh st k =\n\tlet v = f st@st\n\tv\n", 16, 14, "put a space before @"},
		{"@ and a capital", "h : St -> Int -> Int\nh st k =\n\tlet v = f @St\n\tv\n", 16, 12, "only a local's name may be marked with @"},
		{"@ in a pattern", "h : St -> Int -> Int\nh st k =\n\tlet @st = f st\n\t1\n", 16, 6, "expected a pattern, but found @"},
		{"a top-level name", "h : St -> Int -> Int\nh st k =\n\tlet v = f @f\n\tv\n", 16, 12, "only a local's name may be marked with @, and f is not one"},
		{"not", "h : St -> Int -> Int\nh st k =\n\tlet v = f @not\n\tv\n", 16, 12, "only a local's name may be marked with @, and not is not one"},
		{"an unknown name", "h : St -> Int -> Int\nh st k =\n\tlet v = f @zz\n\tv\n", 16, 12, "only a local's name may be marked with @, and zz is not one"},
		{"a field", "h : St -> Int -> Int\nh st k =\n\tlet v = f @st.n\n\tv\n", 16, 12, "only a local's name may be marked with @: not a field"},
		{"a name of a file", "use list\nh : St -> Int -> Int\nh st k =\n\tlet v = f @list.sum\n\tv\n", 17, 12, "only a local's name may be marked with @: not a field"},
		{"marked twice", "h : St -> Int -> Int\nh st k =\n\tlet v = two @k @k\n\tv\n", 16, 14, "k is marked with @, so it may not be another argument of the same call"},
		{"marked then plain", "h : St -> Int -> Int\nh st k =\n\tlet v = two @k k\n\tv\n", 16, 14, "k is marked with @, so it may not be another argument of the same call"},
		{"plain then marked", "h : St -> Int -> Int\nh st k =\n\tlet v = two k @k\n\tv\n", 16, 16, "k is marked with @, so it may not be another argument of the same call"},
		{"plain in brackets", "h : St -> Int -> Int\nh st k =\n\tlet v = two @k (k)\n\tv\n", 16, 14, "k is marked with @, so it may not be another argument of the same call"},
		{"into the pipeline that marks it", "h : St -> Int -> Int\nh st k =\n\tlet v = k |> pass @k\n\tv\n", 16, 20, "k is marked with @, so it may not be another argument of the same call"},
		{"bound on the left too", "h : St -> Int -> Int\nh st k =\n\tlet st = f @st\n\t1\n", 16, 6, "st is marked with @, which binds it: the pattern on the left may not"},
		{"bound in a tuple on the left", "h : St -> Int -> Int\nh st k =\n\tlet (v, k) = pass @k 1\n\tv\n", 16, 10, "k is marked with @, which binds it"},
		{"bound by as on the left", "h : St -> Int -> Int\nh st k =\n\tlet v as k = pass @k 1\n\tv\n", 16, 11, "k is marked with @, which binds it"},
		{"another local on the left", "h : St -> Int -> Int\nh st k =\n\tlet k = f @st\n\t1\n", 16, 6, "k is already a local: a name may not be shadowed"},
		{"a refutable pattern", "h : St -> Int -> Int\nh st k =\n\tlet 1 = f @st\n\t1\n", 16, 6, "a let takes a pattern that every value matches"},
		{"shadowing by hand", "h : St -> Int -> Int\nh st k =\n\tlet (v, st) = f st\n\tv\n", 16, 10, "st is already a local: a name may not be shadowed"},
		{"in a nested call", "h : St -> Int -> Int\nh st k =\n\tlet v = g st (pass @k 1)\n\tv.n\n", 16, 21, "cannot be here: @ goes on an argument"},
		{"in a list", "h : St -> Int -> Int\nh st k =\n\tlet v = [@k]\n\t1\n", 16, 11, "cannot be here: @ goes on an argument"},
		{"in a tuple", "h : St -> Int -> Int\nh st k =\n\tlet v = (@k, 1)\n\t1\n", 16, 11, "cannot be here: @ goes on an argument"},
		{"in a record", "h : St -> Int -> Int\nh st k =\n\tlet v = St { n = @k }\n\t1\n", 16, 19, "cannot be here: @ goes on an argument"},
		{"in a constructor in a call", "h : St -> Int -> Int\nh st k =\n\tlet v = g st (Some @k)\n\t1\n", 16, 21, "cannot be here: @ goes on an argument"},
		{"alone", "h : St -> Int -> Int\nh st k =\n\tlet v = @k\n\tv\n", 16, 10, "cannot be here: @ goes on an argument"},
		{"in brackets alone", "h : St -> Int -> Int\nh st k =\n\tlet v = two (@k) 1\n\t1\n", 16, 15, "cannot be here: @ goes on an argument"},
		{"call in brackets given more", "h : St -> Int -> Int\nh st k =\n\tlet v = (g @st) 1\n\t1\n", 16, 13, "cannot be here: @ goes on an argument"},
		{"an operand", "h : St -> Int -> Int\nh st k =\n\tlet v = k + f @st\n\t1\n", 16, 16, "cannot be here: @ goes on an argument"},
		{"an operand after", "h : St -> Int -> Int\nh st k =\n\tlet v = two @k 1 == two 1 1\n\t1\n", 16, 14, "cannot be here: @ goes on an argument"},
		{"negated", "h : St -> Int -> Int\nh st k =\n\tlet v = -@k\n\tv\n", 16, 11, "put a space before @"},
		{"the function", "h : St -> Int -> Int\nh st k =\n\tlet v = @k 1\n\tv\n", 16, 10, "cannot be here: @ goes on an argument"},
		{"an earlier step", "h : St -> Int -> Int\nh st k =\n\tlet v = st |> g @k |> f\n\t1\n", 16, 18, "cannot be here: @ goes on an argument"},
		{"the last step's brackets", "h : St -> Int -> Int\nh st k =\n\tlet v = st |> (g @k)\n\t1\n", 16, 19, "cannot be here: @ goes on an argument"},
		{"? on the last step only", "h : St -> Int -> Int\nh st k =\n\tlet v = k |> pass @k ?\n\t1\n", 16, 20, "cannot be here: @ goes on an argument"},
		{"two ?", "h : St -> Int -> Int\nh st k =\n\tlet v = (r @st ?)?\n\t1\n", 16, 13, "cannot be here: @ goes on an argument"},
		{"into a pipeline", "h : St -> Int -> Int\nh st k =\n\tlet v = @st |> f\n\t1\n", 16, 10, "@ goes on an argument of the last step of a pipeline, not on what goes into it"},
		{"a condition", "h : St -> Int -> Int\nh st k =\n\tif pass @k 1 == (1, 1) then 1 else 2\n", 16, 10, "cannot be here: @ goes on an argument"},
		{"a matched value", "h : St -> Int -> Int\nh st k =\n\tmatch pass @k 1\n\t\t_ => 1\n", 16, 13, "cannot be here: @ goes on an argument"},
		{"a guard", "h : St -> Int -> Int\nh st k =\n\tmatch k\n\t\t_ if pass @k 1 == (1, 1) => 1\n\t\t_ => 2\n", 17, 13, "cannot be here: @ goes on an argument"},
		{"in a condition's brackets", "h : St -> Int -> Int\nh st k =\n\tif (pass @k 1) == (1, 1) then 1 else 2\n", 16, 11, "cannot be here: @ goes on an argument"},
		{"partial", "h : St -> Int -> Int\nh st k =\n\tlet v = two @k\n\t1\n", 16, 14, "a call with @ must be complete"},
		{"partial on a line", "h : St -> Int -> Int\nh st k =\n\ttwo @k\n\t1\n", 16, 6, "a call with @ must be complete"},
		{"Result without ?", "h : St -> Int -> Int\nh st k =\n\tlet v = r @st\n\t1\n", 16, 12, "put ? after a call with @ that gives a Result or an Option"},
		{"Result on a line without ?", "w : Result Int Str -> Result Int Str\nw x = x\nh : Result Int Str -> Int\nh x =\n\tw @x\n\t1\n", 18, 4, "put ? after a call with @"},
		{"Option without ?", "h : St -> Int -> Int\nh st k =\n\to @st\n\t1\n", 16, 4, "put ? after a call with @ that gives a Result or an Option"},
		{"a line that is no call", "h : St -> Int -> Int\nh st k =\n\tk + 1\n\t1\n", 17, 2, "a block is any number of lets and then one expression"},
		{"a line with a nested mark", "h : St -> Int -> Int\nh st k =\n\tg st (pass @k 1)\n\t1\n", 16, 2, "a line without let is followed by others only when it is a call with @"},
		{"a match before a line", "h : St -> Int -> Int\nh st k =\n\tmatch k\n\t\t_ => pass @k 1\n\t1\n", 18, 2, "a block is any number of lets"},
		{"another type", "s : Int -> Str\ns n = \"a\"\nh : St -> Int -> Int\nh st k =\n\ts @k\n\t1\n", 18, 4, "@k gives back Str as the new k, which is Int"},
		{"wrong order", "s : Str -> Int -> (Int, Int, Str)\ns a b = (1, b, a)\nh : Str -> Int -> Int\nh a b =\n\tlet v = s @a @b\n\tv\n", 18, 12, "@a gives back Int as the new a, which is Str: the states come last, in the order of their marks"},
		{"too few values", "h : St -> Int -> Int\nh st k =\n\tlet (v, w) = pass @k 1\n\tv\n", 16, 20, "a call with @ gives its values and then the states, so (_, _, _) is expected, but this is (Int, Int)"},
		{"no value", "h : St -> Int -> Int\nh st k =\n\tpass @k 1\n\t1\n", 16, 7, "@k gives back (Int, Int) as the new k, which is Int"},
		{"a body", "h : St -> St\nh st = g @st 1\n", 15, 10, "may not be the last of its block"},
		{"the last line", "h : St -> St\nh st =\n\tg @st 1\n", 16, 4, "may not be the last of its block"},
		{"the last line with ?", "h : St -> Result (Int, St) Str\nh st =\n\t(r @st)?\n", 16, 5, "may not be the last of its block"},
		{"the last line after a let", "h : St -> St\nh st =\n\tlet a = 1\n\tg @st a\n", 17, 4, "may not be the last of its block"},
		{"an arm's body", "h : St -> Int -> (Int, Int)\nh st k =\n\tmatch k\n\t\t_ => pass @k 1\n", 17, 13, "may not be the last of its block"},
		{"a branch", "h : St -> St\nh st = if True then g @st 1 else st\n", 15, 23, "may not be the last of its block"},
		{"a lambda's body", "h : St -> Int -> Int\nh st k =\n\tlet z = \\a -> pass @a 1\n\t1\n", 16, 21, "may not be the last of its block"},
		{"a let value's block", "h : St -> Int -> Int\nh st k =\n\tlet v =\n\t\tf @st\n\tv\n", 17, 5, "may not be the last of its block"},
		{"a property", "test for k : Int\n\tpass @k 1\n", 15, 7, "may not be the last of its block"},
		{"a let value's block", "h : St -> Int -> Int\nh st k =\n\tlet v =\n\t\tlet a = f @st\n\t\ta\n\tst.n\n", 17, 13, "cannot be used here: what comes after could still see the old"},
		{"a let value's branch", "h : St -> Int -> Int\nh st k =\n\tlet v = if True then\n\t\tlet a = f @st\n\t\ta\n\telse\n\t\t0\n\tst.n\n", 17, 13, "cannot be used here: what comes after could still see the old"},
		{"a let value's arm", "h : St -> Int -> Int\nh st k =\n\tlet v =\n\t\tmatch k\n\t\t\t_ =>\n\t\t\t\tpass @k 1\n\t\t\t\t0\n\tv\n", 19, 10, "cannot be used here: what comes after could still see the old"},
		{"a matched block in a lambda's value", "h : St -> Int -> Int\nh st k =\n\tlet z = \\a ->\n\t\tlet v =\n\t\t\tpass @a 1\n\t\t\t1\n\t\tv\n\t1\n", 18, 9, "cannot be used here: what comes after could still see the old"},
		{"a lambda, of an outer name", "h : St -> Int -> Int\nh st k =\n\tlet z = \\a ->\n\t\tlet v = pass @k a\n\t\tv\n\tz 1\n", 17, 16, "a lambda may mark only the names it binds itself: k is bound outside it"},
		{"an inner lambda, of the outer's", "h : St -> Int -> Int\nh st k =\n\tlet z = \\a ->\n\t\tlet y = \\b ->\n\t\t\tpass @a b\n\t\t\tb\n\t\ty 1\n\tz 1\n", 18, 9, "a lambda may mark only the names it binds itself: a is bound outside it"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			_, err := compileL3(t, files(map[string]string{"a.l3": l3MarkPreamble + c.source}), "a.l3")
			want := fmt.Sprintf("a.l3: line %d, column %d: ", c.line, c.column)
			if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %s%s", err, want, c.want)
			}
		})
	}
}
