package fast

import (
	"strings"
	"testing"
)

func TestLetPatternErrors(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a letrec block": {
			program: "fn x\n\tletrec\n\t\t⟨a b⟩ = ⟨x x⟩\n\ta",
			want: "letrec binds names, not patterns",
		},
		"a list": {
			program: "fn x\n\tlet (cons a _) = [x]\n\ta",
			want: "column 7: let needs a pattern that every value matches, but this one does not cover ~: use match",
		},
		"a name twice": {
			program: "fn x\n\tlet ⟨a a⟩ = ⟨x x⟩\n\ta",
			want: "a is named twice in the pattern",
		},
		"a part": {
			program: "fn x\n\tlet ⟨a (Some b)⟩ = ⟨x (Some x)⟩\n\ta",
			want: "does not cover ⟨_ None⟩: use match",
		},
		"a primitive": {
			program: "fn x\n\tlet ⟨fst a⟩ = ⟨x x⟩\n\ta",
			want: "fst is a primitive, and cannot be bound",
		},
		"an unbound name": {
			program: "fn x\n\tlet ⟨a b⟩ = ⟨x x⟩\n\tc",
			want: "c is not bound",
		},
		"letrec": {
			program: "fn x\n\tletrec ⟨a b⟩ = ⟨x x⟩\n\ta",
			want: "letrec binds a name, not a pattern",
		},
		"no generalizing": {
			program: "fn x\n\tlet ⟨f _⟩ = ⟨(fn y\n\t\ty) 0⟩\n\t⟨(f 1) (f \"a\")⟩",
			want: "expected",
		},
		"the empty list": {
			program: "fn x\n\tlet ~ = [x]\n\tx",
			want: "does not cover cons: use match",
		},
		"the wrong type": {
			program: "fn x\n\tlet ⟨a b⟩ = [x]\n\ta",
			want: "⟨…⟩ is a pair pattern, but the value it is matched against is list",
		},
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

// A let whose left side is a pattern that every value matches.
func TestLetPatterns(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a later one sees": {
			program: "fn x\n\tlet ⟨a b⟩ = ⟨x 2⟩\n\tlet ⟨a c⟩ = ⟨b a⟩\n\t[a b c]",
			want: "[2 2 1]",
		},
		"a pair": {
			program: "fn x\n\tlet ⟨a b⟩ = ⟨x 2⟩\n\t(+ (* a 10) b)",
			want: "12",
		},
		"a refutable one": {
			program: "fn x\n\tlet (Some v) = (Some x)\n\tv",
			want: "",
		},
		"a wildcard": {
			program: "fn x\n\tlet _ = 5\n\tx",
			want: "1",
		},
		"early return": {
			program: "fn x\n\tlet ⟨q r⟩ = (Ok ⟨x 2⟩)?\n\t(Ok [q r])",
			want: "Ok [1 2]",
		},
		"in a block": {
			program: "fn x\n\tlet\n\t\t⟨a b⟩ = ⟨x 2⟩\n\t\t_ = a\n\t\tc = (+ a b)\n\t[a b c]",
			want: "[1 2 3]",
		},
		"in an arm": {
			program: "fn x\n\tmatch x\n\t\t_ ->\n\t\t\tlet ⟨a _⟩ = ⟨x 2⟩\n\t\t\ta",
			want: "1",
		},
		"nested": {
			program: "fn x\n\tlet ⟨⟨a _⟩ b c⟩ = ⟨⟨x 2⟩ 3 4⟩\n\t[a b c]",
			want: "[1 3 4]",
		},
		"one constructor": {
			program: "fn x\n\tlet Wrap v = (Wrap x)\n\tv",
			want: "1",
		},
		"parentheses": {
			program: "fn x\n\tlet (⟨a _⟩) = ⟨x 2⟩\n\ta",
			want: "1",
		},
		"the error": {
			program: "fn x\n\tlet ⟨q _⟩ = (Err \"no\")?\n\t(Ok q)",
			want: `Err "no"`,
		},
		"value below": {
			program: "fn x\n\tlet same = fn p\n\t\tp\n\tlet ⟨a b⟩ =\n\t\tsame\n\t\t\t⟨x 2⟩\n\t[a b]",
			want: "[1 2]",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			src := source("", "type W = Wrap Int\ntype O = None | Some Int\n"+c.program)
			compiled, err := NewCompiler(testStages(t), func(string) (string, bool) {
				return src, true
			}).Compile("main.l2")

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
