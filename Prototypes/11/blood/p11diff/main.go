// Command p11diff runs the Go p11 and the Blood one on the same files and reports every difference in what they write and how they exit.
//
// From Prototypes/11:
//
//	(cd fast && go build -o /tmp/p11go ./cmd/p11)
//	(cd blood/tool && blood build -o /tmp/p11b)
//	go run ./blood/p11diff -go /tmp/p11go -blood /tmp/p11b
//
// The cases are the programs and benchmarks of l3, the recorded cases of fast/testdata/l3expect (their tests, main on their input and on an argument, and -fmt-check and -fmt), the programs of fast/testdata/before, command lines that are refused, and files that cannot be compiled. Each is run with nothing kept, and again twice with a cache.
//
// What is allowed to differ is nothing; a case that does is written out in full.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

type (
	// run is one command line, in a folder, with its input.
	run struct {
		name  string
		dir   string
		args  []string
		stdin string
		// script is run by bash in place of p11, with "$P11" the binary, when the case is about pipes and devices.
		script string
		// cached says to run it twice more with a cache.
		cached bool
		// after is a file whose content is compared after the run, which each binary has a copy of.
		after string
	}

	result struct {
		out, errs string
		code      int
		after     string
	}

	l3Case struct {
		File  string `json:"file"`
		In    string `json:"in"`
		Src   string `json:"src"`
		Limit int    `json:"limit"`
	}
)

var (
	goBinary    = flag.String("go", "", "the Go p11")
	bloodBinary = flag.String("blood", "", "the Blood p11")
	jobs        = flag.Int("jobs", 2, "cases run at once")
	only        = flag.String("only", "", "only cases whose name matches")
	slow        = flag.Duration("slow", 10*time.Second, "name the cases that take longer")
	keep        = flag.String("dir", "", "the folder the cases are written to (default: a new one, removed)")
	// A run that ends for the host's own limit on memory says so in its own words.
	valuesLimit = regexp.MustCompile(`the run's values are over their limit`)
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

// execute runs one binary on a case, in a folder of its own, which holds a copy of the case's.
func execute(binary string, r run, folder, cache string) result {
	check(os.CopyFS(folder, os.DirFS(r.dir)))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// A case that takes long is named, with the binary: it is either a slow one or a fault.
	began := time.Now()

	defer func() {
		if took := time.Since(began); took > *slow {
			fmt.Printf("slow: %s: %s took %s\n", r.name, filepath.Base(binary), took.Round(time.Second/10))
		}
	}()

	var cmd *exec.Cmd

	if r.script != "" {
		cmd = exec.CommandContext(ctx, "bash", "-c", r.script)
	} else {
		cmd = exec.CommandContext(ctx, binary, r.args...)
	}

	var out, errs bytes.Buffer

	cmd.Dir = folder
	cmd.Stdin = strings.NewReader(r.stdin)
	cmd.Stdout, cmd.Stderr = &out, &errs
	cmd.Env = append(os.Environ(), "P11="+binary, "XDG_CACHE_HOME="+cache)
	err := cmd.Run()

	var exit *exec.ExitError

	if err != nil && !errors.As(err, &exit) {
		panic(err)
	}

	res := result{out: out.String(), errs: errs.String(), code: cmd.ProcessState.ExitCode()}

	if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		res.code = 128 + int(status.Signal())
	}

	if r.after != "" {
		b, err := os.ReadFile(filepath.Join(folder, r.after))
		if err == nil {
			res.after = string(b)
		}
	}

	return res
}

func clip(s string) string {
	if len(s) > 2_000 {
		return s[:1_000] + " … " + s[len(s)-1_000:]
	}

	return s
}

func describe(r result) string {
	return fmt.Sprintf("  status %d\n  out:  %q\n  errs: %q\n  file: %q", r.code, clip(r.out), clip(r.errs), clip(r.after))
}

