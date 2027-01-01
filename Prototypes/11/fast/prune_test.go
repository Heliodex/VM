package fast

import (
	"strings"
	"testing"
)

// Each file of the library compiled by itself is checked whole, so nothing in it is unused but what a program that uses it leaves out.
func TestLibraryNothingUnused(t *testing.T) {
	t.Parallel()

	found, err := stdFiles.ReadDir("std")
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range found {
		if _, err := compileL3(t, files(nil), f.Name()); err != nil {
			t.Error(err)
		}
	}
}

// A definition of the library that a program does not reach is left out of it: using one function of a file costs the same as a file of that function alone. What is reached stays, through other files too.
func TestLibraryPruned(t *testing.T) {
	t.Parallel()

	defs := func(body string) int {
		t.Helper()

		c, err := compileL3(t, files(map[string]string{"a.l3": body}), "a.l3")
		if err != nil {
			t.Fatal(err)
		}

		return len(c.Program.Defs)
	}
	without := defs("use io\npub main : Str -> io.Step\nmain _ = io.filter (\\s -> s)\n")
	using := func(use, body string) int {
		return defs("use io\n" + use + "pub main : Str -> io.Step\nmain _ = io.filter (\\s -> " + body + ")\n")
	}
	lines := using("use str\n", "str.join \"\" (str.lines s)")
	one := using("use list\nuse str\n", "str.show_int (list.length [s])")

	// str has some forty definitions, and list more than thirty.
	if lines-without > 30 || one-without > 20 {
		t.Errorf("%d and %d definitions more than the %d of a program with no library", lines-without, one-without, without)
	}

	for _, source := range []string{
		"use str\ntest str.find \"b\" \"abc\" == Some (\"a\", \"c\")\n",
		"use io\nuse list\nuse str\npub main : Str -> io.Step\nmain _ = io.filter (\\s -> str.join \"\" (list.reverse (str.split \",\" s)))\n",
	} {
		c, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
		if err != nil {
			t.Fatal(err)
		}

		for i, test := range c.Tests {
			if o, _, _ := c.RunTest(i); !Passed(o) {
				t.Errorf("line %d: %s %s", test.Line, o.Status, o.Message)
			}
		}

		if c.HasMain {
			o, text, _, err := c.onText("a,b", nil)
			if err != nil || !strings.EqualFold(text, "ba") {
				t.Error(err, o.Status, o.Message)
			}
		}
	}

	// A private name of the library is refused as one that is there, not as one that is not.
	_, err := compileL3(t, files(map[string]string{"a.l3": "use str\npub x : Int\nx = str.counted \"\" 0 0 0\n"}), "a.l3")
	if err == nil || strings.Contains(err.Error(), "counted is not defined") {
		t.Error(err)
	}
}
