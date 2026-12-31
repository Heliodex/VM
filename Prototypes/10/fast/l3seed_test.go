package fast

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// The compiler and its seed, testdata/l3seed.p10, which p10 compiles with.

const l3Compiler = "../l3/compiler/"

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

		next, err := l3SelfSeed(stages, l3Compiler)
		if err != nil {
			t.Fatal(err)
		}

		if bytes.Equal(next, seed) {
			break
		}

		if !write {
			t.Fatal("testdata/l3seed.p10 is not what it compiles ../l3/compiler to: run P10_SEED_WRITE=1 go test -run L3Seed")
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
		"a.l3": "use b\nhidden : Int -> Int\nhidden n = n\ntest hidden 1 == 1\npub twice : Int -> Int\ntwice n = b.add n n\npub both : Int -> Int -> Int\nboth a _ = a\npub main : Str -> Str\nmain s = s\n",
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
