package fast

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
)

// The compiler written in L3 and its seed, testdata/l3seed.p10, which p10 compiles with; and the compiler written in L2, which only the tests build.

const l3Compiler3 = "../l3/compiler3/"

// L3InL2Stages are the stages of the L3 compiler written in L2 (../l3/compiler/), from its sources.
var L3InL2Stages = sync.OnceValues(func() (Stages, error) {
	l2, err := SeedStages()
	if err != nil {
		return nil, err
	}

	b, err := compileL3Stages(l2, "../l3/")
	if err != nil {
		return nil, err
	}

	// The L2 compiler's lowering gives what lift takes, so the lift in L3 ends it too.
	seeded, err := decodeL3Stages(l3seed)
	if err != nil {
		return nil, err
	}

	stages := Stages{"lift": seeded["lift"]}

	for _, name := range l3StageNames[:len(l3StageNames)-1] {
		n, size := binary.Uvarint(b)
		if stages[name], err = DecodeProgram(b[size : size+int(n)]); err != nil {
			return nil, err
		}

		b = b[size+int(n):]
	}

	return stages, nil
})

// With P10_L3_IN_L2=1 every test here that compiles L3 uses the compiler written in L2.
func init() {
	if os.Getenv("P10_L3_IN_L2") != "" {
		L3Stages = L3InL2Stages
	}
}

// compileL3Stages compiles the sources of the L3 compiler written in L2, under root, with the L2 compiler, and gives them as a seed.
func compileL3Stages(l2 Stages, root string) ([]byte, error) {
	c := NewCompiler(l2, FileLoader(root))

	var out []byte

	for _, name := range l3StageNames[:len(l3StageNames)-1] {
		compiled, err := c.Compile("compiler/" + name + ".l2")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		// The stages' inputs are made by the stage before, so they are not checked.
		b, err := EncodeProgram(compiled.Unchecked)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		out = binary.AppendUvarint(out, uint64(len(b)))
		out = append(out, b...)
	}

	return out, nil
}

// The seed is a fixed point: it compiles the compiler's sources to itself. After a change to them, P10_SEED_WRITE=1 go test -run L3Seed rebuilds it from the seed there is, without the compiler written in L2.
func TestL3Seed(t *testing.T) {
	write := os.Getenv("P10_SEED_WRITE") != ""

	// One that writes its seed runs alone, as others read the file.
	if !write {
		t.Parallel()
	}

	seed := l3seed

	// What the old seed compiles the new sources to may compile them to something else, and that to itself.
	for generation := 1; ; generation++ {
		stages, err := decodeL3Stages(seed)
		if err != nil {
			t.Fatal(err)
		}

		next, err := l3SelfSeed(stages, l3Compiler3)
		if err != nil {
			t.Fatal(err)
		}

		if bytes.Equal(next, seed) {
			break
		}

		if !write {
			t.Fatal("testdata/l3seed.p10 is not what it compiles ../l3/compiler3 to: run P10_SEED_WRITE=1 go test -run L3Seed")
		}

		if generation == 3 {
			t.Fatal("no fixed point after 3 generations")
		}

		seed = next
	}

	if write {
		if err := os.WriteFile("testdata/l3seed.p10", seed, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestL3Entry(t *testing.T) {
	t.Parallel()

	stages, err := L3Stages()
	if err != nil {
		t.Fatal(err)
	}

	load := files(map[string]string{
		"a.l3": "use b\nhidden : Int -> Int\nhidden n = n\npub twice : Int -> Int\ntwice n = b.add n n\npub both : Int -> Int -> Int\nboth a b = a\npub main : Str -> Str\nmain s = s\n",
		"b.l3": "pub add : Int -> Int -> Int\nadd a b = a + b\n",
	})

	p, err := l3Entry(stages, load, "a.l3", "twice")
	if err != nil {
		t.Fatal(err)
	}

	if o := RunBody(p, Small(21), Unlimited); o.Status != "value" || o.Value != Small(42) {
		t.Errorf("twice 21: %s %v %s", o.Status, o.Value, o.Message)
	}

	for name, want := range map[string]string{
		"hidden": "hidden is not pub",
		"both": "both is not written with one parameter",
		"add": "there is no definition of add",
	} {
		if _, err := l3Entry(stages, load, "a.l3", name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, not %q", name, err, want)
		}
	}
}
