package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"proto11/fast"
)

// An L3 program file: with no input the tests of its files are run, but the standard library's; with one, or with -stdin, its main is run on the text.
func runL3(root, name string, args []string, stdin bool, limit time.Duration, cache *fast.Cache) {
	// Without knowing which compiler this is, nothing kept can be trusted.
	var id []byte

	if cache != nil {
		var err error
		if id, err = fast.CompilerID(); err != nil {
			cache = nil
		}
	}

	load := fast.FileLoader(root)

	c, err := fast.CompileCached(cache, id, load, name)
	if err != nil {
		fail(err)
	}

	c.Limit = limit
	// source is a line of a file, trimmed, or "" when there is none: the file may have changed since it was compiled.
	source := func(file string, line int) string {
		text, _ := load(file)
		if lines := strings.Split(text, "\n"); line > 0 && line <= len(lines) {
			return strings.TrimSpace(lines[line-1])
		}

		return ""
	}
	// compared writes the comparison of a failed test on the line of this number. Its source is shown too where it is not all on that line, with a mark under its operator.
	compared := func(file string, line int, c *fast.Compared) {
		if c.Line != line || !c.Alone {
			text, _ := load(file)
			if lines := strings.Split(text, "\n"); c.Line > 0 && c.Line <= len(lines) {
				written := strings.TrimRight(lines[c.Line-1], "\r")
				trimmed := strings.TrimLeft(written, "\t ")
				head := fmt.Sprintf("    line %d: ", c.Line)
				fmt.Println(head + trimmed)

				if at := len(head) + c.Column - 1 - (len(written) - len(trimmed)); at >= len(head) {
					fmt.Println(strings.Repeat(" ", at) + "^")
				}
			}
		}

		for i, name := range c.Names {
			fmt.Printf("    %-8s%s\n", name+":", c.Values[i])
		}

		if c.Differ > 0 {
			fmt.Printf("    (they differ from character %d)\n", c.Differ)
		}
	}
	places := func(at []fast.Place) {
		for _, p := range at {
			if text := source(p.File, p.Line); text != "" {
				fmt.Fprintf(os.Stderr, "  in %s line %d: %s\n", p.File, p.Line, text)
			} else if p.Line > 0 {
				fmt.Fprintf(os.Stderr, "  in %s line %d\n", p.File, p.Line)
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

		o, err := c.Main(input)
		if err != nil {
			fail(err)
		}

		if o.Status != "value" {
			fmt.Fprintln(os.Stderr, "p11:", o.Status, o.Message)

			places(c.Places(o))
			os.Exit(1)
		}

		text, failed := fast.Output(o.Value)
		if failed {
			fmt.Fprintln(os.Stderr, "p11: the program failed:", text)
			os.Exit(1)
		}

		os.Stdout.WriteString(text)

		return
	}

	var total, passed int

	for _, report := range c.RunTests() {
		total += report.Total
		passed += report.Total - len(report.Failures)
		for _, f := range report.Failures {
			why := "is False"

			switch f.Status {
			case "timeout":
				why = "timed out: " + f.Message
			case "value":
			default:
				why = "stopped: " + f.Status + " " + f.Message
			}

			if f.Values != "" {
				why = "failed for " + f.Values + ": it " + why
			}

			fmt.Printf("%s line %d: the test %s: %s\n", report.File, f.Line, why, source(report.File, f.Line))
			if f.Compared != nil {
				compared(report.File, f.Line, f.Compared)
			}

			places(f.At)
		}
	}

	fmt.Printf("%d of %d tests pass\n", passed, total)

	if passed < total {
		os.Exit(1)
	}
}
