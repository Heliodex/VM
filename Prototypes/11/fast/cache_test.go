package fast

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"proto11/fast/machine"
)

// What is compiled again after each kind of change: main uses mid, which uses leaf, and both use the library.
func TestL3Cache(t *testing.T) {
	t.Parallel()

	cache := &Cache{
		Dir: t.TempDir(),
	}
	files := map[string]string{
		"leaf.l3": "pub base : Int\nbase = 1\n",
		"main.l3": "use mid\n\ntest mid.twice 1 == 4\n",
		"mid.l3": "use leaf\n\npub twice : Int -> Int\ntwice n = (n + leaf.base) * 2\n",
	}
	load := func(path string) (string, bool) {
		s, ok := files[path]

		return s, ok
	}
	compiler := []byte("one")
	run := func(step string, cache *Cache, cached bool, parsed int, pass bool) {
		t.Helper()

		c, err := CompileCached(cache, compiler, load, "main.l3")
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}

		if c.Cached != cached || c.Parsed != parsed {
			t.Errorf("%s: cached %v and %d files parsed, want %v and %d", step, c.Cached, c.Parsed, cached, parsed)
		}

		if o, _, _ := c.RunTest(0); Passed(o) != pass {
			t.Errorf("%s: %s %v, want a pass: %v", step, o.Status, o.Value, pass)
		}
	}

	// The prelude and the three files.
	run("first", cache, false, 4, true)
	run("again", cache, true, 0, true)
	run("no cache", nil, false, 4, true)

	files["main.l3"] = "use mid\n\ntest mid.twice 2 == 4\n"

	run("the file", cache, false, 1, false)

	files["leaf.l3"] = "pub base : Int\nbase = 0\n"

	run("a used file's used file", cache, false, 1, true)

	// An edit that is undone finds what was kept before.
	files["leaf.l3"] = "pub base : Int\nbase = 1\n"

	run("undone", cache, true, 0, false)

	// The type of a used file changes: the file that uses it is checked again, and refused, as it is every time.
	files["leaf.l3"] = "pub base : Str\nbase = \"a\"\n"
	_, plain := CompileCached(nil, compiler, load, "main.l3")

	for range 2 {
		if _, err := CompileCached(cache, compiler, load, "main.l3"); err == nil || plain == nil || err.Error() != plain.Error() {
			t.Errorf("a type: %v, want %v", err, plain)
		}
	}

	delete(files, "leaf.l3")

	if _, err := CompileCached(cache, compiler, load, "main.l3"); err == nil {
		t.Error("a file that is gone: no error")
	}

	files["leaf.l3"] = "pub base : Int\nbase = 1\n"
	// A file may not have a library file's name, however much is kept.
	files["prelude.l3"] = "pub x : Int\nx = 1\n"
	_, plain = CompileCached(nil, compiler, load, "main.l3")

	if _, err := CompileCached(cache, compiler, load, "main.l3"); err == nil != (plain == nil) {
		t.Errorf("a library name: %v, want %v", err, plain)
	}

	delete(files, "prelude.l3")

	compiler = []byte("two")

	run("another compiler", cache, false, 4, false)

	entries, err := filepath.Glob(filepath.Join(cache.Dir, "*"))
	if err != nil {
		t.Fatal(err)
	}

	kept := map[string][]byte{}

	for _, e := range entries {
		if kept[e], err = os.ReadFile(e); err != nil {
			t.Fatal(err)
		}
	}

	damage := map[string]func([]byte) []byte{
		"cut short": func(b []byte) []byte {
			return b[:len(b)-1]
		},
		"emptied": func([]byte) []byte {
			return nil
		},
		"a bit changed": func(b []byte) []byte {
			b = bytes.Clone(b)
			b[len(b)-1] ^= 1

			return b
		},
		// A whole entry under another's key.
		"swapped": func([]byte) []byte {
			return kept[entries[0]]
		},
	}

	for name, f := range damage {
		for _, e := range entries {
			if err := os.WriteFile(e, f(kept[e]), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		if name == "swapped" {
			if err := os.WriteFile(entries[0], kept[entries[1]], 0o600); err != nil {
				t.Fatal(err)
			}
		}

		run(name, cache, false, 4, false)
		run(name+", again", cache, true, 0, false)
	}

	// Writers at once, with readers: every one gets a whole program.
	shared := &Cache{
		Dir: t.TempDir(),
	}

	var wait sync.WaitGroup

	for range 8 {
		wait.Go(func() {
			for range 3 {
				if c, err := CompileCached(shared, compiler, load, "main.l3"); err != nil {
					t.Error(err)
				} else if o, _, _ := c.RunTest(0); o.Status != "value" || Passed(o) {
					t.Errorf("at once: %s %v", o.Status, o.Value)
				}
			}
		})
	}

	wait.Wait()

	if left, _ := filepath.Glob(filepath.Join(shared.Dir, "tmp-*")); len(left) > 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

// An entry that is whole, but is not what the compiler would have kept, is an error, not a crash.
func TestCacheOfAnotherShape(t *testing.T) {
	t.Parallel()

	load := files(map[string]string{"a.l3": "use io\npub main : Str -> io.Step\nmain _ = io.filter (\\s -> s)\ntest for n : Int\n\tn == n\n"})

	for _, wrong := range []machine.Value{
		machine.Small(1),
		machine.Bytes("x"),
		machine.BlockOf(machine.Small(1), machine.Nil, machine.Small(2)),
		machine.BlockOf(machine.Small(1), machine.ListOf(machine.Small(2)), machine.Small(3)),
		machine.ListOf(machine.ListOf(machine.Small(0))),
	} {
		cache := &Cache{
			Dir: t.TempDir(),
		}

		if _, err := CompileCached(cache, []byte("test"), load, "a.l3"); err != nil {
			t.Fatal(err)
		}

		entries, err := os.ReadDir(cache.Dir)
		if err != nil {
			t.Fatal(err)
		}

		for _, e := range entries {
			cache.putValue(e.Name(), wrong)
		}

		if _, err := CompileCached(cache, []byte("test"), load, "a.l3"); err == nil {
			t.Errorf("%s is read", formatValue(wrong))
		}
	}
}
