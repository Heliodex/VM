// Command p10 compiles and runs L3 and L2 program files on Prototype 10, whose machine is Prototype 9's.
//
//	p10 [-root dir] file.l2          runs the file's tests
//	p10 [-root dir] file.l2 input    runs the program on the input, an L2 expression, and prints the result
//	p10 [-root dir] -stdin file.l2   runs it on the standard input, as a Str, and writes a Str result as it is
//
// A .l3 file (../../../l3/SPEC.md) takes the same forms; its input is the text itself, and its main is Str -> Str. Its tests are those of every file it is made of, but the standard library's, and what a file's gave is kept until the file or one it uses changes.
//
// Imports are read under the root, which is the file's folder unless -root says otherwise. Compiled files are kept in the user's cache folder, under p10; -nocache turns that off.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	fast "proto10/fast"
	"strings"
)

// build may be set with -ldflags; the tests use it to make another binary.
var build string

func fail(err error) {
	fmt.Fprintln(os.Stderr, "p10:", err)
	os.Exit(1)
}

// userCache is where compiled files are kept, or nil for nowhere.
func userCache(off bool) *fast.Cache {
	dir, err := os.UserCacheDir()
	if err != nil || off {
		return nil
	}

	return &fast.Cache{
		Dir: filepath.Join(dir, "p10"),
	}
}

// outcome is a run of the program as text: the value, or why there is none.
func outcome(c *fast.Compiled, o fast.Outcome) string {
	switch o.Status {
	case "value":
		return c.Format(o.Value)
	case "error":
		return "error: " + o.Message
	}

	return o.Status
}

// printAt says which functions a run that stopped was in, with the line of its source that each is written on.
func printAt(load fast.Loader, at []*fast.Def) {
	for _, def := range at {
		text, ok := load(def.File)
		if lines := strings.Split(text, "\n"); ok && def.Line <= len(lines) {
			fmt.Printf("  in %s line %d: %s\n", def.File, def.Line, strings.TrimSpace(lines[def.Line-1]))
		}
	}
}

func main() {
	root := flag.String("root", "", "the folder imports are read under (default: the file's)")
	noCache := flag.Bool("nocache", false, "compile every file and run every test, and keep nothing")
	stdin := flag.Bool("stdin", false, "run the program on the standard input, as a Str")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: p10 [-root dir] [-nocache] file.l2 [input]\n       p10 [-root dir] [-nocache] -stdin file.l2")
	}

	flag.Parse()

	if flag.NArg() < 1 || flag.NArg() > 2 || *stdin && flag.NArg() != 1 {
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

	if strings.HasSuffix(name, ".l3") {
		runL3(*root, filepath.ToSlash(name), flag.Args()[1:], *stdin, userCache(*noCache))
		return
	}

	stages, err := fast.SeedStages()
	if err != nil {
		fail(err)
	}

	load := fast.FileLoader(*root)
	compiler := fast.NewCompiler(stages, load)
	compiler.Cache = userCache(*noCache)

	c, err := compiler.Compile(filepath.ToSlash(name))
	if err != nil {
		fail(err)
	}

	if *stdin || flag.NArg() == 2 {
		var input fast.Value

		if *stdin {
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				fail(err)
			}

			if input, err = fast.StringValue(data); err != nil {
				fail(fmt.Errorf("the standard input: %w", err))
			}
		} else if input, err = c.Eval(flag.Arg(1)); err != nil {
			fail(fmt.Errorf("the input: %w", err))
		}

		// The check walks the whole input, so it is run once at most: not at all on the standard input of a program that takes a Str, which is one as it was read.
		program := c.Program

		switch {
		case *stdin && c.TakesStr():
			program = c.Unchecked
		case c.InputCheck != nil:
			o := fast.Run(c.InputCheck, input, fast.Unlimited)

			// An input the program refuses gives Err of why, which is not of the program's result type.
			if con, ok := o.Value.(*fast.Con); ok && con.Tag == 1 {
				fmt.Println("the input is refused:", fast.FormatValue(con.Payload))
				os.Exit(1)
			} else if ok {
				program = c.Unchecked
			}
		}

		o := fast.Run(program, input, fast.Unlimited)

		// With -stdin a Str, or the Str of an Ok, is written as it is, and an Err goes to the standard error.
		text, isText, failed := "", false, false

		if *stdin && o.Status == "value" {
			text, isText, failed = c.Text(o.Value)
		}

		switch {
		case failed:
			fmt.Fprintln(os.Stderr, "p10: the program failed:", text)
			os.Exit(1)
		case isText:
			os.Stdout.WriteString(text)
		default:
			fmt.Println(outcome(c, o))
		}

		if o.Status != "value" {
			printAt(load, o.At)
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

		// Every test runs with its own fuel, so that a program that does not end does.
		o := fast.Run(c.Program, input, test.Fuel)
		if o.Status == "out_of_fuel" && test.Outcome != "out_of_fuel" {
			report("still running after its fuel of %d steps: it may not end", test.Fuel)
			printAt(load, o.At)

			continue
		}

		if test.Outcome != "value" {
			if fast.TestStatus(o) != test.Outcome {
				report("%s, the test expects %s", outcome(c, o), test.Outcome)
				printAt(load, o.At)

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

		if o.Status != "value" || fast.FormatValue(o.Value) != fast.FormatValue(want) {
			report("%s, the test expects %s", outcome(c, o), c.Format(want))
			printAt(load, o.At)

			continue
		}

		passed++
	}

	fmt.Printf("%d of %d tests pass\n", passed, len(file.Tests))

	if passed < len(file.Tests) {
		os.Exit(1)
	}
}