// compare gives what differs between the two binaries on a case, or "".
func compare(r run, scratch string) string {
	type mode struct {
		name string
		runs int
	}

	modes := []mode{{"nothing kept", 1}}

	if r.cached {
		modes = append(modes, mode{"cached", 2})
	}

	for _, m := range modes {
		caches := [2]string{filepath.Join(scratch, "cache-go"), filepath.Join(scratch, "cache-blood")}
		args := r.args

		if m.name == "nothing kept" && r.script == "" {
			args = append([]string{"-nocache"}, args...)
		}

		one := r
		one.args = args

		for n := range m.runs {
			a := execute(*goBinary, one, filepath.Join(scratch, fmt.Sprintf("go-%s-%d", m.name[:1], n)), caches[0])
			b := execute(*bloodBinary, one, filepath.Join(scratch, fmt.Sprintf("blood-%s-%d", m.name[:1], n)), caches[1])

			if want, ok := expected[r.name]; ok && n == 0 && !strings.Contains(a.out+a.errs, want) {
				return fmt.Sprintf("%s: the Go command does not say %q, so the case does not test what it is for:\n%s", r.name, want, describe(a))
			}

			if a != b {
				return fmt.Sprintf("%s (%s, run %d): %q in %s\n go:\n%s\n blood:\n%s", r.name, m.name, n+1, args, r.dir, describe(a), describe(b))
			}
		}
	}

	return ""
}

// checkFiles reads the files that the recorded sources use, which are written in the Go test.
func checkFiles() map[string]string {
	file, err := parser.ParseFile(token.NewFileSet(), "fast/expect_test.go", nil, 0)
	check(err)

	out := map[string]string{}

	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || spec.Names[0].Name != "l3CheckFiles" {
			return true
		}

		for _, e := range spec.Values[0].(*ast.CompositeLit).Elts {
			pair := e.(*ast.KeyValueExpr)
			key, err := strconv.Unquote(pair.Key.(*ast.BasicLit).Value)
			check(err)
			value, err := strconv.Unquote(pair.Value.(*ast.BasicLit).Value)
			check(err)

			out[key] = value
		}

		return false
	})

	if len(out) == 0 {
		panic("no files of the recorded cases were found")
	}

	return out
}

func write(dir, name, text string) {
	path := filepath.Join(dir, name)

	check(os.MkdirAll(filepath.Dir(path), 0o700))
	check(os.WriteFile(path, []byte(text), 0o600))
}

// copyTree copies the .l3 files of a folder into a case's folder.
func copyTree(to, from string) {
	check(filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".l3") {
			return err
		}

		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		name, err := filepath.Rel(from, path)
		write(to, name, string(b))

		return err
	}))
}

// programCases are the runs of one program file of a folder: its tests, its main and its formatting.
func programCases(label, dir, path, input string, limit int, cached bool) (out []run) {
	var flags []string

	if limit > 0 {
		flags = []string{"-timeout", fmt.Sprintf("%dms", limit)}
	}

	with := func(args ...string) []string {
		return append(append([]string{}, flags...), args...)
	}
	out = append(out, run{name: label + " tests", dir: dir, args: with(path), cached: cached})

	text, err := os.ReadFile(filepath.Join(dir, path))
	check(err)

	// A case with a time limit has a main that does not end, which the command has no limit for.
	if limit == 0 && (strings.Contains(string(text), "\npub main") || strings.HasPrefix(string(text), "pub main")) {
		out = append(out, run{name: label + " main on input", dir: dir, args: with(path, ""), stdin: input, cached: cached})

		if len(input) < 10_000 && !strings.Contains(input, "\x00") {
			out = append(out, run{name: label + " main on argument", dir: dir, args: with(path, input), stdin: "one\ntwo\n"})
		}
	}

	out = append(out, run{name: label + " fmt-check", dir: dir, args: []string{"-fmt-check", path}})
	out = append(out, run{name: label + " fmt", dir: dir, args: []string{"-fmt", path}, after: path})

	return out
}

func recordedCases(scratch string) (out []run) {
	files := checkFiles()
	paths, err := filepath.Glob("fast/testdata/l3expect/*.jsonl")
	check(err)

	for _, path := range paths {
		f, err := os.Open(path)
		check(err)

		d := json.NewDecoder(f)

		for i := 1; ; i++ {
			var c l3Case

			if err := d.Decode(&c); err == io.EOF {
				break
			} else {
				check(err)
			}

			label := fmt.Sprintf("%s:%d", strings.TrimSuffix(filepath.Base(path), ".jsonl"), i)
			dir := filepath.Join(scratch, "cases", label)
			name := "a.l3"

			if c.File != "" {
				from := filepath.Join("fast", c.File)
				name = filepath.Base(from)
				copyTree(dir, filepath.Dir(from))
			} else {
				for n, text := range files {
					write(dir, n, text)
				}

				write(dir, name, c.Src)
			}

			// Every case is cached that is not one of a long row of like ones.
			out = append(out, programCases(label, dir, name, c.In, c.Limit, i%4 == 0 || c.File != "")...)
		}

		f.Close()
	}

	return out
}

