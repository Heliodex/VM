// Command p9 compiles and runs L2 program files on Prototype 9.
//
//	p9 [-root dir] file.l2          runs the file's tests
//	p9 [-root dir] file.l2 input    runs the program on the input, an L2 expression, and prints the result
//
// Imports are read under the root, which is the file's folder unless -root says otherwise. Compiled files are kept in the user's cache folder, under p9; -nocache turns that off.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	fast "proto9fast"
	"strings"
)

func fail(err error) {
	fmt.Fprintln(os.Stderr, "p9:", err)
	os.Exit(1)
}

// outcome is a run as text: the value, or why there is none.
func outcome(o fast.Outcome) string {
	switch o.Status {
	case "value":
		return fast.FormatValue(o.Value)
	case "error":
		return "error: " + o.Message
	}

	return o.Status
}

func main() {
	root := flag.String("root", "", "the folder imports are read under (default: the file's)")
	noCache := flag.Bool("nocache", false, "compile every file, and keep nothing")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: p9 [-root dir] [-nocache] file.l2 [input]")
	}

	flag.Parse()

	if flag.NArg() < 1 || flag.NArg() > 2 {
		flag.Usage()
		os.Exit(2)
	}

	path := flag.Arg(0)

	if *root == "" {
		*root = filepath.Dir(path)
	}

	name, err := filepath.Rel(*root, path)
	if err != nil || strings.HasPrefix(name, "..") {
		fail(fmt.Errorf("%s is not under the root %s", path, *root))
	}

	stages, err := fast.SeedStages()
	if err != nil {
		fail(err)
	}

	load := fast.FileLoader(*root)
	compiler := fast.NewCompiler(stages, load)

	if dir, err := os.UserCacheDir(); err == nil && !*noCache {
		compiler.Cache = {
			Dir: filepath.Join(dir, "p9"),
		}
	}

	c, err := compiler.Compile(filepath.ToSlash(name))
	if err != nil {
		fail(err)
	}

	if flag.NArg() == 2 {
		input, err := c.Eval(flag.Arg(1))
		if err != nil {
			fail(fmt.Errorf("the input: %w", err))
		}

		o := fast.Run(c.Program, input, fast.Unlimited)

		fmt.Println(outcome(o))

		if o.Status != "value" {
			os.Exit(1)
		}

		return
	}

	text, _ := load(filepath.ToSlash(name))

	file, err := fast.ParseProgramFile(text)
	if err != nil {
		fail(err)
	}

	var passed int

	for _, test := range file.Tests {
		report := func(format string, args ...any) {
			fmt.Printf("line %d: "+format+"\n", append([]any{test.Line}, args...)...)
		}

		input, err := c.Eval(test.Input)
		if err != nil {
			report("the input %s: %v", test.Input, err)
			continue
		}

		// A test that expects no value runs with its own fuel, so that one that does not end does.
		if test.Outcome != "value" {
			if o := fast.Run(c.Program, input, test.Fuel); o.Status != test.Outcome {
				report("%s, the test expects %s", outcome(o), test.Outcome)
				continue
			}

			passed++

			continue
		}

		want, err := c.Eval(test.Output)
		if err != nil {
			report("the output %s: %v", test.Output, err)
			continue
		}

		o := fast.Run(c.Program, input, fast.Unlimited)

		if got := outcome(o); got != fast.FormatValue(want) {
			report("%s, the test expects %s", got, fast.FormatValue(want))
			continue
		}

		passed++
	}

	fmt.Printf("%d of %d tests pass\n", passed, len(file.Tests))

	if passed < len(file.Tests) {
		os.Exit(1)
	}
}
