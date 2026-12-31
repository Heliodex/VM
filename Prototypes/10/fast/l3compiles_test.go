package fast

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Every L3 source that is meant to be valid compiles. The recorded outcomes cannot show this: they would take a refusal as what is to happen.
func TestL3Compiles(t *testing.T) {
	t.Parallel()

	// The files that are meant to be refused, by their path under l3Programs, with what the message must hold. There are none.
	refused := map[string]string{}

	// The files under root that a compilation read.
	reached := map[string]bool{}

	var mu sync.Mutex
	var running sync.WaitGroup

	// They are compiled at once, as the compiler alone takes seconds.
	one := func(root, path string) {
		c, err := compileL3(t, FileLoader(root), path)
		name, _ := filepath.Rel(l3Programs, filepath.Join(root, path))

		mu.Lock()
		defer mu.Unlock()

		if want, no := refused[name]; no {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s is to be refused with %q: %v", name, want, err)
			}

			reached[filepath.Join(root, path)] = true

			return
		}

		if err != nil {
			t.Errorf("%s: %v", filepath.Join(root, path), err)

			return
		}

		for _, file := range c.files {
			reached[filepath.Join(root, file)] = true
			// A file of the standard library is named as one beside the program would be.
			reached[filepath.Join("std", file)] = true
		}
	}

	compile := func(root, path string) {
		running.Add(1)

		go func() {
			defer running.Done()
			one(root, path)
		}()
	}

	// A program is a file at the top of one of these folders, which is its root.
	for _, root := range []string{l3Programs, l3Programs + "behaviour/"} {
		programs, err := filepath.Glob(root + "*.l3")
		if err != nil || len(programs) == 0 {
			t.Fatalf("no programs in %s: %v", root, err)
		}

		for _, p := range programs {
			compile(root, filepath.Base(p))
		}
	}

	for _, stage := range l3StageNames {
		compile(l3Compiler, stage+".l3")
	}

	running.Wait()

	// No file is left out: one that no program uses would never be compiled.
	for _, dir := range []string{l3Programs, l3Compiler, "std"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".l3") && !reached[filepath.Clean(path)] {
				t.Errorf("%s: no program that is compiled here uses it", path)
			}

			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
