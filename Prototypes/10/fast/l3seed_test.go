package fast

import (
	"bytes"
	"os"
	"testing"
)

// The seed of the L3 compiler is what its sources compile to. After a change to them, P10_SEED_WRITE=1 go test -run L3Seed rebuilds it.
func TestL3Seed(t *testing.T) {
	// One that writes its seed runs alone, as others read the file.
	if os.Getenv("P10_SEED_WRITE") == "" {
		t.Parallel()
	}

	l2 := testStages(t)

	b, err := CompileL3Stages(l2, "../l3/")
	if err != nil {
		t.Fatal(err)
	}

	if os.Getenv("P10_SEED_WRITE") != "" {
		if err := os.WriteFile("testdata/l3seed.p10", b, 0o644); err != nil {
			t.Fatal(err)
		}

		return
	}

	if !bytes.Equal(b, l3seed) {
		t.Fatal("testdata/l3seed.p10 is not what ../l3/compiler compiles to: run P10_SEED_WRITE=1 go test -run L3Seed")
	}
}
