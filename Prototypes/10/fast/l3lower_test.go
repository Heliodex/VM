package fast

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The fourth stage of the L3 compiler written in L3, the lowering, held against ../l3/compiler/lower.l2: it must give the same bytes for the same checked program, which lift reads as they are. Only programs that the checker accepts reach it.

type l3Lowering struct {
	t testing.TB
	checking *l3Checking
	old, new *Program
	// lowered is written by the workers of checking.
	lowered int
}

func newL3Lowering(t testing.TB) *l3Lowering {
	t.Helper()

	old, new := l3Stage(t, "lower")

	return &l3Lowering{
		t: t,
		checking: newL3Checking(t),
		old: old,
		new: new,
	}
}

// run checks the files of a program and, when they are accepted, runs both lowerings on the result.
func (l *l3Lowering) run(name string, units []Value) {
	input := pipeList(units)

	l.checking.workers.do(func() {
		l.compare(name, input)
	})
}

func (l *l3Lowering) compare(name string, input Value) {
	l.t.Helper()

	checked := RunBody(l.checking.old, input, Unlimited)
	if checked.Status != "value" || checked.Value.(*Con).Tag != 0 {
		return
	}

	run := func(p *Program) (Outcome, []byte) {
		o := RunBody(p, checked.Value.(*Con).Payload, Unlimited)
		if o.Status != "value" {
			l.t.Errorf("%s: %s %s", name, o.Status, o.Message)

			return o, nil
		}

		b, err := EncodeValue(o.Value)
		if err != nil {
			l.t.Error(err)
		}

		return o, b
	}

	a, ab := run(l.old)
	b, bb := run(l.new)

	if !bytes.Equal(ab, bb) {
		l.t.Errorf("%s\nin L2: %s\nin L3: %s", name, FormatValue(a.Value), FormatValue(b.Value))

		return
	}

	l.checking.workers.mu.Lock()
	defer l.checking.workers.mu.Unlock()

	l.lowered++
}

func (l *l3Lowering) source(name, text string) {
	l.t.Helper()

	load := func(path string) (string, bool) {
		if path == "a.l3" {
			return text, true
		}

		s, ok := l3CheckFiles[path]

		return s, ok
	}

	if units, ok := l.checking.units(load, "a.l3"); ok {
		l.run(name+": "+strconv.Quote(text), units)
	}
}

// Sources where a ? is in every place it can be, and patterns of every kind, which are what the lowering does more than copy.
var l3LowerSources = []string{
	l3UnitProgram,
	"f : Result Int Str -> Result Int Str -> Result Int Str\nf a b =\n\tlet x = a?\n\tlet y = if x > 0 then b? + x else (a? - b?)\n\tlet z =\n\t\tmatch y\n\t\t\t1 | 2 => a?\n\t\t\tn if n <= 3 => b? * n\n\t\t\t_ => 0\n\tlet (p, q) = (a?, b?)\n\tOk (z + p + q + ([a?, b?, 3] |> g))\ng : [Int] -> Int\ng x = 1\n",
	"type R = { x : Int, y : Int, z : Int }\ntype T = A Int Str | B | C R\nf : Option T -> Option Int\nf o =\n\tlet t = o?\n\tmatch t\n\t\tA 1 s | A 2 s => Some (str_len s)\n\t\t(A n _) as whole if whole is A 3 _ => Some n\n\t\tC R { y = 0, z } => Some z\n\t\tC R { x, y = 1 } | C R { x = 2, y = x } => Some x\n\t\tC r => Some (h r + (f o)?)\n\t\t_ => None\nh : R -> Int\nh r = { r with y = r.z }.y\nstr_len : Str -> Int\nstr_len s = 1\n",
	"f : [Int] -> [(Int, Str)] -> Int\nf xs ys =\n\tmatch (xs, ys)\n\t\t([], []) => 0\n\t\t([a], _) | (_, [(a, \"q\")]) => a\n\t\t(a :: b :: _, _) if a != b and a >= 0 or not (b <= 1) => a / b |> g\n\t\t((_ :: rest) as all, (n, _) :: _) => f rest ys + n + f all []\n\t\t_ => -1\ng : Result Int Str -> Int\ng r =\n\tmatch r\n\t\tOk n => n % 2 |> (\\m ->\n\t\t\tmatch m\n\t\t\t\tOk k => k\n\t\t\t\tErr _ => 0)\n\t\tErr s => 0\npub main : Str -> Result Str Str\nmain s =\n\tlet n = (\\x -> Ok x) s\n\tlet v = n?\n\tif v is \"\" then Err v else Ok (v .. s)\ntest f [1] [] == 1 fuel 100\ntest for n : Int, xs : [Int]\n\tf xs [] == n\n",
}

