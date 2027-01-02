package fast

import (
	"maps"
	"strings"
	"testing"
)

// l3Source is a program of one file, or of several, with what it is to be refused with, or "" for one whose tests all pass.
type l3Source struct {
	name, source, want string
	// more are the other files, by their path.
	more map[string]string
}

// runSources compiles each source as a.l3 and, where it is to be accepted, runs its tests.
func runSources(t *testing.T, sources []l3Source) {
	t.Helper()

	for _, c := range sources {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			texts := map[string]string{"a.l3": c.source}

			maps.Copy(texts, c.more)

			switch compiled, err := compileL3(t, files(texts), "a.l3"); {
			case c.want != "":
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("%v, not %q", err, c.want)
				}
			case err != nil:
				t.Error(err)
			default:
				for _, report := range compiled.RunTests() {
					for _, f := range report.Failures {
						t.Errorf("%s: test on line %d: %s %s %s", c.name, f.Line, f.Status, f.Message, f.Values)
					}
				}
			}
		})
	}
}

// A mark may name a field, or a field of a field, of a local record.
func TestL3FieldMarks(t *testing.T) {
	const (
		// types is lines 1 to 11.
		types string = `type In = {
	a : Int,
	b : Int,
}

type W = {
	n : Int,
	m : Int,
	in : In,
}

step : Int -> Int -> (Int, Int)
step by s = (s, s + by)

start : W
start = W {
	n = 1,
	m = 2,
	in = In {
		a = 3,
		b = 4,
	},
}

`
		// all reads every field, so that none is unused.
		all string = `
all : W -> [Int]
all w = [w.n, w.m, w.in.a, w.in.b]

test step 1 1 == (1, 2) and all start == [1, 2, 3, 4]
`
		lambda string = "a lambda may mark only the names it binds itself"
		beside string = "is marked with @, so no other argument of the same call may be it, hold it or be inside it"
	)

	t.Parallel()

	one := func(name, body, want string) l3Source {
		return {
			name: name,
			source: types + body + all,
			want: want,
		}
	}

	runSources(t, {
		one("a let and what it gives", "f : W -> [Int]\nf w =\n\tlet k = step 10 @w.n\n\tk :: all w\n\ntest f start == [1, 11, 2, 3, 4]\n", ""),
		one("the states in turn", "f : W -> [Int]\nf w =\n\tlet j = step 10 @w.n\n\tlet k = step 10 @w.n\n\tj :: k :: all w\n\ntest f start == [1, 11, 21, 2, 3, 4]\n", ""),
		one("a line without let", "bump : Int -> Int\nbump n = n + 1\n\nf : W -> [Int]\nf w =\n\tbump @w.n\n\tbump @w.in.a\n\tall w\n\ntest f start == [2, 2, 4, 4]\n", ""),
		one("two fields in one call", "swap : Int -> Int -> (Int, Int)\nswap x y = (y, x)\n\nf : W -> [Int]\nf w =\n\tswap @w.n @w.m\n\tall w\n\ntest f start == [2, 1, 3, 4]\n", ""),
		one("two fields of a field", "swap : Int -> Int -> (Int, Int)\nswap x y = (y, x)\n\nf : W -> [Int]\nf w =\n\tswap @w.in.a @w.in.b\n\tall w\n\ntest f start == [1, 2, 4, 3]\n", ""),
		one("fields at two depths", "turn : Int -> Int -> Int -> (Int, Int, Int)\nturn x y z = (y, z, x)\n\nf : W -> [Int]\nf w =\n\tturn @w.in.b @w.n @w.in.a\n\tall w\n\ntest f start == [3, 2, 4, 1]\n", ""),
		one("a whole local and a field of another", "swap : Int -> Int -> (Int, Int)\nswap x y = (y, x)\n\nf : W -> Int -> [Int]\nf w k =\n\tswap @k @w.n\n\tk :: all w\n\ntest f start 9 == [1, 9, 2, 3, 4]\n", ""),
		one("a whole field record", "turned : In -> In\nturned (In { a, b }) = In {\n\ta = b,\n\tb = a,\n}\n\nf : W -> [Int]\nf w =\n\tturned @w.in\n\tall w\n\ntest f start == [1, 2, 4, 3]\n", ""),
		one("a tuple on the left", "two : Int -> (Int, Int, Int)\ntwo s = (s, s * 2, s + 1)\n\nf : W -> [Int]\nf w =\n\tlet (x, y) = two @w.m\n\tx :: y :: all w\n\ntest f start == [2, 4, 1, 3, 3, 4]\n", ""),
		one("an unread value", "f : W -> [Int]\nf w =\n\tlet _ = step 1 @w.n\n\tall w\n\ntest f start == [2, 2, 3, 4]\n", ""),
		one("another field as an argument", "f : W -> [Int]\nf w =\n\tlet k = step w.m @w.n\n\tk :: all w\n\ntest f start == [1, 3, 2, 3, 4]\n", ""),
		one("another field of a field", "f : W -> [Int]\nf w =\n\tlet k = step w.in.b @w.in.a\n\tk :: all w\n\ntest f start == [3, 1, 2, 7, 4]\n", ""),
		one("the old value in a nested call", "idle : Int -> Int\nidle n = n\n\nf : W -> [Int]\nf w =\n\tlet k = step (idle w.n) @w.n\n\tk :: all w\n\ntest f start == [1, 2, 2, 3, 4]\n", ""),
		one("a lambda made before keeps the old", "f : W -> [Int]\nf w =\n\tlet read = \\x -> w.n + x\n\tlet _ = step 10 @w.n\n\t[read 0, w.n]\n\ntest f start == [1, 11]\n", ""),
		one("? on a Result", "take : Int -> Result (Int, Int) Str\ntake s = if s > 0 then Ok (s, s - 1) else Err \"empty\"\n\nf : W -> Result [Int] Str\nf w =\n\tlet a = take @w.n ?\n\tlet b = take @w.n ?\n\tOk (a :: b :: all w)\n\ng : W -> Result [Int] Str\ng w =\n\tlet a = take @w.m ?\n\tlet b = take @w.m ?\n\tOk (a :: b :: all w)\n\ntest f start == Err \"empty\"\ntest g start == Ok [2, 1, 1, 0, 3, 4]\n", ""),
		one("a check line", "need : Int -> Result Int Str\nneed s = if s > 0 then Ok (s + 1) else Err \"none\"\n\nf : W -> Result [Int] Str\nf w =\n\tneed @w.n ?\n\tOk (all w)\n\ntest f start == Ok [2, 2, 3, 4]\n", ""),
		one("a pipeline", "f : W -> [Int]\nf w =\n\tlet k = 10 |> step @w.n\n\tk :: all w\n\ng : W -> Result [Int] Str\ng w =\n\tlet k = (10 |> safe @w.n)?\n\tOk (k :: all w)\n\nsafe : Int -> Int -> Result (Int, Int) Str\nsafe by s = Ok (step by s)\n\ntest f start == [10, 11, 2, 3, 4] and g start == Ok [10, 11, 2, 3, 4]\n", ""),
		one("in branches that end the function", "f : Bool -> W -> [Int]\nf b w =\n\tif b then\n\t\tlet _ = step 1 @w.n\n\t\tall w\n\telse\n\t\tlet _ = step 1 @w.m\n\t\tall w\n\ntest f True start == [2, 2, 3, 4] and f False start == [1, 3, 3, 4]\n", ""),
		one("a lambda's own record", "over : (W -> [Int]) -> W -> [Int]\nover g w = g w\n\nf : W -> [Int]\nf v =\n\tover (\\w ->\n\t\tlet _ = step 1 @w.n\n\t\tall w\n\t) v\n\ntest f start == [2, 2, 3, 4]\n", ""),
		one("a test's own local", "test\n\tlet w = start\n\tlet k = step 5 @w.n\n\tk == 1 and all w == [6, 2, 3, 4]\n", ""),
		{
			name: "a generic record",
			source: "use str\n\ntype B x = {\n\titem : x,\n\tn : Int,\n}\n\nput : a -> a -> (Int, a)\nput x _ = (0, x)\n\nf : B Str -> Str\nf b =\n\tlet _ = put \"y\" @b.item\n\tb.item .. str.show_int b.n\n\ntest f (B {\n\titem = \"x\",\n\tn = 1,\n}) == \"y1\"\n",
		},
		{
			name: "a field that only a mark reads",
			source: "type R = {\n\tseen : Int,\n\tkept : Int,\n}\n\nnext : Int -> Int\nnext n = n + 1\n\nf : R -> Int\nf r =\n\tnext @r.seen\n\tg r\n\ng : R -> Int\ng (R { kept }) = kept\n\ntest f (R {\n\tseen = 1,\n\tkept = 2,\n}) == 2\n",
		},
		{
			name: "a record of another file",
			source: "use b\n\nnext : Int -> Int\nnext n = n + 1\n\nf : b.R -> Int\nf r =\n\tnext @r.n\n\tr.n\n\ntest f b.start == 2\n",
			more: {
				"b.l3": "pub(all) type R = {\n\tn : Int,\n}\n\npub start : R\nstart = R {\n\tn = 1,\n}\n",
			},
		},
		{
			name: "a closed record of another file",
			source: "use b\n\nnext : Int -> Int\nnext n = n + 1\n\nf : b.R -> b.R\nf r =\n\tnext @r.n\n\tr\n",
			more: map[string]string{"b.l3": "pub type R = {\n\tn : Int,\n}\n\ntest (R {\n\tn = 1,\n}).n == 1\n"},
			want: "R is not pub(all)",
		},
		one("the last line of a block", "bump : Int -> Int\nbump n = n + 1\n\nf : W -> Int\nf w =\n\tbump @w.n\n", "a line with @w.n may not be the last of its block: nothing would see the new w"),
		one("the last thing a function does", "f : W -> (Int, Int)\nf w = step 1 @w.n\n", "a line with @w.n may not be the last of its block"),
		one("a value nothing reads", "f : W -> Int\nf w =\n\tlet k = step 1 @w.n\n\tk\n\ntest f start == 1\n", "the new w that @w.n binds is never used: write the call without @, with _ for the new w.n"),
		one("a part of a top-level value", "f : Int -> Int\nf k =\n\tlet j = step k @start.n\n\tj\n", "only a local's name may be marked with @, and start is not one"),
		one("a file's prefix", "use str\n\nf : W -> Int\nf w =\n\tlet k = step 1 @str.length\n\tk + w.n\n", "only a local's name may be marked with @, and str is not one"),
		one("a lambda's outer local", "f : W -> Int -> Int\nf w =\n\t\\k ->\n\t\tlet j = step k @w.n\n\t\tj + w.n\n", lambda),
		one("not a record", "f : Int -> Int\nf n =\n\tlet k = step 1 @n.x\n\tk + n\n", "is not a record, and has no field x"),
		one("no such field", "f : W -> Int\nf w =\n\tlet k = step 1 @w.zz\n\tk + w.n\n", "W has no field zz"),
		one("a type not known", "f : W -> Int\nf _ =\n\tlet g = \\v ->\n\t\tlet k = step 1 @v.n\n\t\tk + v.n\n\t1\n", "must have a known type here"),
		one("a state of another type", "other : Int -> (Int, Str)\nother n = (n, \"\")\n\nf : W -> Int\nf w =\n\tlet k = other @w.n\n\tk + w.n\n", "@w.n gives back Str as the new w.n, which is Int"),
		one("marked twice", "swap : Int -> Int -> (Int, Int)\nswap x y = (y, x)\n\nf : W -> W\nf w =\n\tswap @w.n @w.n\n\tw\n", "w.n "+beside),
		one("whole and part", "both : W -> Int -> (W, Int)\nboth x y = (x, y)\n\nf : W -> W\nf w =\n\tboth @w @w.n\n\tw\n", "w is marked with @, so it may not be another argument"),
		one("part and whole", "both : Int -> W -> (Int, W)\nboth x y = (x, y)\n\nf : W -> W\nf w =\n\tboth @w.n @w\n\tw\n", "w.n "+beside),
		one("one inside the other", "both : In -> Int -> (In, Int)\nboth x y = (x, y)\n\nf : W -> W\nf w =\n\tboth @w.in @w.in.a\n\tw\n", "w.in "+beside),
		one("the local beside its part", "both : W -> Int -> Int\nboth x y = x.n + y\n\nf : W -> Int\nf w =\n\tlet k = both w @w.n\n\tk + w.n\n", "w.n "+beside),
		one("the part beside itself", "f : W -> Int\nf w =\n\tlet k = step w.n @w.n\n\tk + w.n\n", "w.n "+beside),
		one("in brackets beside itself", "f : W -> Int\nf w =\n\tlet k = step (w.n) @w.n\n\tk + w.n\n", "w.n "+beside),
		one("what holds the part", "both : In -> Int -> (Int, Int)\nboth x y = (x.a, y)\n\nf : W -> Int\nf w =\n\tlet k = both w.in @w.in.a\n\tk + w.n\n", "w.in.a "+beside),
		one("what is inside the part", "both : Int -> In -> (Int, In)\nboth x y = (x, y)\n\nf : W -> Int\nf w =\n\tlet k = both w.in.a @w.in\n\tk + w.n\n", "w.in "+beside),
		one("put in by a pipeline", "f : W -> Int\nf w =\n\tlet k = w.n |> step @w.n\n\tk + w.n\n", "w.n "+beside),
		one("bound on the left", "f : W -> Int\nf w =\n\tlet w = step 1 @w.n\n\tw\n", "w is marked with @, which binds it"),
		one("inside brackets", "f : W -> Int\nf w =\n\tlet k = step 1 (@w.n)\n\tk + w.n\n", "@w.n cannot be here"),
		one("inside an operator", "f : W -> Int\nf w =\n\tlet k = 1 + @w.n\n\tk + w.n\n", "@w.n cannot be here"),
		one("into a pipeline", "f : W -> Int\nf w =\n\tlet k = @w.n |> step 1\n\tk + w.n\n", "@ goes on an argument of the last step of a pipeline"),
		one("in a condition", "yes : Int -> (Bool, Int)\nyes n = (True, n)\n\nf : W -> Int\nf w = if yes @w.n then 1 else w.n\n", "@w.n cannot be here"),
		one("in a branch followed by more", "f : Bool -> W -> Int\nf b w =\n\tlet k =\n\t\tlet j = step 1 @w.n\n\t\tif b then j else 0\n\tk + w.n\n", "@w.n cannot be used here"),
		one("a space after the dot", "f : W -> Int\nf w =\n\tlet k = step 1 @w. n\n\tk + w.n\n", "a . reads a field"),
		one("not a name", "f : W -> Int\nf w =\n\tlet k = step 1 @(w.n)\n\tk + w.n\n", "@ is written against the name it marks"),
		one("a number", "f : W -> Int\nf w =\n\tlet k = step 1 @a1.B\n\tk + w.n\n", "expected a name"),
	})
}
