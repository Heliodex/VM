package fast

import (
	"strings"
	"testing"
)

// A let whose left side is a pattern that every value matches.
func TestLetPatterns(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a pair":           {"fn x\n\tlet ⟨a b⟩ = ⟨x 2⟩\n\t(+ (* a 10) b)", "12"},
		"nested":           {"fn x\n\tlet ⟨⟨a _⟩ b c⟩ = ⟨⟨x 2⟩ 3 4⟩\n\t[a b c]", "[1 3 4]"},
		"a wildcard":       {"fn x\n\tlet _ = 5\n\tx", "1"},
		"parentheses":      {"fn x\n\tlet (⟨a _⟩) = ⟨x 2⟩\n\ta", "1"},
		"value below":      {"fn x\n\tlet same = fn p\n\t\tp\n\tlet ⟨a b⟩ =\n\t\tsame\n\t\t\t⟨x 2⟩\n\t[a b]", "[1 2]"},
		"one constructor":  {"fn x\n\tlet Wrap v = (Wrap x)\n\tv", "1"},
		"a refutable one":  {"fn x\n\tlet (Some v) = (Some x)\n\tv", ""},
		"early return":     {"fn x\n\tlet ⟨q r⟩ = (Ok ⟨x 2⟩)?\n\t(Ok [q r])", "Ok [1 2]"},
		"the error":        {"fn x\n\tlet ⟨q _⟩ = (Err \"no\")?\n\t(Ok q)", `Err "no"`},
		"in a block":       {"fn x\n\tlet\n\t\t⟨a b⟩ = ⟨x 2⟩\n\t\t_ = a\n\t\tc = (+ a b)\n\t[a b c]", "[1 2 3]"},
		"a later one sees": {"fn x\n\tlet ⟨a b⟩ = ⟨x 2⟩\n\tlet ⟨a c⟩ = ⟨b a⟩\n\t[a b c]", "[2 2 1]"},
		"in an arm":        {"fn x\n\tmatch x\n\t\t_ ->\n\t\t\tlet ⟨a _⟩ = ⟨x 2⟩\n\t\t\ta", "1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			src := source("", "type W = Wrap Int\ntype O = None | Some Int\n"+c.program)

			compiled, err := NewCompiler(testStages(t), func(string) (string, bool) { return src, true }).Compile("main.l2")
			if c.want == "" {
				if err == nil || !strings.Contains(err.Error(), "does not cover None: use match") {
					t.Fatal(err)
				}

				return
			}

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

func TestLetPatternErrors(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a list":          {"fn x\n\tlet (cons a _) = [x]\n\ta", "column 7: let needs a pattern that every value matches, but this one does not cover ~: use match"},
		"the empty list":  {"fn x\n\tlet ~ = [x]\n\tx", "does not cover cons: use match"},
		"a part":          {"fn x\n\tlet ⟨a (Some b)⟩ = ⟨x (Some x)⟩\n\ta", "does not cover ⟨_ None⟩: use match"},
		"the wrong type":  {"fn x\n\tlet ⟨a b⟩ = [x]\n\ta", "⟨…⟩ is a pair pattern, but the value it is matched against is list"},
		"a name twice":    {"fn x\n\tlet ⟨a a⟩ = ⟨x x⟩\n\ta", "a is named twice in the pattern"},
		"a primitive":     {"fn x\n\tlet ⟨fst a⟩ = ⟨x x⟩\n\ta", "fst is a primitive, and cannot be bound"},
		"letrec":          {"fn x\n\tletrec ⟨a b⟩ = ⟨x x⟩\n\ta", "letrec binds a name, not a pattern"},
		"a letrec block":  {"fn x\n\tletrec\n\t\t⟨a b⟩ = ⟨x x⟩\n\ta", "letrec binds names, not patterns"},
		"no generalizing": {"fn x\n\tlet ⟨f _⟩ = ⟨(fn y\n\t\ty) 0⟩\n\t⟨(f 1) (f \"a\")⟩", "expected"},
		"an unbound name": {"fn x\n\tlet ⟨a b⟩ = ⟨x x⟩\n\tc", "c is not bound"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := build(t, map[string]string{"main.l2": source("", "type O = None | Some Int\n"+c.program)})
			if err == nil {
				t.Fatal("compiled")
			}

			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%q, want %q in it", err, c.want)
			}
		})
	}
}
