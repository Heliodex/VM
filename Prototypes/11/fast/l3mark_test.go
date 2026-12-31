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
		want         string
	}{
		{
			name:   "space after @",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = f @ st\n\tv\n",
			line:   16,
			column: 12,
			want:   "@ is written against the name it marks",
		},
		{
			name:   "@ before a bracket",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = f @(st)\n\tv\n",
			line:   16,
			column: 12,
			want:   "@ is written against the name it marks",
		},
		{
			name:   "@ before a number",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = f @1\n\tv\n",
			line:   16,
			column: 12,
			want:   "only a local's name may be marked with @",
		},
		{
			name:   "@ twice",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = f @@st\n\tv\n",
			line:   16,
			column: 12,
			want:   "@ is written against the name it marks",
		},
		{
			name:   "@ after a name",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = f st@st\n\tv\n",
			line:   16,
			column: 14,
			want:   "put a space before @",
		},
		{
			name:   "@ and a capital",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = f @St\n\tv\n",
			line:   16,
			column: 12,
			want:   "only a local's name may be marked with @",
		},
		{
			name:   "@ in a pattern",
			source: "h : St -> Int -> Int\nh st k =\n\tlet @st = f st\n\t1\n",
			line:   16,
			column: 6,
			want:   "expected a pattern, but found @",
		},
		{
			name:   "a top-level name",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = f @f\n\tv\n",
			line:   16,
			column: 12,
			want:   "only a local's name may be marked with @, and f is not one",
		},
		{
			name:   "not",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = f @not\n\tv\n",
			line:   16,
			column: 12,
			want:   "only a local's name may be marked with @, and not is not one",
		},
		{
			name:   "an unknown name",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = f @zz\n\tv\n",
			line:   16,
			column: 12,
			want:   "only a local's name may be marked with @, and zz is not one",
		},
		{
			name:   "a field",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = f @st.n\n\tv\n",
			line:   16,
			column: 12,
			want:   "only a local's name may be marked with @: not a field",
		},
		{
			name:   "a name of a file",
			source: "use list\nh : St -> Int -> Int\nh st k =\n\tlet v = f @list.sum\n\tv\n",
			line:   17,
			column: 12,
			want:   "only a local's name may be marked with @: not a field",
		},
		{
			name:   "marked twice",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = two @k @k\n\tv\n",
			line:   16,
			column: 14,
			want:   "k is marked with @, so it may not be another argument of the same call",
		},
		{
			name:   "marked then plain",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = two @k k\n\tv\n",
			line:   16,
			column: 14,
			want:   "k is marked with @, so it may not be another argument of the same call",
		},
		{
			name:   "plain then marked",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = two k @k\n\tv\n",
			line:   16,
			column: 16,
			want:   "k is marked with @, so it may not be another argument of the same call",
		},
		{
			name:   "plain in brackets",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = two @k (k)\n\tv\n",
			line:   16,
			column: 14,
			want:   "k is marked with @, so it may not be another argument of the same call",
		},
		{
			name:   "into the pipeline that marks it",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = k |> pass @k\n\tv\n",
			line:   16,
			column: 20,
			want:   "k is marked with @, so it may not be another argument of the same call",
		},
		{
			name:   "bound on the left too",
			source: "h : St -> Int -> Int\nh st k =\n\tlet st = f @st\n\t1\n",
			line:   16,
			column: 6,
			want:   "st is marked with @, which binds it: the pattern on the left may not",
		},
		{
			name:   "bound in a tuple on the left",
			source: "h : St -> Int -> Int\nh st k =\n\tlet (v, k) = pass @k 1\n\tv\n",
			line:   16,
			column: 10,
			want:   "k is marked with @, which binds it",
		},
		{
			name:   "bound by as on the left",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v as k = pass @k 1\n\tv\n",
			line:   16,
			column: 11,
			want:   "k is marked with @, which binds it",
		},
		{
			name:   "another local on the left",
			source: "h : St -> Int -> Int\nh st k =\n\tlet k = f @st\n\t1\n",
			line:   16,
			column: 6,
			want:   "k is already a local: a name may not be shadowed",
		},
		{
			name:   "a refutable pattern",
			source: "h : St -> Int -> Int\nh st k =\n\tlet 1 = f @st\n\t1\n",
			line:   16,
			column: 6,
			want:   "a let takes a pattern that every value matches",
		},
		{
			name:   "shadowing by hand",
			source: "h : St -> Int -> Int\nh st k =\n\tlet (v, st) = f st\n\tv\n",
			line:   16,
			column: 10,
			want:   "st is already a local: a name may not be shadowed",
		},
		{
			name:   "in a nested call",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = g st (pass @k 1)\n\tv.n\n",
			line:   16,
			column: 21,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "in a list",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = [@k]\n\t1\n",
			line:   16,
			column: 11,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "in a tuple",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = (@k, 1)\n\t1\n",
			line:   16,
			column: 11,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "in a record",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = St { n = @k }\n\t1\n",
			line:   16,
			column: 19,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "in a constructor in a call",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = g st (Some @k)\n\t1\n",
			line:   16,
			column: 21,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "alone",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = @k\n\tv\n",
			line:   16,
			column: 10,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "in brackets alone",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = two (@k) 1\n\t1\n",
			line:   16,
			column: 15,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "call in brackets given more",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = (g @st) 1\n\t1\n",
			line:   16,
			column: 13,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "an operand",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = k + f @st\n\t1\n",
			line:   16,
			column: 16,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "an operand after",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = two @k 1 == two 1 1\n\t1\n",
			line:   16,
			column: 14,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "negated",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = -@k\n\tv\n",
			line:   16,
			column: 11,
			want:   "put a space before @",
		},
		{
			name:   "the function",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = @k 1\n\tv\n",
			line:   16,
			column: 10,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "an earlier step",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = st |> g @k |> f\n\t1\n",
			line:   16,
			column: 18,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "the last step's brackets",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = st |> (g @k)\n\t1\n",
			line:   16,
			column: 19,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "? on the last step only",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = k |> pass @k ?\n\t1\n",
			line:   16,
			column: 20,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "two ?",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = (r @st ?)?\n\t1\n",
			line:   16,
			column: 13,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "into a pipeline",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = @st |> f\n\t1\n",
			line:   16,
			column: 10,
			want:   "@ goes on an argument of the last step of a pipeline, not on what goes into it",
		},
		{
			name:   "a condition",
			source: "h : St -> Int -> Int\nh st k =\n\tif pass @k 1 == (1, 1) then 1 else 2\n",
			line:   16,
			column: 10,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "a matched value",
			source: "h : St -> Int -> Int\nh st k =\n\tmatch pass @k 1\n\t\t_ => 1\n",
			line:   16,
			column: 13,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "a guard",
			source: "h : St -> Int -> Int\nh st k =\n\tmatch k\n\t\t_ if pass @k 1 == (1, 1) => 1\n\t\t_ => 2\n",
			line:   17,
			column: 13,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "in a condition's brackets",
			source: "h : St -> Int -> Int\nh st k =\n\tif (pass @k 1) == (1, 1) then 1 else 2\n",
			line:   16,
			column: 11,
			want:   "cannot be here: @ goes on an argument",
		},
		{
			name:   "partial",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = two @k\n\t1\n",
			line:   16,
			column: 14,
			want:   "a call with @ must be complete",
		},
		{
			name:   "partial on a line",
			source: "h : St -> Int -> Int\nh st k =\n\ttwo @k\n\t1\n",
			line:   16,
			column: 6,
			want:   "a call with @ must be complete",
		},
		{
			name:   "Result without ?",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = r @st\n\t1\n",
			line:   16,
			column: 12,
			want:   "put ? after a call with @ that gives a Result or an Option",
		},
		{
			name:   "Result on a line without ?",
			source: "w : Result Int Str -> Result Int Str\nw x = x\nh : Result Int Str -> Int\nh x =\n\tw @x\n\t1\n",
			line:   18,
			column: 4,
			want:   "put ? after a call with @",
		},
		{
			name:   "Option without ?",
			source: "h : St -> Int -> Int\nh st k =\n\to @st\n\t1\n",
			line:   16,
			column: 4,
			want:   "put ? after a call with @ that gives a Result or an Option",
		},
		{
			name:   "a line that is no call",
			source: "h : St -> Int -> Int\nh st k =\n\tk + 1\n\t1\n",
			line:   17,
			column: 2,
			want:   "a block is any number of lets and then one expression",
		},
		{
			name:   "a line with a nested mark",
			source: "h : St -> Int -> Int\nh st k =\n\tg st (pass @k 1)\n\t1\n",
			line:   16,
			column: 2,
			want:   "a line without let is followed by others only when it is a call with @",
		},
		{
			name:   "a match before a line",
			source: "h : St -> Int -> Int\nh st k =\n\tmatch k\n\t\t_ => pass @k 1\n\t1\n",
			line:   18,
			column: 2,
			want:   "a block is any number of lets",
		},
		{
			name:   "another type",
			source: "s : Int -> Str\ns n = \"a\"\nh : St -> Int -> Int\nh st k =\n\ts @k\n\t1\n",
			line:   18,
			column: 4,
			want:   "@k gives back Str as the new k, which is Int",
		},
		{
			name:   "wrong order",
			source: "s : Str -> Int -> (Int, Int, Str)\ns a b = (1, b, a)\nh : Str -> Int -> Int\nh a b =\n\tlet v = s @a @b\n\tv\n",
			line:   18,
			column: 12,
			want:   "@a gives back Int as the new a, which is Str: the states come last, in the order of their marks",
		},
		{
			name:   "too few values",
			source: "h : St -> Int -> Int\nh st k =\n\tlet (v, w) = pass @k 1\n\tv\n",
			line:   16,
			column: 20,
			want:   "a call with @ gives its values and then the states, so (_, _, _) is expected, but this is (Int, Int)",
		},
		{
			name:   "no value",
			source: "h : St -> Int -> Int\nh st k =\n\tpass @k 1\n\t1\n",
			line:   16,
			column: 7,
			want:   "@k gives back (Int, Int) as the new k, which is Int",
		},
		{
			name:   "a body",
			source: "h : St -> St\nh st = g @st 1\n",
			line:   15,
			column: 10,
			want:   "may not be the last of its block",
		},
		{
			name:   "the last line",
			source: "h : St -> St\nh st =\n\tg @st 1\n",
			line:   16,
			column: 4,
			want:   "may not be the last of its block",
		},
		{
			name:   "the last line with ?",
			source: "h : St -> Result (Int, St) Str\nh st =\n\t(r @st)?\n",
			line:   16,
			column: 5,
			want:   "may not be the last of its block",
		},
		{
			name:   "the last line after a let",
			source: "h : St -> St\nh st =\n\tlet a = 1\n\tg @st a\n",
			line:   17,
			column: 4,
			want:   "may not be the last of its block",
		},
		{
			name:   "an arm's body",
			source: "h : St -> Int -> (Int, Int)\nh st k =\n\tmatch k\n\t\t_ => pass @k 1\n",
			line:   17,
			column: 13,
			want:   "may not be the last of its block",
		},
		{
			name:   "a branch",
			source: "h : St -> St\nh st = if True then g @st 1 else st\n",
			line:   15,
			column: 23,
			want:   "may not be the last of its block",
		},
		{
			name:   "a lambda's body",
			source: "h : St -> Int -> Int\nh st k =\n\tlet z = \\a -> pass @a 1\n\t1\n",
			line:   16,
			column: 21,
			want:   "may not be the last of its block",
		},
		{
			name:   "a let value's block",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v =\n\t\tf @st\n\tv\n",
			line:   17,
			column: 5,
			want:   "may not be the last of its block",
		},
		{
			name:   "a property",
			source: "test for k : Int\n\tpass @k 1\n",
			line:   15,
			column: 7,
			want:   "may not be the last of its block",
		},
		{
			name:   "a let value's block",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v =\n\t\tlet a = f @st\n\t\ta\n\tst.n\n",
			line:   17,
			column: 13,
			want:   "cannot be used here: what comes after could still see the old",
		},
		{
			name:   "a let value's branch",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v = if True then\n\t\tlet a = f @st\n\t\ta\n\telse\n\t\t0\n\tst.n\n",
			line:   17,
			column: 13,
			want:   "cannot be used here: what comes after could still see the old",
		},
		{
			name:   "a let value's arm",
			source: "h : St -> Int -> Int\nh st k =\n\tlet v =\n\t\tmatch k\n\t\t\t_ =>\n\t\t\t\tpass @k 1\n\t\t\t\t0\n\tv\n",
			line:   19,
			column: 10,
			want:   "cannot be used here: what comes after could still see the old",
		},
		{
			name:   "a matched block in a lambda's value",
			source: "h : St -> Int -> Int\nh st k =\n\tlet z = \\a ->\n\t\tlet v =\n\t\t\tpass @a 1\n\t\t\t1\n\t\tv\n\t1\n",
			line:   18,
			column: 9,
			want:   "cannot be used here: what comes after could still see the old",
		},
		{
			name:   "a lambda, of an outer name",
			source: "h : St -> Int -> Int\nh st k =\n\tlet z = \\a ->\n\t\tlet v = pass @k a\n\t\tv\n\tz 1\n",
			line:   17,
			column: 16,
			want:   "a lambda may mark only the names it binds itself: k is bound outside it",
		},
		{
			name:   "an inner lambda, of the outer's",
			source: "h : St -> Int -> Int\nh st k =\n\tlet z = \\a ->\n\t\tlet y = \\b ->\n\t\t\tpass @a b\n\t\t\tb\n\t\ty 1\n\tz 1\n",
			line:   18,
			column: 9,
			want:   "a lambda may mark only the names it binds itself: a is bound outside it",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			_, err := compileL3(t, files(map[string]string{"a.l3": l3MarkPreamble + c.source}), "a.l3")
			if want := fmt.Sprintf("a.l3: line %d, column %d: ", c.line, c.column); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %s%s", err, want, c.want)
			}
		})
	}
}
