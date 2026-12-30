package fast

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The whole L3 compiler written in L3: its four stages compile L3 to the desugarer's code, and L2's lift, which is not part of it, makes the module. Nothing outside the tests builds it: p10 compiles with the stages in L2.

// With P10_L3_IN_L3=1 every test here that compiles L3 uses the compiler written in L3, built by the one written in L2.
func init() {
	if os.Getenv("P10_L3_IN_L3") == "" {
		return
	}

	inL2 := L3Stages
	L3Stages = sync.OnceValues(func() (Stages, error) {
		stages, err := inL2()
		if err != nil {
			return nil, err
		}

		l2, err := SeedStages()
		if err != nil {
			return nil, err
		}

		seed, err := l3InL3Seed(stages, l2)
		if err != nil {
			return nil, err
		}

		return decodeL3Stages(seed)
	})
}

// l3InL3Seed compiles the L3 compiler written in L3 with these stages, and gives it as a seed, in the form of testdata/l3seed.p10.
func l3InL3Seed(stages, l2 Stages) ([]byte, error) {
	var out []byte

	for _, name := range l3StageNames {
		p, err := l3InL3Stage(stages, l2, name)
		if err != nil {
			return nil, err
		}

		b, err := EncodeProgram(p)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		out = binary.AppendUvarint(out, uint64(len(b)))
		out = append(out, b...)
	}

	return out, nil
}

// The compiler written in L3 compiles itself to the same bytes. The first generation is compiled by the compiler written in L2, and each after it by the one before.
func TestL3SelfCompile(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("self-compile: not run with -short")
	}

	l2, err := SeedStages()
	if err != nil {
		t.Fatal(err)
	}

	stages, err := decodeL3Stages(l3seed)
	if err != nil {
		t.Fatal(err)
	}

	var seeds [][]byte

	for generation := 1; generation <= 3; generation++ {
		seed, err := l3InL3Seed(stages, l2)
		if err != nil {
			t.Fatalf("generation %d: %v", generation, err)
		}

		if stages, err = decodeL3Stages(seed); err != nil {
			t.Fatalf("generation %d: %v", generation, err)
		}

		seeds = append(seeds, seed)
		t.Logf("generation %d: %d bytes", generation, len(seed))
	}

	// The first equals the second only if the compiler in L3 gives what the one in L2 gives for its own sources.
	if !bytes.Equal(seeds[0], seeds[1]) || !bytes.Equal(seeds[1], seeds[2]) {
		t.Fatal("no fixed point")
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

// Every program makes the same module, or the same message, whether it is compiled by the compiler written in L2 or by the one in L3 that has compiled itself. It takes minutes, so it is asked for: P10_L3SELF=1.
func TestL3InL3Programs(t *testing.T) {
	t.Parallel()

	if os.Getenv("P10_L3SELF") == "" {
		t.Skip("set P10_L3SELF=1 to compare the two compilers on every program")
	}

	if testing.Short() {
		t.Skip("self-compile: not run with -short")
	}

	l2, err := SeedStages()
	if err != nil {
		t.Fatal(err)
	}

	inL2, err := decodeL3Stages(l3seed)
	if err != nil {
		t.Fatal(err)
	}

	// Compiled by the compiler written in L2, and then by itself.
	first, err := l3InL3Seed(inL2, l2)
	if err != nil {
		t.Fatal(err)
	}

	stages, err := decodeL3Stages(first)
	if err != nil {
		t.Fatal(err)
	}

	second, err := l3InL3Seed(stages, l2)
	if err != nil {
		t.Fatal(err)
	}

	if stages, err = decodeL3Stages(second); err != nil {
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
