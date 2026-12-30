package fast

import "testing"

func TestFormat(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a list of constructors": {"fn x\n\t[(Ok x) (Err \"no\")]", `[(Ok 1) (Err "no")]`},
		"a list of small numbers": {"fn x\n\t[x 2 3]", "[1 2 3]"},
		"a list of numbers that are letters": {"fn x\n\t[72 105]", "[72 105]"},
		"a list of strings": {"fn x\n\t[\"a\" (str [(+ 98 (- x 1))])]", `["a" "b"]`},
		"a string of no code points": {"fn x\n\t(str [(- 0 x)])", "(str [-1])"},
		"a map": {"fn x\n\t(mapPut mapEmpty 7 (Ok x))", "{7: Ok 1}"},
		"a map with string keys": {"fn x\n\t(mapPut (mapPut mapEmpty \"b\" x) \"a\" 2)", `{"a": 2, "b": 1}`},
		"a pair": {"fn x\n\t⟨x \"hi\"⟩", `⟨1 "hi"⟩`},
		"a record": {
			"type R = R\n\tone: Int\n\ttwo: Str\nfn x\n\tR\n\t\tone = x\n\t\ttwo = \"ab\"",
			`R {one = 1, two = "ab"}`,
		},
		"a string": {"fn x\n\t(Ok \"a \\\"b\\\"\\n\")", `Ok "a \"b\"\n"`},
		"an empty list": {"fn x\n\t(if x ~ [x])", "~"},
		"constructors of a sum": {
			"type Tree a =\n\t| Leaf\n\t| Node ⟨(Tree a) a⟩\nfn x\n\t(Node ⟨(Node ⟨Leaf x⟩) 2⟩)",
			"Node ⟨(Node ⟨Leaf 1⟩) 2⟩",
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

			if got := compiled.Format(out.Value); got != c.want {
				t.Fatalf("%s %q, want %q", out.Status, got, c.want)
			}
		})
	}
}
