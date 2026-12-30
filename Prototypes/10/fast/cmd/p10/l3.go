package main

import (
	"fmt"
	"io"
	"os"
	fast "proto10/fast"
	"strings"
)

// An L3 program file: with no input its tests are run; with one, or with -stdin, its main is run on the text.
func runL3(root, name string, args []string, stdin bool, cache *fast.Cache) {
	// Without knowing which compiler this is, nothing kept can be trusted.
	var id []byte

	if cache != nil {
		var err error

		if id, err = fast.CompilerID(); err != nil {
			cache = nil
		}
	}

	load := fast.FileLoader(root)

	c, err := fast.CompileL3Cached(cache, id, load, name)
	if err != nil {
		fail(err)
	}

	places := func(o fast.Outcome) {
		for _, def := range o.At {
			file, line := c.Place(def)

			text, ok := load(file)
			if lines := strings.Split(text, "\n"); ok && line > 0 && line <= len(lines) {
				fmt.Fprintf(os.Stderr, "  in %s line %d: %s\n", file, line, strings.TrimSpace(lines[line-1]))
			} else if line > 0 {
				fmt.Fprintf(os.Stderr, "  in %s line %d\n", file, line)
			}
		}
	}

	if stdin || len(args) > 0 {
		var input []byte

		if stdin {
			if input, err = io.ReadAll(os.Stdin); err != nil {
				fail(err)
			}
		} else {
			input = []byte(args[0])
		}

		o, err := c.Main(input, fast.Unlimited)
		if err != nil {
			fail(err)
		}

		if o.Status != "value" {
			fmt.Fprintln(os.Stderr, "p10:", o.Status, o.Message)
			places(o)
			os.Exit(1)
		}

		text, failed := fast.L3Output(o.Value)
		if failed {
			fmt.Fprintln(os.Stderr, "p10: the program failed:", text)
			os.Exit(1)
		}

		os.Stdout.WriteString(text)

		return
	}

	text, _ := load(name)
	lines := strings.Split(text, "\n")
	passed := 0

	for i, test := range c.Tests {
		o, values := c.RunTest(i)

		if fast.Passed(o) {
			passed++
			continue
		}

		why := "is False"

		switch o.Status {
		case "out_of_fuel":
			why = "ran out of fuel: it may not end"
		case "value":
		default:
			why = "stopped: " + o.Status + " " + o.Message
		}

		if values != "" {
			why = "failed for " + values + ": it " + why
		}

		fmt.Printf("line %d: the test %s: %s\n", test.Line, why, strings.TrimSpace(lines[test.Line-1]))
		places(o)
	}

	fmt.Printf("%d of %d tests pass\n", passed, len(c.Tests))

	if passed < len(c.Tests) {
		os.Exit(1)
	}
}
