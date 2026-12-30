package fast

import (
	"bytes"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The whole L3 compiler written in L3, against the one written in L2.

// The compiler written in L2 and the compiler written in L3 make the same seed of the one in L3: the seed that p10 compiles with is what either would build.
func TestL3SelfCompile(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("self-compile: not run with -short")
	}

	inL2, err := L3InL2Stages()
	if err != nil {
		t.Fatal(err)
	}

	b, err := l3SelfSeed(inL2, testStages(t), l3Compiler3)
	if err != nil {
		t.Fatal(err)
	}

	// That the seed compiles the sources to itself is TestL3Seed's.
	if !bytes.Equal(b, l3seed) {
		t.Fatalf("the compiler in L2 makes %d bytes of ../l3/compiler3, not testdata/l3seed.p10", len(b))
	}
}

// compiled is what a compiler with these stages makes of a program: the bytes of its module with its tests' values, or why there is none.
func l3CompiledBytes(t testing.TB, stages Stages, load Loader, path string) string {
	t.Helper()

	l2, err := SeedStages()
	if err != nil {
		t.Error(err)

		return ""
	}

	b := &l3Build{
		stages: func() (Stages, error) {
			return stages, nil
		},
		load: load,
		done: map[string]bool{},
	}

	if err := b.file(strings.TrimSuffix(path, ".l3"), ""); err != nil {
		return "error: " + err.Error()
	}

	units := make([]Value, len(b.units))

	for i, u := range b.units {
		if units[i], err = u.value(); err != nil {
			t.Error(err)
		}
	}

	v, err := b.module(func() (Stages, error) {
		return l2, nil
	}, units)
	if err != nil {
		return "error: " + err.Error()
	}

	out, err := EncodeValue(v)
	if err != nil {
		t.Error(err)
	}

	return string(out)
}

// Every program makes the same module, or the same message, whether it is compiled by the compiler written in L2 or by the one in L3, from its seed. It takes minutes, so it is asked for: P10_L3SELF=1.
func TestL3InL3Programs(t *testing.T) {
	t.Parallel()

	if os.Getenv("P10_L3SELF") == "" {
		t.Skip("set P10_L3SELF=1 to compare the two compilers on every program")
	}

	if testing.Short() {
		t.Skip("self-compile: not run with -short")
	}

	inL2, err := L3InL2Stages()
	if err != nil {
		t.Fatal(err)
	}

	stages, err := decodeL3Stages(l3seed)
	if err != nil {
		t.Fatal(err)
	}

	var compiled, refused, tooDeep int

	w := newWorkers()
	defer w.wait()

	compare := func(name string, load Loader, path string) {
		w.do(func() {
			a := l3CompiledBytes(t, inL2, load, path)
			b := l3CompiledBytes(t, stages, load, path)

			w.mu.Lock()
			defer w.mu.Unlock()

			// The two need not use the same depth for one level of the source, so a program that is too deep for both may be found so by different stages.
			switch {
			case a == b:
			case strings.Contains(a, "host_limit") && strings.Contains(b, "host_limit"):
				tooDeep++
			default:
				t.Errorf("%s: in L2 %.300q\nin L3 %.300q", name, a, b)
			}

			if strings.HasPrefix(a, "error: ") {
				refused++
			} else {
				compiled++
			}
		})
	}
	source := func(name, text string) {
		t.Helper()

		compare(name, func(path string) (string, bool) {
			if path == "a.l3" {
				return text, true
			}

			s, ok := l3CheckFiles[path]

			return s, ok
		}, "a.l3")
	}

	// Every L3 file of the prototype, with the nearest folder in which all it uses is found.
	err = filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".l3" {
			return err
		}

		for root := filepath.Dir(path); ; root = filepath.Dir(root) {
			name, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}

			b := &l3Build{
				stages: func() (Stages, error) {
					return inL2, nil
				},
				load: FileLoader(root),
				done: map[string]bool{},
			}

			if b.file(strings.TrimSuffix(name, ".l3"), "") == nil {
				compare(path, FileLoader(root), name)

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

	for _, name := range sortedKeys(sources) {
		source(name, sources[name])
	}

	for i, text := range slices.Concat(l3CheckMistakes, l3CheckAccepted, l3ParseMistakes, l3LowerSources) {
		source(fmt.Sprintf("written %d", i), text)
	}

	for _, text := range sortedKeys(l3UnitErrors) {
		source(text, text)
	}

	typed := &l3Typed{
		r: rand.New(rand.NewPCG(15, 16)),
	}
	grammar := l3Generator{rand.New(rand.NewPCG(17, 18))}
	r := rand.New(rand.NewPCG(19, 20))

	for i := range 1000 {
		typed.wrong = []int{0, 0, 3, 10, 40}[i%5]
		source(fmt.Sprintf("typed %d", i), typed.program())

		text := grammar.program()
		source(fmt.Sprintf("grammar %d", i), text)
		source(fmt.Sprintf("grammar %d mutated", i), mutate(r, text))
		source("lines", randomLines(r))
		source("random", randomText(r, r.IntN(40)))
	}

	// Deep and long programs, at sizes either side of what the machine's limit on nesting allows.
	for _, n := range []int{300, 2000, 8000, 20000} {
		for name, text := range map[string]string{
			"brackets": "f : Int\nf = " + strings.Repeat("(", n) + "1" + strings.Repeat(")", n) + "\n",
			"a long sum": "f : Int\nf = 1" + strings.Repeat(" + 1", n) + "\n",
			"a long list": "f : [Int]\nf = [" + strings.Repeat("1, ", n) + "1]\n",
			"many lets": "f : Int\nf =\n" + strings.Repeat("\tlet x = 1\n", n) + "\tx\n",
			"many ?": "f : Result Int Str -> Result Int Str\nf r =\n" + strings.Repeat("\tlet x = r?\n", n) + "\tOk x\n",
			"many arms": "f : Int -> Int\nf n =\n\tmatch n\n" + strings.Repeat("\t\t1 if n > 0 => 1\n", n) + "\t\t_ => 0\n",
			"a long string": "f : Str\nf = \"" + strings.Repeat("a", n) + "\"\n",
		} {
			source(fmt.Sprintf("%s of %d", name, n), text)
		}
	}

	w.wait()
	t.Logf("%d programs make the same module, %d are refused by both: %d of those as too deep by different stages, and the rest with the same message", compiled, refused, tooDeep)
}