func repositoryCases(scratch string) (out []run) {
	input := "the cat sat on the mat, the end.\nThe CAT? 12 12\n{\"a\": [1, 2]}\n# head\n"

	for _, folder := range []string{"l3/programs", "l3/bench", "fast/testdata/before"} {
		dir := filepath.Join(scratch, "repo", strings.ReplaceAll(folder, "/", "-"))
		copyTree(dir, folder)

		paths, err := filepath.Glob(filepath.Join(folder, "*.l3"))
		check(err)

		for _, path := range paths {
			out = append(out, programCases(path, dir, filepath.Base(path), input, 0, true)...)
		}
	}

	// The compiler itself, which is the largest program there is.
	dir := filepath.Join(scratch, "repo", "compiler")
	copyTree(dir, "l3/compiler")

	paths, err := filepath.Glob("l3/compiler/*.l3")
	check(err)

	for _, path := range paths {
		out = append(out, programCases(path, dir, filepath.Base(path), input, 0, true)...)
	}

	return out
}

// errorCases are the failures of the command itself, of compiling and of runs, that the recorded cases do not have.
func errorCases(scratch string) (out []run) {
	dir := filepath.Join(scratch, "errors")
	files := map[string]string{
		"ok.l3":     "test 1 == 1\n",
		"fail.l3":   "test 1 == 2\ntest 1 == 1\ntest [1, 2, 3] == [1, 2]\ntest \"a\\nb\" == \"a\"\ntest 1 < 2 < 2\ntest 3 < 2 < 4\n",
		"error.l3":  "down : Int -> Int\ndown n = down (n + 1) + 1\nthird : Int -> Int\nthird n = down n + 1\nsecond : Int -> Int\nsecond n = third n + 1\nfirst : Int -> Int\nfirst n = second n + 1\nouter : Int -> Int\nouter n = first n + 1\ntest outer 0 == 1\n",
		"syntax.l3": "test (\n",
		"type.l3":   "test \"a\" == 1\n",
		"self.l3":   "use self\n",
		"uses.l3":   "use syntax\n",
		"chain.l3":  "use chain2\n",
		"chain2.l3": "use chain3\n",
		"chain3.l3": "use nothing\n",
		// In a folder of their own: a str.l3 beside the other files would end them all.
		"clash/str.l3":     "test 1 == 1\n",
		"clash/usesstr.l3": "use str\ntest 1 == 1\n",
		"latin.l3":         "test 1 == 1\n; \xff\n",
		"lib.l3":           "pub y : Int\ny = 1\ntest y == 1 and y + 1 == 3\n",
		"a.l3":             "use lib\npub x : Int\nx = lib.y\ntest x == 1\n",
		"slow.l3":          "spin : Int -> Int\nspin n = spin (n + 1)\ntest spin 0 == 1\ntest 1 == 2\n",
		"deep.l3":          "down : Int -> Int\ndown n = down (n + 1) + 1\ntest down 0 == 1\n",
		"propstop.l3":      "use int\nf : Int -> Int\nf n = n / 10\ntest for n : Int\n\tf n < 100\ntest for n : Positive\n\tg n == 0\ng : Int -> Int\ng n = g n + 1\n",
		"nomain.l3":        "test 1 == 1\n",
		"main.l3": "use io\ndown : Int -> Int\ndown n = down (n + 1) + 1\nboom : Int -> Int\nboom n = down n + 1\npub main : Str -> io.Step\nmain match\n" +
			"\t\"fail\" => io.Step.Write \"out\\n\" (io.Step.Fail \"why\\n\")\n" +
			"\t\"boom\" => io.Step.Write \"out\\n\" (io.Step.Write (if boom 1 == 0 then \"a\" else \"b\") io.Step.Done)\n" +
			"\t\"lines\" => io.Step.Read count\n" +
			"\t\"all\" => io.Step.ReadAll (\\text -> io.Step.Write text io.Step.Done)\n" +
			"\ttext => yes text\n" +
			"count : Option Str -> io.Step\ncount match\n\tNone => io.Step.Done\n\tSome line => io.Step.Write line (io.Step.Read count)\n" +
			"yes : Str -> io.Step\nyes text = io.Step.Write text (io.Step.Read (\\_ -> yes text))\n",
		"sub/inner.l3":   "test 1 == 2\n",
		"dir.l3/x.l3":    "test 1 == 1\n",
		"plain.txt":      "test 1 == 1\n",
		"unformatted.l3": "test 1==1\n",
	}

	for name, text := range files {
		write(dir, name, text)
	}

	add := func(name string, args ...string) {
		out = append(out, run{name: "errors " + name, dir: dir, args: args, cached: true})
	}

	for _, name := range []string{"ok", "fail", "error", "syntax", "type", "self", "uses", "chain", "clash/str", "clash/usesstr", "latin", "a", "lib", "propstop", "nomain", "missing"} {
		add(name, name+".l3")
	}

	add("timeout", "-timeout", "300ms", "slow.l3")
	add("timeout written", "-timeout=1.5s", "slow.l3")
	add("timeout minutes", "-timeout", "1h2m", "ok.l3")
	add("property timeout", "-timeout", "1ns", "propstop.l3")
	add("property stack", "-stack-mb", "1", "propstop.l3")
	add("deep", "-stack-mb", "1", "deep.l3")
	add("deep, more stack", "--stack-mb=0x10", "deep.l3")
	add("sub", "sub/inner.l3")
	add("root", "-root", ".", "sub/inner.l3")
	add("root above", "-root=sub", "ok.l3")
	add("root dot", "-root", "./sub/..", "./a.l3")
	add("absolute and relative", "-root", "/", "ok.l3")
	add("no suffix", "plain.txt")
	add("directory", "dir.l3")
	add("no main", "nomain.l3", "x")
	add("main fail", "main.l3", "fail")
	add("main error", "main.l3", "boom")
	add("main stack", "-stack-mb", "1", "main.l3", "boom")
	add("argument not UTF-8", "main.l3", "\xff")

	for name, input := range map[string]string{"empty": "", "lines": "a\n\nbé\nlast", "bad line": "a\nb\xff\nc\n", "long": strings.Repeat("0123456789abcdef\n", 30_000)} {
		for _, what := range []string{"lines", "all"} {
			out = append(out, run{name: "errors input " + name + " " + what, dir: dir, args: []string{"main.l3", what}, stdin: input})
		}
	}

	for name, args := range map[string][]string{
		"nothing":           {},
		"three":             {"ok.l3", "a", "b"},
		"unknown flag":      {"-nope", "ok.l3"},
		"help":              {"-h"},
		"long help":         {"--help"},
		"bad syntax":        {"---x"},
		"no value":          {"-root"},
		"no timeout":        {"-timeout"},
		"bad timeout":       {"-timeout", "10", "ok.l3"},
		"bad timeout too":   {"-timeout=x", "ok.l3"},
		"zero timeout":      {"-timeout", "0", "ok.l3"},
		"negative timeout":  {"-timeout", "-1s", "ok.l3"},
		"bad stack":         {"-stack-mb", "x", "ok.l3"},
		"huge stack":        {"-stack-mb", "99999999999999999999", "ok.l3"},
		"too much stack":    {"-stack-mb", "9999999999999", "ok.l3"},
		"no stack":          {"-stack-mb", "0", "ok.l3"},
		"bad bool":          {"-fmt=maybe", "ok.l3"},
		"false bool":        {"-fmt=false", "ok.l3"},
		"end of flags":      {"--", "ok.l3"},
		"flags after file":  {"ok.l3", "-nocache"},
		"dash":              {"-"},
		"both formats":      {"-fmt", "-fmt-check", "ok.l3"},
		"format nothing":    {"-fmt"},
		"format missing":    {"-fmt-check", "missing.l3", "unformatted.l3", "syntax.l3", "latin.l3", "dir.l3", "ok.l3/x"},
		"format unreadable": {"-fmt", "dir.l3", "missing.l3"},
	} {
		out = append(out, run{name: "errors flags " + name, dir: dir, args: args})
	}

	out = append(out, run{name: "errors format writes", dir: dir, args: []string{"-fmt", "unformatted.l3"}, after: "unformatted.l3"})

	for name, script := range map[string]string{
		"full device":     `yes | timeout 60 "$P11" -nocache main.l3 x >/dev/full`,
		"closed pipe":     `yes | timeout 60 "$P11" -nocache main.l3 x | head -c 3; echo " ${PIPESTATUS[1]}"`,
		"input is folder": `timeout 60 "$P11" -nocache main.l3 lines < .`,
		"full tests":      `timeout 60 "$P11" -nocache fail.l3 >/dev/full`,
		"one stream":      `timeout 60 "$P11" -nocache error.l3 2>&1`,
		"one stream a":    `timeout 60 "$P11" -nocache a.l3 2>&1`,
		"one stream main": `timeout 60 "$P11" -nocache main.l3 boom 2>&1`,
		"no cache folder": `XDG_CACHE_HOME=relative HOME= timeout 60 "$P11" fail.l3`,
		"cache not there": `XDG_CACHE_HOME=/dev/null timeout 60 "$P11" fail.l3`,
	} {
		out = append(out, run{name: "errors script " + name, dir: dir, script: script})
	}

	return out
}

