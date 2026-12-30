package fast

import "testing"

// What a program run on a Str gives as text.
func TestStringResults(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
		isText, failed bool
	}{
		"Err of a Str": {"fn s\n\t(if (= s \"\") (Ok s) (Err \"no\"))", "no", true, true},
		"Ok of a Str": {"fn s\n\t(if (= s \"\") (Err \"empty\") (Ok s))", "hé\n", true, false},
		"a Str made from the input's code points": {"fn s\n\tmatch (head (chars s))\n\t\tErr _ -> \"\"\n\t\tOk c -> (str [c c])", "hh", true, false},
		"a number": {"fn s\n\t(@ s)", "", false, false},
		"a list of integers": {"fn s\n\t(chars s)", "", false, false},
		"numbers that are no code points": {"fn s\n\t(str [-1])", "", false, false},
		"the input itself": {"fn s\n\ts", "hé\n", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			compiled, err := NewCompiler(testStages(t), func(string) (string, bool) {
				return source("", c.program), true
			}).Compile("main.l2")
			if err != nil {
				t.Fatal(err)
			}

			input, err := StringValue([]byte("hé\n"))
			if err != nil {
				t.Fatal(err)
			}

			out := Run(compiled.Program, input, Unlimited)

			if s, isText, failed := compiled.Text(out.Value); isText != c.isText || failed != c.failed || isText && s != c.want {
				t.Fatalf("%s %q %v %v", out.Status, s, isText, failed)
			}
		})
	}

	if _, err := StringValue({0xff}); err == nil {
		t.Fatal("bad UTF-8 is read")
	}
}

// A program that takes a Str is run on the standard input without the input check, which walks all of it, and gives the same.
func TestUncheckedStr(t *testing.T) {
	t.Parallel()

	compiled, err := NewCompiler(testStages(t), func(string) (string, bool) {
		return source("", "fn s\n\t(= s \"\")"), true
	}).Compile("main.l2")
	if err != nil {
		t.Fatal(err)
	}

	input, err := StringValue([]byte("some text"))
	if err != nil {
		t.Fatal(err)
	}

	checked, unchecked := Run(compiled.Program, input, Unlimited), Run(compiled.Unchecked, input, Unlimited)
	if !compiled.TakesStr() || checked.Value != unchecked.Value || unchecked.Steps >= checked.Steps {
		t.Fatal(compiled.TakesStr(), checked, unchecked)
	}
}
