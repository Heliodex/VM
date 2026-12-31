package fast

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// The tests of every file are run, but the standard library's, and a file's results are kept until it, or a file it uses however indirectly, changes.
func TestL3RunTests(t *testing.T) {
	t.Parallel()

	sources := map[string]string{
		"a.l3":     "use b\nuse other\npub x : Int\nx = b.y + other.z\ntest x == 3\n",
		"apart.l3": "test 1 == 1\n",
		"b.l3":     "use c\npub y : Int\ny = c.w\ntest y == 1\n",
		"c.l3":     "pub w : Int\nw = 1\ntest w == 1\ntest for n : Int\n\tn < 5\n",
		"other.l3": "pub z : Int\nz = 2\ntest z == 3\n",
	}
	cache := &Cache{
		Dir: t.TempDir(),
	}
	// run gives the reports on the program of root, as text, with the files whose tests were run marked.
	run := func(kept *Cache, root string) string {
		c, err := CompileL3Cached(kept, []byte("test"), files(sources), root)
		if err != nil {
			t.Fatal(err)
		}

		var out []string

		for _, r := range c.RunTests() {
			line := fmt.Sprintf("%s %d", r.File, r.Total)

			for _, f := range r.Failures {
				line += fmt.Sprintf(" [line %d %s %s]", f.Line, f.Status, f.Values)
			}

			if !r.Cached {
				line += " ran"
			}

			out = append(out, line)
		}

		return strings.Join(out, "; ")
	}

	const (
		c          = "c.l3 2 [line 4 value n = 5]"
		b          = "b.l3 1"
		o          = "other.l3 1 [line 3 value ]"
		a          = "a.l3 1"
		all string = c + " ran; " + b + " ran; " + o + " ran; " + a + " ran"
	)

	check := func(when, got, want string) {
		t.Helper()

		if got != want {
			t.Errorf("%s:\n%s\nnot\n%s", when, got, want)
		}
	}

	check("with no cache", run(nil, "a.l3"), all)
	check("first", run(cache, "a.l3"), all)
	check("again", run(cache, "a.l3"), c+"; "+b+"; "+o+"; "+a)
	check("with no cache, after", run(nil, "a.l3"), all)
	// What a file gave is the same whatever program it is part of.
	check("as part of less", run(cache, "b.l3"), c+"; "+b)

	sources["a.l3"] += "\n"

	check("the root changed", run(cache, "a.l3"), c+"; "+b+"; "+o+"; "+a+" ran")

	sources["other.l3"] += "\n"

	check("one import changed", run(cache, "a.l3"), c+"; "+b+"; "+o+" ran; "+a+" ran")

	sources["c.l3"] += "\n"

	check("a file used indirectly changed", run(cache, "a.l3"), c+" ran; "+b+" ran; "+o+"; "+a+" ran")

	sources["apart.l3"] += "\n"

	check("a file apart changed", run(cache, "a.l3"), c+"; "+b+"; "+o+"; "+a)

	// Another compiler reads none of it.
	other, err := CompileL3Cached(cache, []byte("other"), files(sources), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	for _, r := range other.RunTests() {
		if r.Cached {
			t.Errorf("%s: read by another compiler", r.File)
		}
	}
}

// What the host's limit stopped is not kept.
func TestL3RunTestsHostLimit(t *testing.T) {
	// Not beside the others, as the limit is every run's.
	smallStack(t, 1<<20)

	load := files({
		"a.l3": "f : Int -> Int\nf n = if n == 0 then 0 else 1 + f (n - 1)\ntest f 10000000 == 0\n",
	})
	cache := &Cache{
		Dir: t.TempDir(),
	}

	for range 2 {
		c, err := CompileL3Cached(cache, []byte("test"), load, "a.l3")
		if err != nil {
			t.Fatal(err)
		}

		if r := c.RunTests()[0]; r.Cached || len(r.Failures) != 1 || r.Failures[0].Status != "host_limit" {
			t.Errorf("%+v", r)
		}
	}
}

// A test that ran out of time is not kept, so it runs again, and says which flag raises the limit.
func TestL3RunTestsTimeout(t *testing.T) {
	t.Parallel()

	load := files({
		"a.l3": "spin : Int -> Int\nspin n = spin n\ntest spin 0 == 0\n",
	})
	cache := &Cache{
		Dir: t.TempDir(),
	}

	for range 2 {
		c, err := CompileL3Cached(cache, []byte("test"), load, "a.l3")
		if err != nil {
			t.Fatal(err)
		}

		c.Limit = 100 * time.Millisecond
		r := c.RunTests()[0]

		if r.Cached || len(r.Failures) != 1 || r.Failures[0].Status != "timeout" {
			t.Fatalf("%+v", r)
		}

		if want := "it was not over after 100ms; -timeout raises the limit"; r.Failures[0].Message != want {
			t.Errorf("%q, not %q", r.Failures[0].Message, want)
		}
	}
}

// A failure whose shrinking the clock ended is not kept either: elsewhere it may be shrunk further.
func TestL3RunTestsShrinkingCut(t *testing.T) {
	t.Parallel()

	load := files({
		"a.l3": "spin : Int -> Bool\nspin n = spin n\ntest for n : Int\n\tif n > 5000 and n < 1000000 then spin n else n < 1000000\n",
	})
	cache := &Cache{
		Dir: t.TempDir(),
	}

	for range 2 {
		c, err := CompileL3Cached(cache, []byte("test"), load, "a.l3")
		if err != nil {
			t.Fatal(err)
		}

		c.Limit = 300 * time.Millisecond
		r := c.RunTests()[0]

		if r.Cached || len(r.Failures) != 1 || r.Failures[0].Status != "value" || r.Failures[0].Values == "" {
			t.Fatalf("%+v", r)
		}
	}
}
