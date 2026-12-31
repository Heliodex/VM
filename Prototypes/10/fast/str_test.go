package fast

import "testing"

// check, untyped and Dyn are names like any other.
func TestOrdinaryNames(t *testing.T) {
	t.Parallel()

	compiled, err := NewCompiler(testStages(t), func(string) (string, bool) {
		return source("", "type Dyn = Dyn Int\nfn x\n\tlet check = fn n\n\t\t(+ n 1)\n\tlet untyped = (check x)\n\tmatch (Dyn untyped)\n\t\tDyn n -> n"), true
	}).Compile("main.l2")
	if err != nil {
		t.Fatal(err)
	}

	if out := Run(compiled.Program, Small(1), Unlimited); out.Status != "value" || FormatValue(out.Value) != "2" {
		t.Fatal(out.Status, out.Message, FormatValue(out.Value))
	}
}

// Str (SPEC.md "Str"): literals, chars and str, = and map keys, the error payloads, and the run-time test of the input.
func TestStr(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a binding shadows them": {
			program: "fn x\n\tlet str = 1\n\tlet chars = fn n\n\t\t(+ n str)\n\t(chars x)",
			want: "2",
		},
		"a map key": {
			program: "fn x\n\t(mapGet (mapPut mapEmpty \"a\" x) (str [97]) 0)",
			want: "1",
		},
		"chars": {
			program: "fn x\n\t(chars \"hi\")",
			want: "[104 105]",
		},
		"chars and str as values": {
			program: "fn x\n\tlet f = chars\n\tlet g = str\n\t(g (f \"hi\"))",
			want: `"hi"`,
		},
		"equal": {
			program: "fn x\n\t⟨(= \"a\" (str [97])) (= \"a\" \"b\")⟩",
			want: "⟨1 0⟩",
		},
		"error payloads": {
			program: "fn x\n\t[(/ x 0) (% x 0)]",
			want: `[(Err "division by zero") (Err "remainder by zero")]`,
		},
		"of head and tail": {
			program: "fn x\n\t⟨(head ~) (tail ~)⟩",
			want: `⟨(Err "head of an empty list") (Err "tail of an empty list")⟩`,
		},
		"str": {
			program: "fn x\n\t(str [104 105])",
			want: `"hi"`,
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

			out := Run(compiled.Program, Small(1), Unlimited)
			if out.Status != "value" {
				t.Fatal(out.Status, out.Message)
			}

			if got := compiled.Format(out.Value); got != c.want {
				t.Fatalf("%q, want %q", got, c.want)
			}
		})
	}
}

// A program whose input is a Str refuses a list, and a type cannot be declared with the name.
func TestStrInput(t *testing.T) {
	t.Parallel()

	compiled, err := NewCompiler(testStages(t), func(string) (string, bool) {
		return source("", "fn s\n\t(chars s)"), true
	}).Compile("main.l2")
	if err != nil {
		t.Fatal(err)
	}

	text, err := StringValue([]byte("a"))
	if err != nil {
		t.Fatal(err)
	}

	for input, want := range map[Value]string{
		text: "[97]",
		pipeList({Small(97)}): `"expected Str"`,
		strOf(pipeList({NIL})): `"expected Str"`,
	} {
		out := Run(compiled.Program, input, Unlimited)

		if con, ok := out.Value.(*Con); ok && con.Tag == 1 {
			out.Value = con.Payload
		}

		if got := FormatValue(out.Value); got != want {
			t.Errorf("%s %q, want %q", out.Status, got, want)
		}
	}

	if _, err := build(t, map[string]string{"main.l2": source("", "type Str =\n\t| S\nfn x\n\tx")}); err == nil {
		t.Error("a type named Str is declared")
	}
}
