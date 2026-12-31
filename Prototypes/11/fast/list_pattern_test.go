package fast

import (
	"strings"
	"testing"
)

func TestListPatternErrors(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a Str": {
			program: "fn x\n\tmatch \"a\"\n\t\t~ -> 0\n\t\t_ -> 1",
			want: "but this is Str",
		},
		"a constructor on a list": {
			program: "fn x\n\tmatch [x]\n\t\t~ -> 0\n\t\tOk v -> v",
			want: "Ok belongs to Result, but the match is on list",
		},
		"a list pattern on a sum": {
			program: "fn x\n\tmatch (Ok x)\n\t\tOk v -> v\n\t\t~ -> 0",
			want: "~ is a list pattern, but the match is on Result",
		},
		"a name twice": {
			program: "fn x\n\tmatch [x]\n\t\tcons a a -> 0\n\t\t_ -> 0",
			want: "a is named twice in the pattern",
		},
		"a primitive as a part": {
			program: "fn x\n\tmatch [x]\n\t\tcons head _ -> 0\n\t\t_ -> 0",
			want: "head is a primitive, and cannot be bound",
		},
		"after a catch-all": {
			program: "fn x\n\tmatch [x]\n\t\t_ -> 0\n\t\t~ -> 1",
			want: "an arm after a catch-all arm is unreachable",
		},
		"an unknown constructor": {
			program: "fn x\n\tmatch [x]\n\t\tcons Nope t -> 0\n\t\t_ -> 0",
			want: "Nope is not a constructor",
		},
		"no cons arm": {
			program: "fn x\n\tmatch [x]\n\t\t~ -> 0",
			want: "match does not cover cons",
		},
		"no empty arm": {
			program: "fn x\n\tmatch [x]\n\t\tcons h _ -> h",
			want: "match does not cover ~",
		},
		"not a list": {
			program: "fn x\n\tmatch (+ x 1)\n\t\t~ -> 0\n\t\t_ -> 1",
			want: "expected [?",
		},
		"one name": {
			program: "fn x\n\tmatch [x]\n\t\tcons h -> h\n\t\t_ -> 0",
			want: "cons takes a pattern for the head, and one for the tail",
		},
		"the item's type": {
			program: "fn x\n\tmatch [\"a\"]\n\t\t~ -> 0\n\t\tcons h _ -> (+ h 1)",
			want: "expected Int, but this is Str",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := build(t, map[string]string{"main.l2": source("", c.program)})
			if err == nil {
				t.Fatal("compiled")
			}

			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%q, want %q in it", err, c.want)
			}
		})
	}
}

// The list patterns of match, ~ and cons h t: what they bind, and how they work with other arms and with early return.
func TestListPatterns(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a name": {
			program: "fn x\n\tmatch [x]\n\t\t~ -> ~\n\t\tl -> (cons 0 l)",
			want: "[0 1]",
		},
		"a recursion": {
			program: "fn x\n\tletrec sum = fn l\n\t\tmatch l\n\t\t\t~ -> 0\n\t\t\tcons h t -> (+ h (sum t))\n\t(sum [x 2 3])",
			want: "6",
		},
		"catch-all": {
			program: "fn x\n\tmatch ~\n\t\tcons h _ -> h\n\t\t_ -> 9",
			want: "9",
		},
		"cons as a name": {
			program: "fn x\n\tmatch x\n\t\tcons -> cons",
			want: "1",
		},
		"cons first": {
			program: "fn x\n\tmatch [x]\n\t\tcons h _ -> h\n\t\t~ -> 0",
			want: "1",
		},
		"cons is a binder": {
			program: "fn x\n\tlet f = cons\n\t(f x ~)",
			want: "[1]",
		},
		"early return": {
			program: "fn x\n\tmatch [x]\n\t\t~ -> (Ok 0)\n\t\tcons h _ ->\n\t\t\tlet q = (/ h 0)?\n\t\t\t(Ok q)",
			want: `Err "division by zero"`,
		},
		"empty": {
			program: "fn x\n\tmatch ~\n\t\t~ -> 1\n\t\tcons _ _ -> 2",
			want: "1",
		},
		"head and tail": {
			program: "fn x\n\tmatch [x 2 3]\n\t\t~ -> ⟨0 ~⟩\n\t\tcons h t -> ⟨h t⟩",
			want: "⟨1 [2 3]⟩",
		},
		"names in scope": {
			program: "fn x\n\tlet y = 10\n\tmatch [2]\n\t\t~ -> 0\n\t\tcons h t -> (+ x (+ y (+ h (if (= t ~) 100 0))))",
			want: "113",
		},
		"only the head": {
			program: "fn x\n\tmatch [7 8]\n\t\tcons h _ -> h\n\t\t_ -> 0",
			want: "7",
		},
		"only the tail": {
			program: "fn x\n\tmatch [7 8]\n\t\tcons _ t -> t\n\t\t_ -> ~",
			want: "[8]",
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
