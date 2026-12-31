package fast

import (
	"strings"
	"testing"
)

// compileFiles compiles main.l2 of the files.
func compileFiles(tb testing.TB, files map[string]string) (*Compiled, error) {
	tb.Helper()

	return NewCompiler(testStages(tb), func(path string) (string, bool) {
		s, ok := files[path]

		return s, ok
	}).Compile("main.l2")
}

// What is not in the input's type is not refused: an imported file's value, a type's unused parameter, and types nested as written.
func TestInputTypeAccepted(t *testing.T) {
	t.Parallel()

	for name, files := range map[string]map[string]string{
		"an imported function": {
			"f.l2": source("", "fn (g x)\n\t(g x)"),
			"main.l2": source("apply = f.l2", "fn x\n\tapply\n\t\tfn y\n\t\t\ty\n\t\tx"),
		},
		"an unused parameter": {
			"main.l2": source("", "type P a = P Int\nfn p\n\tmatch p\n\t\tP n -> n"),
		},
		"a type nested in itself": {
			"main.l2": source("", "type B a = B a\nfn x\n\tmatch x\n\t\tB (B (B (B (B (B (B (B (B (B (B (B n))))))))))) -> (+ n 1)"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := compileFiles(t, files); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A program whose input cannot be checked is refused when it is compiled.
func TestInputTypeRefused(t *testing.T) {
	const function, growing = "holds a function", "holds ever larger types made with T"

	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a function": {
			program: "fn f\n\t(+ (f 1) 1)",
			want: "line 5, column 1: the input cannot be checked: its type (Int -> Int) " + function,
		},
		"a map's key": {
			program: "fn m\n\t(mapGet m (fn x\n\t\t(+ x 1)) 2)",
			want: function,
		},
		"a map's value": {
			program: "fn m\n\t((mapGet m 1 (fn x\n\t\tx)) 2)",
			want: function,
		},
		"deep in a recursive sum": {
			program: "type S =\n\t| N\n\t| M ⟨S (Map Int [Int -> Int])⟩\nfn s\n\tmatch s\n\t\tN -> 0\n\t\t_ -> 1",
			want: function,
		},
		"ever larger types": {
			program: "type T a =\n\t| L\n\t| N (T [a])\nfn x\n\tmatch x\n\t\tL -> 0\n\t\tN _ -> 1",
			want: growing,
		},
		"ever larger types in a map": {
			program: "type T a =\n\t| L\n\t| N (Map Int (T [a]))\nfn x\n\tmatch x\n\t\tL -> 0\n\t\tN _ -> 1",
			want: growing,
		},
		"in a list": {
			program: "fn l\n\tmatch l\n\t\tcons f _ -> (f 1)\n\t\t~ -> 0",
			want: function,
		},
		"in a pair": {
			program: "fn p\n\t((fst p) (snd p))",
			want: function,
		},
		"in a record": {
			program: "type R = R\n\tf: Int -> Int\nfn r\n\t((f r) 1)",
			want: function,
		},
		"in a sum": {
			program: "type S =\n\t| N\n\t| F (Int -> Int)\nfn s\n\tmatch s\n\t\tN -> 0\n\t\tF _ -> 1",
			want: "its type S " + function,
		},
		"two ways to grow": {
			program: "type T a =\n\t| L\n\t| N ⟨(T [a]) (T ⟨a a⟩)⟩\nfn x\n\tmatch x\n\t\tL -> 0\n\t\tN _ -> 1",
			want: growing,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := compileFiles(t, map[string]string{"main.l2": source("", c.program)}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
		})
	}
}

// A large map is walked in tail calls, so it does not nest the run.
func TestLargeMapInput(t *testing.T) {
	t.Parallel()

	compiled, err := compileFiles(t, map[string]string{"main.l2": source("", "fn m\n\t(+ (mapGet m 0 0) 1)")})
	if err != nil {
		t.Fatal(err)
	}

	var m *Map

	for i := range 500_000 {
		m = m.Put(Small(i), Small(i))
	}

	if out := Run(compiled.Program, m, Unlimited); out.Status != "value" || FormatValue(out.Value) != "1" {
		t.Fatal(out.Status, out.Message, FormatValue(out.Value))
	}
}

// Maps in the input are checked key by key and value by value.
func TestMapInputCheck(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program string
		good, bad []string
		message string
	}{
		"a recursive sum with maps": {
			program: "type T =\n\t| Leaf Int\n\t| Node (Map Int T)\nfn t\n\tmatch t\n\t\tLeaf n -> n\n\t\tNode _ -> 0",
			good: {"(Node (mapPut mapEmpty 1 (Node (mapPut mapEmpty 2 (Leaf 3)))))"},
			bad: {"(Node (mapPut mapEmpty 1 (Node (mapPut mapEmpty 2 3))))", `(Node (mapPut mapEmpty "a" (Leaf 1)))`},
			message: "expected T",
		},
		"a type variable is not checked": {
			program: "fn m\n\t(mapGet m 1 ~)",
			good: {"(mapPut mapEmpty 1 [1])", `(mapPut mapEmpty 1 ["a"])`},
			bad: {`(mapPut mapEmpty "a" ~)`, "(mapPut mapEmpty 1 5)"},
			message: "expected Map Int ([?1])",
		},
		"compound keys, maps in maps": {
			program: "fn m\n\t(+ (mapGet (mapGet m ⟨1 [2]⟩ mapEmpty) 3 0) 1)",
			good: {"(mapPut mapEmpty ⟨1 [2 3]⟩ (mapPut mapEmpty 3 4))"},
			bad: {
				"(mapPut mapEmpty ⟨1 2⟩ mapEmpty)",
				`(mapPut mapEmpty ⟨1 [2]⟩ (mapPut mapEmpty 3 "x"))`,
				"(mapPut mapEmpty ⟨1 [2]⟩ 5)",
			},
			message: "expected Map (⟨Int [Int]⟩) (Map Int Int)",
		},
		"keys and values": {
			program: "fn m\n\t(+ (mapGet m \"a\" 0) 1)",
			good: {"mapEmpty", `(mapPut mapEmpty "a" 1)`},
			bad: {
				"(mapPut mapEmpty 1 1)",
				`(mapPut mapEmpty "a" "b")`,
				`(mapPut (mapPut mapEmpty "a" 1) "b" ~)`,
				"[1]",
			},
			message: "expected Map Str Int",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			compiled, err := compileFiles(t, map[string]string{"main.l2": source("", c.program)})
			if err != nil {
				t.Fatal(err)
			}

			check := func(text string, refused bool) {
				input, err := compiled.Eval(text)
				if err != nil {
					t.Fatal(text, err)
				}

				out := Run(compiled.InputCheck, input, Unlimited)

				if con, ok := out.Value.(*Con); !ok || con.Tag == 1 != refused {
					t.Errorf("%s: %s %q %s, refused should be %v", text, out.Status, out.Message, FormatValue(out.Value), refused)
				} else if got := FormatValue(con.Payload); refused && got != `"`+c.message+`"` {
					t.Errorf("%s: %s, want %q", text, got, c.message)
				}
			}

			for _, text := range c.good {
				check(text, false)
			}

			for _, text := range c.bad {
				check(text, true)
			}
		})
	}
}
