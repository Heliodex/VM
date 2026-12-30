package fast

import (
	"strings"
	"testing"
)

// compileFiles compiles main.l2 of the files.
func compileFiles(t testing.TB, files map[string]string) (*Compiled, error) {
	t.Helper()

	return NewCompiler(testStages(t), func(path string) (string, bool) {
		s, ok := files[path]

		return s, ok
	}).Compile("main.l2")
}

// Maps in the input are checked key by key and value by value.
func TestMapInputCheck(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program string
		good []string
		bad []string
		message string
	}{
		"keys and values": {
			"fn m\n\t(+ (mapGet m \"a\" 0) 1)",
			{"mapEmpty", "(mapPut mapEmpty \"a\" 1)"},
			{"(mapPut mapEmpty 1 1)", "(mapPut mapEmpty \"a\" \"b\")", "(mapPut (mapPut mapEmpty \"a\" 1) \"b\" ~)", "[1]"},
			"expected Map Str Int",
		},
		"compound keys, maps in maps": {
			"fn m\n\t(+ (mapGet (mapGet m ⟨1 [2]⟩ mapEmpty) 3 0) 1)",
			{"(mapPut mapEmpty ⟨1 [2 3]⟩ (mapPut mapEmpty 3 4))"},
			{"(mapPut mapEmpty ⟨1 2⟩ mapEmpty)", "(mapPut mapEmpty ⟨1 [2]⟩ (mapPut mapEmpty 3 \"x\"))", "(mapPut mapEmpty ⟨1 [2]⟩ 5)"},
			"expected Map (⟨Int [Int]⟩) (Map Int Int)",
		},
		"a recursive sum with maps": {
			"type T =\n\t| Leaf Int\n\t| Node (Map Int T)\nfn t\n\tmatch t\n\t\tLeaf n -> n\n\t\tNode _ -> 0",
			{"(Node (mapPut mapEmpty 1 (Node (mapPut mapEmpty 2 (Leaf 3)))))"},
			{"(Node (mapPut mapEmpty 1 (Node (mapPut mapEmpty 2 3))))", "(Node (mapPut mapEmpty \"a\" (Leaf 1)))"},
			"expected T",
		},
		"a type variable is not checked": {
			"fn m\n\t(mapGet m 1 ~)",
			{"(mapPut mapEmpty 1 [1])", "(mapPut mapEmpty 1 [\"a\"])"},
			{"(mapPut mapEmpty \"a\" ~)", "(mapPut mapEmpty 1 5)"},
			"expected Map Int ([?1])",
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
				con, ok := out.Value.(*Con)

				if !ok || (con.Tag == 1) != refused {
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

// A large map is walked in tail calls, so it does not nest the run.
func TestLargeMapInput(t *testing.T) {
	t.Parallel()

	compiled, err := compileFiles(t, map[string]string{"main.l2": source("", "fn m\n\t(+ (mapGet m 0 0) 1)")})
	if err != nil {
		t.Fatal(err)
	}

	var m *Map

	for i := range 500000 {
		m = m.Put(Small(i), Small(i))
	}

	if out := Run(compiled.Program, m, Unlimited); out.Status != "value" || FormatValue(out.Value) != "1" {
		t.Fatal(out.Status, out.Message, FormatValue(out.Value))
	}
}

// A program whose input cannot be checked is refused when it is compiled.
func TestInputTypeRefused(t *testing.T) {
	t.Parallel()

	const function, growing = "holds a function", "holds ever larger types made with T"

	for name, c := range map[string]struct {
		program, want string
	}{
		"a function": {"fn f\n\t(+ (f 1) 1)", "line 5, column 1: the input cannot be checked: its type (Int -> Int) " + function},
		"in a pair": {"fn p\n\t((fst p) (snd p))", function},
		"in a list": {"fn l\n\tmatch l\n\t\tcons f _ -> (f 1)\n\t\t~ -> 0", function},
		"a map's value": {"fn m\n\t((mapGet m 1 (fn x\n\t\tx)) 2)", function},
		"a map's key": {"fn m\n\t(mapGet m (fn x\n\t\t(+ x 1)) 2)", function},
		"in a sum": {"type S =\n\t| N\n\t| F (Int -> Int)\nfn s\n\tmatch s\n\t\tN -> 0\n\t\tF _ -> 1", "its type S " + function},
		"in a record": {"type R = R\n\tf: Int -> Int\nfn r\n\t((f r) 1)", function},
		"deep in a recursive sum": {"type S =\n\t| N\n\t| M ⟨S (Map Int [Int -> Int])⟩\nfn s\n\tmatch s\n\t\tN -> 0\n\t\t_ -> 1", function},
		"ever larger types": {"type T a =\n\t| L\n\t| N (T [a])\nfn x\n\tmatch x\n\t\tL -> 0\n\t\tN _ -> 1", growing},
		"ever larger types in a map": {"type T a =\n\t| L\n\t| N (Map Int (T [a]))\nfn x\n\tmatch x\n\t\tL -> 0\n\t\tN _ -> 1", growing},
		"two ways to grow": {"type T a =\n\t| L\n\t| N ⟨(T [a]) (T ⟨a a⟩)⟩\nfn x\n\tmatch x\n\t\tL -> 0\n\t\tN _ -> 1", growing},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := compileFiles(t, map[string]string{"main.l2": source("", c.program)})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
		})
	}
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
