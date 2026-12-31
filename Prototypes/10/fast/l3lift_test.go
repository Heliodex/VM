package fast

import (
	"bytes"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Lift written in L3 (../l3/compiler/lift.l3) held against lift in L2 (../l2/programs/boot/lift.l2), which compiles L2: it must give the same bytes for the same code.

type l3Lifting struct {
	t testing.TB
	stages, l2 Stages
	cache *Cache
	workers *workers
	// same, deep and deeper are written by the workers. deep counts the codes that are too deep for both, deeper those only too deep for the one in L2.
	same, deep, deeper int
}

// program lifts, with both, what the lowering gives for a program that the checker accepts.
func (l *l3Lifting) program(name string, load Loader, path string) {
	l.workers.do(func() {
		b := &l3Build{
			stages: func() (Stages, error) {
				return l.stages, nil
			},
			cache: l.cache,
			load: load,
			done: map[string]bool{},
		}

		units, err := b.fileUnits(path)
		if err != nil {
			return
		}

		checked, err := stageResult(l.stages, "check", pipeList(units))
		if err != nil {
			return
		}

		code, err := stageRun(l.stages, "lower", checked)
		if err != nil {
			return
		}

		l.lift(name, code)
	})
}

func (l *l3Lifting) lift(name string, code Value) {
	run := func(p *Program, input Value) (Outcome, []byte) {
		o := RunBody(p, input, Unlimited)
		if o.Status != "value" {
			return o, nil
		}

		b, err := EncodeValue(o.Value)
		if err != nil {
			l.t.Error(err)
		}

		return o, b
	}

	a, ab := run(l.l2["lift"], tuple(Small(0), code))
	b, bb := run(l.stages["lift"], code)

	l.workers.mu.Lock()
	defer l.workers.mu.Unlock()

	switch {
	case a.Status == "value" && b.Status == "value" && bytes.Equal(ab, bb):
		l.same++
	case a.Status == "host_limit" && b.Status == "host_limit":
		l.deep++
	case a.Status == "host_limit" && b.Status == "value":
		// The two do not nest the same, and the one in L3 takes more arms.
		l.deeper++
	default:
		l.t.Errorf("%.200s: in L2 %s %s, in L3 %s %s", name, a.Status, a.Message, b.Status, b.Message)
	}
}

// Every file of the prototype, the sources of the tests and generated programs; P10_L3LIFT_FULL=1 takes every source and many more generated ones.
func TestL3LiftInL3(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("differential: not run with -short")
	}

	stages, err := L3Stages()
	if err != nil {
		t.Fatal(err)
	}

	l := &l3Lifting{
		t: t,
		stages: stages,
		l2: testStages(t),
		cache: &Cache{
			Dir: t.TempDir(),
		},
		workers: newWorkers(),
	}
	defer l.workers.wait()

	source := func(name, text string) {
		l.program(name+": "+strconv.Quote(text), l3Loader(text), "a.l3")
	}

	full := os.Getenv("P10_L3LIFT_FULL") != ""
	each, generated := 8, 100
	if full {
		each, generated = 1, 3000
	}

	// Each L3 file with the nearest folder in which all it uses is found. Outside the whole sweep, only the programs: they hold the library and the compiler's own files are lifted by TestL3Seed.
	err = filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".l3" {
			return err
		}

		if !full && filepath.Base(filepath.Dir(path)) != "programs" && filepath.Base(path) != "check.l3" {
			return nil
		}

		for root := filepath.Dir(path); ; root = filepath.Dir(root) {
			name, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}

			b := &l3Build{
				stages: func() (Stages, error) {
					return stages, nil
				},
				cache: l.cache,
				load: FileLoader(root),
				done: map[string]bool{},
			}

			if _, err := b.fileUnits(name); err == nil {
				l.program(path, FileLoader(root), name)

				return nil
			}

			if root == "." || filepath.Base(root) == ".." {
				t.Errorf("%s: no folder its uses are all in", path)

				return nil
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	sources := repoSources(t)

	for i, name := range sortedKeys(sources) {
		text := sources[name]
		if i%each == 0 && !strings.HasSuffix(name, ".l3") && (strings.Contains(text, " : ") || strings.HasPrefix(text, "test ")) {
			source(name, text)
		}
	}

	for _, cases := range l3Corpus(t) {
		for i, c := range cases {
			if strings.HasPrefix(c.Out, "accepted") && c.Src != "" {
				source(fmt.Sprintf("recorded %d", i), c.Src)
			}
		}
	}

	typed := &l3Typed{
		r: rand.New(rand.NewPCG(21, 22)),
	}
	grammar := l3Generator{rand.New(rand.NewPCG(23, 24))}
	r := rand.New(rand.NewPCG(25, 26))

	for i := range generated {
		typed.wrong = []int{0, 0, 3, 10, 40}[i%5]
		source(fmt.Sprintf("typed %d", i), typed.program())

		text := grammar.program()
		source(fmt.Sprintf("grammar %d", i), text)
		source(fmt.Sprintf("grammar %d mutated", i), mutate(r, text))
	}

	// Long and deep programs.
	sizes := []int{300}
	if full {
		sizes = []int{300, 2000, 8000, 20000}
	}

	for _, n := range sizes {
		for name, text := range map[string]string{
			"a long sum": "pub f : Int\nf = 1" + strings.Repeat(" + 1", n) + "\n",
			"a long list": "pub f : [Int]\nf = [" + strings.Repeat("1, ", n) + "1]\n",
			"many lets": "pub f : Int\nf =\n" + numbered("\tlet x%d = 1\n", n) + fmt.Sprintf("\tx%d\n", n),
			"many ?": "pub f : Result Int Str -> Result Int Str\nf r =\n" + numbered("\tlet x%d = r?\n", n) + fmt.Sprintf("\tOk x%d\n", n),
			"many arms": "pub f : Int -> Int\nf n =\n\tmatch n\n" + strings.Repeat("\t\t1 if n > 0 => 1\n", n) + "\t\t_ => 0\n",
		} {
			source(fmt.Sprintf("%s of %d", name, n), text)
		}
	}

	l.workers.wait()
	t.Logf("%d programs lifted to the same bytes, %d too deep for both, %d only for the one in L2", l.same, l.deep, l.deeper)

	if l.same < generated/3 {
		t.Errorf("only %d programs are lifted", l.same)
	}
}

// numbered is n lines, each made with its number from 1.
func numbered(line string, n int) string {
	var b strings.Builder

	for i := range n {
		fmt.Fprintf(&b, line, i+1)
	}

	return b.String()
}
