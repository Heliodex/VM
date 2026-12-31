package fast

import "testing"

func TestFormat(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a list of constructors": {
			program: "fn x\n\t[(Ok x) (Err \"no\")]",
			want: `[(Ok 1) (Err "no")]`,
		},
		"a list of numbers that are letters": {
			program: "fn x\n\t[72 105]",
			want: "[72 105]",
		},
		"a list of small numbers": {
			program: "fn x\n\t[x 2 3]",
			want: "[1 2 3]",
		},
		"a list of strings": {
			program: "fn x\n\t[\"a\" (str [(+ 98 (- x 1))])]",
			want: `["a" "b"]`,
		},
		"a map": {
			program: "fn x\n\t(mapPut mapEmpty 7 (Ok x))",
			want: "{7: Ok 1}",
		},
		"a map with string keys": {
			program: "fn x\n\t(mapPut (mapPut mapEmpty \"b\" x) \"a\" 2)",
			want: `{"a": 2, "b": 1}`,
		},
		"a pair": {
			program: "fn x\n\t⟨x \"hi\"⟩",
			want: `⟨1 "hi"⟩`,
		},
		"a record": {
			program: "type R = R\n\tone: Int\n\ttwo: Str\nfn x\n\tR\n\t\tone = x\n\t\ttwo = \"ab\"",
			want: `R {one = 1, two = "ab"}`,
		},
		"a string": {
			program: "fn x\n\t(Ok \"a \\\"b\\\"\\n\")",
			want: `Ok "a \"b\"\n"`,
		},
		"a string of no code points": {
			program: "fn x\n\t(str [(- 0 x)])",
			want: "(str [-1])",
		},
		"an empty list": {
			program: "fn x\n\t(if x ~ [x])",
			want: "~",
		},
		"constructors of a sum": {
			program: "type Tree a =\n\t| Leaf\n\t| Node ⟨(Tree a) a⟩\nfn x\n\t(Node ⟨(Node ⟨Leaf x⟩) 2⟩)",
			want: "Node ⟨(Node ⟨Leaf 1⟩) 2⟩",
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
