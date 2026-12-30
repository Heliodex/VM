package fast

import (
	"os"
	"path/filepath"
	"testing"
)

// Which files are compiled again after each kind of edit: main imports mid, which imports shapes.
func TestCache(t *testing.T) {
	t.Parallel()

	cache := &Cache{
		Dir: t.TempDir(),
	}
	files := map[string]string{
		"shapes.l2": source("", shapes+"area"),
		"mid.l2": source("area = shapes.l2", "fn n\n\t(area (Square n))"),
		"main.l2": source("twice = mid.l2", "fn x\n\t(+ (twice x) 1)"),
	}
	run := func(step string, hits, misses, want int) {
		t.Helper()

		c := NewCompiler(testStages(t), func(path string) (string, bool) {
			s, ok := files[path]

			return s, ok
		})
		c.Cache = cache

		compiled, err := c.Compile("main.l2")
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}

		if c.Hits != hits || c.Misses != misses {
			t.Errorf("%s: %d files from the cache and %d compiled, want %d and %d", step, c.Hits, c.Misses, hits, misses)
		}

		if out := Run(compiled.Program, Small(3), Unlimited); out.Value != Small(want) {
			t.Errorf("%s: %s %v, want %d", step, out.Status, out.Value, want)
		}
	}

	run("first", 0, 3, 10)
	run("again", 3, 0, 10)

	files["shapes.l2"] = source("", shapes+"let other = fn s\n\t(+ (area s) 100)\nother")

	run("a body", 2, 1, 110)

	files["shapes.l2"] = source("", "type Other =\n\t| Other\n"+shapes+"area")

	run("a type", 0, 3, 10)

	// An entry that does not read is compiled again.
	entries, err := filepath.Glob(filepath.Join(cache.Dir, "*"))
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if err := os.WriteFile(e, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	run("damaged entries", 0, 3, 10)
}
