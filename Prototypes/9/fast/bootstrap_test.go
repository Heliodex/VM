package fast

// The one bootstrap: Prototype 8 compiles lift.l2, its seed's stages and lift are moved to this machine, and they compile the compiler's sources until the output stops changing. It writes testdata/seed.p9. Run it with P9_BOOTSTRAP=1.

import (
	"bytes"
	"os"
	p8 "proto8fast"
	"testing"
	"time"
)

const programsRoot = "../l2/programs/"

func moved(t *testing.T, law *p8.Law) *Program {
	l := &lifter{
		seen: {},
	}
	entry := l.law(t, law)

	return {
		Defs: l.defs,
		Entry: entry.Index,
	}
}

func TestBootstrap(t *testing.T) {
	if os.Getenv("P9_BOOTSTRAP") == "" {
		t.Skip("set P9_BOOTSTRAP=1 to rebuild testdata/seed.p9 from Prototype 8")
	}

	old, err := p8.SeedStages()
	if err != nil {
		t.Fatal(err)
	}

	load := p8.FileLoader(programsRoot)
	text, _ := load("boot/lift.l2")

	lift, err := old.Compile(text, "boot/lift.l2", p8.Loader(load))
	if err != nil {
		t.Fatal(err)
	}

	stages := Stages{
		"lift": moved(t, lift.Law),
	}

	for name, law := range old {
		stages[name] = moved(t, law)
	}

	if path := os.Getenv("P9_GEN0"); path != "" {
		b, err := EncodeStages(stages)
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var last []byte

	for gen := range 4 {
		start := time.Now()

		if stages, err = CompileStages(stages, programsRoot); err != nil {
			t.Fatalf("generation %d: %v", gen+1, err)
		}

		b, err := EncodeStages(stages)
		if err != nil {
			t.Fatal(err)
		}

		t.Logf("generation %d: %d bytes in %s", gen+1, len(b), time.Since(start))

		if bytes.Equal(b, last) {
			if err := os.WriteFile("testdata/seed.p9", b, 0o644); err != nil {
				t.Fatal(err)
			}

			return
		}

		last = b
	}

	t.Fatal("no fixed point")
}
