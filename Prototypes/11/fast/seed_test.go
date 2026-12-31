package fast

import (
	"bytes"
	"os"
	"testing"
)

const programsRoot = "../l2/programs/"

// testStages are the compiler's stages: those of testdata/seed.p11, or of the file P11_SEED names.
func testStages(tb testing.TB) Stages {
	tb.Helper()

	path := os.Getenv("P11_SEED")
	if path == "" {
		path = "testdata/seed.p11"
	}

	b, err := os.ReadFile(path)
	if err != nil {
		tb.Fatal(err)
	}

	s, err := DecodeStages(b)
	if err != nil {
		tb.Fatal(err)
	}

	return s
}

// The seed compiles the compiler's sources to itself. After a change to them, P11_SEED_WRITE=1 compiles them until the output stops changing and writes the new seed.
func TestSeedFixedPoint(t *testing.T) {
	// One that writes its seed runs alone, as others read the file.
	if os.Getenv("P11_SEED_WRITE") == "" {
		t.Parallel()
	}

	if testing.Short() {
		t.Skip("self-compile: not run with -short")
	}

	stages := testStages(t)

	last, err := EncodeStages(stages)
	if err != nil {
		t.Fatal(err)
	}

	write := os.Getenv("P11_SEED_WRITE") != ""

	for range 4 {
		if stages, err = CompileStages(stages, programsRoot); err != nil {
			t.Fatal(err)
		}

		b, err := EncodeStages(stages)
		if err != nil {
			t.Fatal(err)
		}

		if bytes.Equal(b, last) {
			if write {
				if err := os.WriteFile("testdata/seed.p11", b, 0o644); err != nil {
					t.Fatal(err)
				}
			}

			return
		}

		if !write {
			t.Fatal("the seed does not compile its sources to itself: run with P11_SEED_WRITE=1")
		}

		last = b
	}

	t.Fatal("no fixed point")
}
