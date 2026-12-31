package fast

import (
	"strings"
	"testing"
)

func compileMain(t *testing.T, imports, program string) (*Compiled, error) {
	t.Helper()

	return NewCompiler(testStages(t), func(path string) (string, bool) {
		if path == "main.l2" {
			return source(imports, program), true
		}

		return source("", "1"), true
	}).Compile("main.l2")
}

func TestBlockFormAsArgument(t *testing.T) {
	t.Parallel()

	for _, form := range []string{"match n\n\t\t\t_ -> 1", "cond\n\t\t\t_ -> 1", "with n\n\t\t\tx = 1"} {
		if _, err := compileMain(t, "", "let f = fn a\n\ta\nfn n\n\tf\n\t\t"+form); err == nil || !strings.Contains(err.Error(), "cannot be an argument: bind it with let first") {
			t.Error(err)
		}
	}
}

func TestImportOfUnbindableName(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"Lib": "Lib is a constructor, and cannot be bound",
		"head": "head is a primitive, and cannot be bound",
		"with": "with cannot be bound",
	} {
		if _, err := compileMain(t, name+" = lib.l2", "fn n\n\tn"); err == nil || !strings.Contains(err.Error(), want) {
			t.Error(name, err)
		}
	}
}

func runMain(t *testing.T, program string) (*Compiled, Outcome) {
	t.Helper()

	c, err := compileMain(t, "", program)
	if err != nil {
		t.Fatal(err)
	}

	return c, Run(c.Program, Small(1), 1_000)
}

// A let, a block binding and a record field take the names a parameter takes.
func TestNamesOfBindings(t *testing.T) {
	const program = "type P = P\n\tf-g: Int\nfn x!\n\tlet a-b = x!\n\tlet\n\t\tc' = a-b\n\tlet p = P\n\t\tf-g = c'\n\t(f-g p)"

	t.Parallel()

	if _, o := runMain(t, program); o.Status != "value" || o.Value != Small(1) {
		t.Fatal(o.Status, o.Message, o.Value)
	}
}

// not_data is the outcome of a run whose value holds a function.
func TestNotData(t *testing.T) {
	t.Parallel()

	for program, want := range map[string]string{
		"fn n\n\tfn m\n\t\tm": "not_data",
		"fn n\n\tlet f = fn m\n\t\tm\n\t[f]": "not_data",
		"fn n\n\tn": "value",
	} {
		if _, o := runMain(t, program); TestStatus(o) != want {
			t.Errorf("%q: %s, not %s: %s", program, TestStatus(o), want, o.Message)
		}
	}
}

// A printed Str is a literal that reads back as it.
func TestPrintedStrReadsBack(t *testing.T) {
	const want string = "\"a\\r\\05\\\"\\\\\\n\\t\x01\x1b\""

	t.Parallel()

	c, o := runMain(t, "fn n\n\t(str [97 13 0 53 34 92 10 9 1 27])")
	printed := c.Format(o.Value)

	if printed != want {
		t.Fatalf("%q, not %q", printed, want)
	}

	back, err := c.Eval(printed)
	if err != nil {
		t.Fatal(err)
	}

	if same, msg := deepEqual(o.Value, back); !same {
		t.Fatal(c.Format(back), msg)
	}
}
