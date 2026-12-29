package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// p10 says the same with nothing kept, on the run that keeps it and on the run that reads it, and another build of p10 does not read it.
func TestCachedOutput(t *testing.T) {
	dir := t.TempDir()
	p10 := filepath.Join(dir, "p10")

	if out, err := exec.Command("go", "build", "-o", p10, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))

	programs := map[string]string{
		"pass.l3": "pub main : Str -> Str\nmain s = s\n\ntest 1 == 1\n",
		"fail.l3": "test 1 == 2\ntest 1 == 1\n",
		"error.l3": "test \"a\" == 1\n",
		"syntax.l3": "test (\n",
	}
	run := func(args ...string) string {
		out, err := exec.Command(p10, args...).CombinedOutput()
		if err != nil {
			return string(out) + err.Error()
		}

		return string(out)
	}
	entries := func() int {
		found, _ := filepath.Glob(filepath.Join(dir, "cache", "p10", "*"))

		return len(found)
	}

	for name, text := range programs {
		path := filepath.Join(dir, name)

		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}

		before := entries()
		plain := run("-nocache", path)

		if entries() != before {
			t.Errorf("%s: -nocache kept files", name)
		}

		for range 2 {
			if got := run(path); got != plain {
				t.Errorf("%s: %q, but %q with nothing kept", name, got, plain)
			}
		}

		if name == "pass.l3" {
			if got := run(path, "x"); got != "x" {
				t.Errorf("main: %q", got)
			}
		}

		if name == "fail.l3" && !strings.Contains(plain, "1 of 2 tests pass") {
			t.Errorf("fail.l3: %q", plain)
		}
	}

	before := entries()

	if out, err := exec.Command("go", "build", "-ldflags=-X main.build=other", "-o", p10, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	run(filepath.Join(dir, "pass.l3"))

	if entries() <= before {
		t.Error("another build read what the first one kept")
	}
}