// expected are words that the Go command says in a case, so that no case agrees only because both stop before they get to what it is for.
var expected = map[string]string{
	"errors clash/usesstr":          "has the name of a file of the standard library",
	"errors error":                  "in error.l3 line",
	"errors deep":                   "host_limit",
	"errors timeout":                "timed out",
	"errors main fail":              "why",
	"errors main error":             "p11: host_limit",
	"errors main stack":             "p11: host_limit",
	"errors argument not UTF-8":     "the argument",
	"errors input lines lines":      "bé",
	"errors input lines all":        "last",
	"errors input bad line lines":   "line 2 is not valid",
	"errors input bad line all":     "the text is not valid",
	"errors input long lines":       "0123456789abcdef",
	"errors script full device":     "writing the output",
	"errors script closed pipe":     "141",
	"errors script input is folder": "the input",
	"errors script one stream main": "p11:",
}

func main() {
	flag.Parse()

	if *goBinary == "" || *bloodBinary == "" {
		flag.Usage()
		os.Exit(2)
	}

	for _, p := range []*string{goBinary, bloodBinary} {
		abs, err := filepath.Abs(*p)
		check(err)

		*p = abs
	}

	scratch := *keep

	if scratch == "" {
		dir, err := os.MkdirTemp("", "p11diff-*")
		check(err)

		scratch = dir

		defer os.RemoveAll(dir)
	}

	var cases []run

	cases = append(cases, repositoryCases(scratch)...)
	cases = append(cases, errorCases(scratch)...)
	cases = append(cases, propertyCases(scratch)...)
	cases = append(cases, recordedCases(scratch)...)

	if *only != "" {
		match := regexp.MustCompile(*only)

		var kept []run

		for _, c := range cases {
			if match.MatchString(c.name) {
				kept = append(kept, c)
			}
		}

		cases = kept
	}

	var (
		wg      sync.WaitGroup
		next    atomic.Int64
		differs atomic.Int64
		mu      sync.Mutex
	)

	start := time.Now()

	for range *jobs {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(cases) {
					return
				}

				folder := filepath.Join(scratch, "run", strconv.Itoa(i))

				if said := compare(cases[i], folder); said != "" {
					mu.Lock()

					if n := differs.Add(1); n <= 25 && !valuesLimit.MatchString(said) {
						fmt.Println(said)
					} else {
						fmt.Println(cases[i].name)
					}

					mu.Unlock()
				}

				check(os.RemoveAll(folder))
			}
		})
	}

	wg.Wait()
	fmt.Printf("%d cases, %d differ, %s\n", len(cases), differs.Load(), time.Since(start).Round(time.Second))

	if differs.Load() > 0 {
		os.Exit(1)
	}
}
