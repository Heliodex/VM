package fast

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"proto11/fast/machine"
)

// The compiler and its seed, testdata/l3seed.p11, which p11 compiles with.
const l3Compiler = "../l3/compiler/"

func TestL3Entry(t *testing.T) {
	t.Parallel()

	stages, err := SeedStages()
	if err != nil {
		t.Fatal(err)
	}

	load := files({
		"a.l3": "use b\nuse io\nhidden : Int -> Int\nhidden n = n\ntest hidden 1 == 1\npub twice : Int -> Int\ntwice n = b.add n n\npub both : Int -> Int -> Int\nboth a _ = a\npub main : Str -> io.Step\nmain s = io.filter (\\_ -> s)\n",
		"b.l3": "pub add : Int -> Int -> Int\nadd a b = a + b\n",
	})

	p, err := entryProgram(stages, load, "a.l3", "twice")
	if err != nil {
		t.Fatal(err)
	}

	if o := machine.Run(p, machine.Limits{}, machine.Small(21)); o.Status != "value" || o.Value != machine.Small(42) {
		t.Errorf("twice 21: %s %v %s", o.Status, o.Value, o.Message)
	}

	for name, want := range map[string]string{
		"add": "there is no definition of add",
		"both": "both is not written with one parameter",
		"hidden": "hidden is not pub",
	} {
		if _, err := entryProgram(stages, load, "a.l3", name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, not %q", name, err, want)
		}
	}
}

// The seed is a fixed point: it compiles the compiler's sources to itself. After a change to them, P11_SEED_WRITE=1 go test -run L3Seed rebuilds it from the seed there is, without the compiler written in L2.
func TestL3Seed(t *testing.T) {
	write := os.Getenv("P11_SEED_WRITE") != ""
	// One that writes its seed runs alone, as others read the file.
	if !write {
		t.Parallel()
	}

	seed := seed

	// What the old seed compiles the new sources to may compile them to something else, and that to itself.
	for generation := 1; ; generation++ {
		stages, err := decodeStages(seed)
		if err != nil {
			t.Fatal(err)
		}

		next, err := selfSeed(stages, l3Compiler)
		if err != nil {
			t.Fatal(err)
		}

		if bytes.Equal(next, seed) {
			break
		}

		if !write {
			t.Fatal("testdata/l3seed.p11 is not what it compiles ../l3/compiler to: run P11_SEED_WRITE=1 go test -run L3Seed")
		}

		if generation == 3 {
			t.Fatal("no fixed point after 3 generations")
		}

		seed = next

		// A change of layout takes the Go code a generation at a time.
		if os.Getenv("P11_SEED_ONCE") != "" {
			break
		}
	}

	if write {
		if err := os.WriteFile("testdata/l3seed.p11", seed, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
