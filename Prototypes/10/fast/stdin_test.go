package fast

import "testing"

// What a program run on a Str gives as text.
func TestStringResults(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
		isText, failed bool
	}{
		"Err of a Str": {
			program: "fn s\n\t(if (= s \"\") (Ok s) (Err \"no\"))",
			want: "no",
			isText: true,
			failed: true,
		},
		"Ok of a Str": {
			program: "fn s\n\t(if (= s \"\") (Err \"empty\") (Ok s))",
			want: "hé\n",
			isText: true,
			failed: false,
		},
		"a Str made from the input's code points": {
			program: "fn s\n\tmatch (head (chars s))\n\t\tErr _ -> \"\"\n\t\tOk c -> (str [c c])",
			want: "hh",
			isText: true,
			failed: false,
		},
		"a list of integers": {
			program: "fn s\n\t(chars s)",
			want: "",
			isText: false,
			failed: false,
		},
		"a number": {
			program: "fn s\n\t(@ s)",
			want: "",
			isText: false,
			failed: false,
		},
		"numbers that are no code points": {
			program: "fn s\n\t(str [-1])",
			want: "",
			isText: false,
			failed: false,
		},
		"the input itself": {
			program: "fn s\n\ts",
			want: "hé\n",
			isText: true,
			failed: false,
		},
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

	if checked, unchecked := Run(compiled.Program, input, Unlimited), Run(compiled.Unchecked, input, Unlimited); !compiled.TakesStr() || checked.Value != unchecked.Value || unchecked.Steps >= checked.Steps {
		t.Fatal(compiled.TakesStr(), checked, unchecked)
	}
}
