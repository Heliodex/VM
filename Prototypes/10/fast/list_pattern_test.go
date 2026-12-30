package fast

import (
	"strings"
	"testing"
)

// The list patterns of match, ~ and cons h t: what they bind, and how they work with other arms and with early return.
func TestListPatterns(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"empty":            {"fn x\n\tmatch ~\n\t\t~ -> 1\n\t\tcons _ _ -> 2", "1"},
		"head and tail":    {"fn x\n\tmatch [x 2 3]\n\t\t~ -> ⟨0 ~⟩\n\t\tcons h t -> ⟨h t⟩", "⟨1 [2 3]⟩"},
		"cons first":       {"fn x\n\tmatch [x]\n\t\tcons h _ -> h\n\t\t~ -> 0", "1"},
		"only the head":    {"fn x\n\tmatch [7 8]\n\t\tcons h _ -> h\n\t\t_ -> 0", "7"},
		"only the tail":    {"fn x\n\tmatch [7 8]\n\t\tcons _ t -> t\n\t\t_ -> ~", "[8]"},
		"catch-all":        {"fn x\n\tmatch ~\n\t\tcons h _ -> h\n\t\t_ -> 9", "9"},
		"a name":           {"fn x\n\tmatch [x]\n\t\t~ -> ~\n\t\tl -> (cons 0 l)", "[0 1]"},
		"names in scope":   {"fn x\n\tlet y = 10\n\tmatch [2]\n\t\t~ -> 0\n\t\tcons h t -> (+ x (+ y (+ h (if (= t ~) 100 0))))", "113"},
		"a recursion":      {"fn x\n\tletrec sum = fn l\n\t\tmatch l\n\t\t\t~ -> 0\n\t\t\tcons h t -> (+ h (sum t))\n\t(sum [x 2 3])", "6"},
		"early return":     {"fn x\n\tmatch [x]\n\t\t~ -> (Ok 0)\n\t\tcons h _ ->\n\t\t\tlet q = (/ h 0)?\n\t\t\t(Ok q)", `Err "division by zero"`},
		"cons as a name":   {"fn x\n\tmatch x\n\t\tcons -> cons", "1"},
		"cons is a binder": {"fn x\n\tlet f = cons\n\t(f x ~)", "[1]"},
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

func TestListPatternErrors(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"no cons arm":             {"fn x\n\tmatch [x]\n\t\t~ -> 0", "match does not cover cons"},
		"no empty arm":            {"fn x\n\tmatch [x]\n\t\tcons h _ -> h", "match does not cover ~"},
		"after a catch-all":       {"fn x\n\tmatch [x]\n\t\t_ -> 0\n\t\t~ -> 1", "an arm after a catch-all arm is unreachable"},
		"a constructor on a list": {"fn x\n\tmatch [x]\n\t\t~ -> 0\n\t\tOk v -> v", "Ok belongs to Result, but the match is on list"},
		"a list pattern on a sum": {"fn x\n\tmatch (Ok x)\n\t\tOk v -> v\n\t\t~ -> 0", "~ is a list pattern, but the match is on Result"},
		"not a list":              {"fn x\n\tmatch (+ x 1)\n\t\t~ -> 0\n\t\t_ -> 1", "expected [?"},
		"a Str":                   {"fn x\n\tmatch \"a\"\n\t\t~ -> 0\n\t\t_ -> 1", "but this is Str"},
		"the item's type":         {"fn x\n\tmatch [\"a\"]\n\t\t~ -> 0\n\t\tcons h _ -> (+ h 1)", "expected Int, but this is Str"},
		"one name":                {"fn x\n\tmatch [x]\n\t\tcons h -> h\n\t\t_ -> 0", "cons takes a pattern for the head, and one for the tail"},
		"an unknown constructor":  {"fn x\n\tmatch [x]\n\t\tcons Nope t -> 0\n\t\t_ -> 0", "Nope is not a constructor"},
		"a name twice":            {"fn x\n\tmatch [x]\n\t\tcons a a -> 0\n\t\t_ -> 0", "a is named twice in the pattern"},
		"a primitive as a part":   {"fn x\n\tmatch [x]\n\t\tcons head _ -> 0\n\t\t_ -> 0", "head is a primitive, and cannot be bound"},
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
