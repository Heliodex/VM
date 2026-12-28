package fast

import "testing"

// Str (SPEC.md "Str"): literals, chars and str, = and map keys, the error payloads, and the run-time tests of a check and of the input.
func TestStr(t *testing.T) {
	for name, c := range map[string]struct {
		program, want string
	}{
		"chars": {"fn x\n\t(chars \"hi\")", "[104 105]"},
		"str": {"fn x\n\t(str [104 105])", `"hi"`},
		"chars and str as values": {"fn x\n\tlet f = chars\n\tlet g = str\n\t(g (f \"hi\"))", `"hi"`},
		"a binding shadows them": {"fn x\n\tlet str = 1\n\tlet chars = fn n\n\t\t(+ n str)\n\t(chars x)", "2"},
		"equal": {"fn x\n\t⟨(= \"a\" (str [97])) (= \"a\" \"b\")⟩", "⟨1 0⟩"},
		"a map key": {"fn x\n\t(mapGet (mapPut mapEmpty \"a\" x) (str [97]) 0)", "1"},
		"error payloads": {"fn x\n\t[(/ x 0) (% x 0)]", `[(Err "division by zero") (Err "remainder by zero")]`},
		"of head and tail": {"fn x\n\t⟨(head ~) (tail ~)⟩", `⟨(Err "head of an empty list") (Err "tail of an empty list")⟩`},
		"a check that passes": {"fn x\n\tlet r = (check (untyped \"a\"))\n\tmatch r\n\t\tOk s -> (chars s)\n\t\tErr e -> (chars e)", "[97]"},
		"a check that refuses a list": {"fn x\n\tlet r = (check (untyped [97]))\n\tmatch r\n\t\tOk s -> (str (chars s))\n\t\tErr e -> e", `"expected Str"`},
	} {
		t.Run(name, func(t *testing.T) {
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
		pipeList([]Value{Small(97)}): `"expected Str"`,
		strOf(pipeList([]Value{NIL})): `"expected Str"`,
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
