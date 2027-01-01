package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// p11 says the same with nothing kept, on the run that keeps it and on the run that reads it, and another build of p11 does not read it.
func TestCachedOutput(t *testing.T) {
	dir := t.TempDir()
	p11 := filepath.Join(dir, "p11")

	if out, err := exec.Command("go", "build", "-o", p11, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))

	programs := map[string]string{
		"error.l3": "test \"a\" == 1\n",
		"fail.l3": "test 1 == 2\ntest 1 == 1\n",
		"pass.l3": "use io\npub main : Str -> io.Step\nmain s = io.Step.Write s (io.filter (\\text -> text))\n\ntest 1 == 1\n",
		"syntax.l3": "test (\n",
	}
	run := func(args ...string) string {
		out, err := exec.Command(p11, args...).CombinedOutput()
		if err != nil {
			return string(out) + err.Error()
		}

		return string(out)
	}
	entries := func() int {
		found, _ := filepath.Glob(filepath.Join(dir, "cache", "p11", "*"))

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

	if out, err := exec.Command("go", "build", "-ldflags=-X main.build=other", "-o", p11, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	run(filepath.Join(dir, "pass.l3"))

	if entries() <= before {
		t.Error("another build read what the first one kept")
	}
}

// A test that fails in a file that is used says which file it is in and what it compared, also when the result was kept. Where its line has other comparisons, the one that failed is marked.
func TestUsedFileFails(t *testing.T) {
	const want = "lib.l3 line 3: the test is False: test y == 1 and y + 1 == 3\n" +
		"    line 3: test y == 1 and y + 1 == 3\n" +
		"                                  ^\n" +
		"    left:   2\n" +
		"    right:  3\n" +
		"1 of 2 tests pass\n"

	dir := t.TempDir()
	p11 := filepath.Join(dir, "p11")

	if out, err := exec.Command("go", "build", "-o", p11, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))

	for name, text := range map[string]string{
		"a.l3": "use lib\npub x : Int\nx = lib.y\ntest x == 1\n",
		"lib.l3": "pub y : Int\ny = 1\ntest y == 1 and y + 1 == 3\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for i, args := range [][]string{{"-nocache"}, {}, {}} {
		if out, err := exec.Command(p11, append(args, filepath.Join(dir, "a.l3"))...).CombinedOutput(); err == nil || string(out) != want {
			t.Errorf("run %d: %v %q", i, err, out)
		}
	}
}

// A program's Fail goes to the standard error and fails the command, and so does output that cannot be written. One that is no longer read ends.
func TestActing(t *testing.T) {
	dir := t.TempDir()
	p11 := filepath.Join(dir, "p11")

	if out, err := exec.Command("go", "build", "-o", p11, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	path := filepath.Join(dir, "a.l3")

	if err := os.WriteFile(path, []byte(`use io

yes : Str -> io.Step
yes text = io.Step.Write text (io.Step.Read (\_ -> yes text))

pub main : Str -> io.Step
main match
	"fail" => io.Step.Write "out\n" (io.Step.Fail "why\n")
	text => yes text
`), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(script string) (string, string, int) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)

		defer cancel()

		var out, errs bytes.Buffer

		cmd := exec.CommandContext(ctx, "bash", "-c", script, "bash", p11, path)
		cmd.Stdout, cmd.Stderr = &out, &errs
		err := cmd.Run()

		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}

		return out.String(), errs.String(), cmd.ProcessState.ExitCode()
	}

	if out, errs, code := run(`"$1" -nocache "$2" fail </dev/null`); out != "out\n" || errs != "why\n" || code != 1 {
		t.Errorf("fail: %q %q %d", out, errs, code)
	}

	// The shell's yes gives input without end.
	if out, errs, code := run(`yes | "$1" -nocache "$2" x >/dev/full`); !strings.HasPrefix(errs, "p11: writing the output: ") || code != 1 {
		t.Errorf("a full device: %q %q %d", out, errs, code)
	}

	if out, errs, _ := run(`yes | "$1" -nocache "$2" x | head -c 3; echo " ${PIPESTATUS[1]}"`); out != "xxx 141\n" || errs != "" {
		t.Errorf("a closed pipe: %q %q", out, errs)
	}
}