// P10_L3LOWER_FULL=1 runs the whole sweep.
func TestL3LowerInL3(t *testing.T) {
	t.Parallel()

	l := newL3Lowering(t)
	full := os.Getenv("P10_L3LOWER_FULL") != ""

	for i, text := range slices.Concat(l3LowerSources, l3CheckAccepted) {
		before := l.lowered
		l.source(fmt.Sprintf("written %d", i), text)
		l.checking.workers.wait()

		if l.lowered == before {
			_, ok := l.checking.units(files(map[string]string{"a.l3": text}), "a.l3")
			if !ok {
				t.Errorf("%q: %v", text, l.checking.why)
			} else {
				l.checking.source("refused", text)
				t.Errorf("%q is refused: %v", text, sortedKeys(l.checking.messages))
			}
		}
	}

	programs := l.checking.l3Repo()
	names := sortedKeys(programs)
	slices.SortStableFunc(names, func(a, b string) int {
		return len(programs[b]) - len(programs[a])
	})

	// Outside the whole sweep, no file that a larger program holds: it is lowered there.
	held := map[string]bool{}

	for _, name := range names {
		units := programs[name]
		last, err := EncodeValue(units[len(units)-1])
		if err != nil {
			t.Fatal(err)
		}

		if !full && held[string(last)] {
			continue
		}

		for _, u := range units {
			b, err := EncodeValue(u)
			if err != nil {
				t.Fatal(err)
			}

			held[string(b)] = true
		}

		l.run(name, units)
	}

	l.checking.workers.wait()
	repo := l.lowered
	sources := repoSources(t)

	each, generated := 8, 25
	if full {
		each, generated = 1, 4000
	}

	for i, name := range sortedKeys(sources) {
		text := sources[name]
		if i%each == 0 && !strings.HasSuffix(name, ".l3") && (strings.Contains(text, " : ") || strings.HasPrefix(text, "test ")) {
			l.source(name, text)
		}
	}

	g := &l3Typed{
		r: rand.New(rand.NewPCG(13, 14)),
	}
	l.checking.workers.wait()
	before := l.lowered

	for i := range generated {
		l.source(fmt.Sprintf("generated %d", i), g.program())
	}

	l.checking.workers.wait()

	if l.lowered-before < generated/2 {
		t.Errorf("only %d of %d generated programs are lowered", l.lowered-before, generated)
	}

	// Long and deep programs.
	for _, n := range []int{300} {
		for name, text := range map[string]string{
			"a long list": "f : [Int]\nf = [" + strings.Repeat("1, ", n) + "1]\n",
			"many ?": "f : Result Int Str -> Result Int Str\nf r =\n" + strings.Repeat("\tlet x = r?\n", n) + "\tOk x\n",
			"many arms": "f : Int -> Int\nf n =\n\tmatch n\n" + strings.Repeat("\t\t1 if n > 0 => 1\n", n) + "\t\t_ => 0\n",
			"a long string": "f : Str\nf = \"" + strings.Repeat("a", 20*n) + "\"\n",
		} {
			count := l.lowered
			l.source(name, text)
			l.checking.workers.wait()

			if l.lowered == count {
				t.Error(name, "is not lowered")
			}
		}
	}

	l.checking.workers.wait()
	t.Logf("%d programs lowered, %d of them files of the prototype", l.lowered, repo)
}
