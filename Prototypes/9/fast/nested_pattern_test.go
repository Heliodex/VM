package fast

import (
	"strings"
	"testing"
)

// types are declarations the cases below share.
const patternTypes = "type Option a = None | Some a\ntype Tree = Leaf | Node ⟨Tree ⟨Int Tree⟩⟩\ntype P = P\n\ta: Int\n\tb: Int\n"

// Patterns inside patterns, and pair patterns: what they bind, and which arm is reached when an inner part does not match.
func TestNestedPatterns(t *testing.T) {
	for name, c := range map[string]struct {
		program, want string
	}{
		"a pair":            {"fn x\n\tmatch ⟨x 2⟩\n\t\t⟨a b⟩ -> (+ (* a 10) b)", "12"},
		"three parts":       {"fn x\n\tmatch ⟨x 2 3⟩\n\t\t⟨a b c⟩ -> [a b c]", "[1 2 3]"},
		"the rest":          {"fn x\n\tmatch ⟨x 2 3⟩\n\t\t⟨_ r⟩ -> r", "⟨2 3⟩"},
		"parentheses":       {"fn x\n\tmatch ⟨x 2⟩\n\t\t(⟨(a) (_)⟩) -> a", "1"},
		"a payload":         {"fn x\n\tmatch (Some ⟨x 2⟩)\n\t\tSome ⟨_ b⟩ -> b\n\t\tNone -> 0", "2"},
		"falls through":     {"fn x\n\tmatch (Some (Some x))\n\t\tSome None -> 0\n\t\tSome (Some v) -> v\n\t\tNone -> 9", "1"},
		"an inner failure":  {"fn x\n\tmatch ⟨(Some x) (Ok 2)⟩\n\t\t⟨(Some a) (Err _)⟩ -> a\n\t\t⟨None _⟩ -> 0\n\t\t⟨(Some _) (Ok b)⟩ -> b", "2"},
		"two elements":      {"fn x\n\tmatch [x 2 3]\n\t\tcons a (cons b _) -> (+ (* a 10) b)\n\t\t_ -> 0", "12"},
		"too short":         {"fn x\n\tmatch [x]\n\t\tcons a (cons b _) -> b\n\t\tcons a ~ -> a\n\t\t~ -> 0", "1"},
		"a list of pairs":   {"fn x\n\tletrec sum = fn l\n\t\tmatch l\n\t\t\t~ -> 0\n\t\t\tcons ⟨a b⟩ t -> (+ (* a b) (sum t))\n\t(sum [⟨x 2⟩ ⟨3 4⟩])", "14"},
		"constructors":      {"fn x\n\tmatch (Node ⟨Leaf x (Node ⟨Leaf 5 Leaf⟩)⟩)\n\t\tNode ⟨Leaf a (Node ⟨_ b Leaf⟩)⟩ -> (+ (* a 10) b)\n\t\t_ -> 0", "15"},
		"a record inside":   {"fn x\n\tlet p =\n\t\tP\n\t\t\ta = x\n\t\t\tb = 2\n\tmatch (Some p)\n\t\tSome P\n\t\t\ta = _\n\t\t\tb = q\n\t\t-> q\n\t\tNone -> 0", "2"},
		"names in order":    {"fn x\n\tlet y = 100\n\tmatch ⟨⟨x 2⟩ ⟨3 4⟩⟩\n\t\t⟨⟨a b⟩ c d⟩ -> [y x a b c d]", "[100 1 1 2 3 4]"},
		"early return":      {"fn x\n\tmatch (Some ⟨x 0⟩)\n\t\tNone -> (Ok 0)\n\t\tSome ⟨a b⟩ ->\n\t\t\tlet q = (/ a b)?\n\t\t\t(Ok q)", `Err "division by zero"`},
		"cons as a part":    {"fn x\n\tmatch ⟨x 2⟩\n\t\t⟨cons b⟩ -> cons", "1"},
		"matched in an arm": {"fn x\n\tmatch ⟨x ⟨2 3⟩⟩\n\t\t⟨a p⟩ ->\n\t\t\tmatch p\n\t\t\t\t⟨b c⟩ -> [a b c]", "[1 2 3]"},
	} {
		t.Run(name, func(t *testing.T) {
			compiled, err := NewCompiler(testStages(t), func(string) (string, bool) {
				return source("", patternTypes+c.program), true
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

func TestNestedPatternErrors(t *testing.T) {
	for name, c := range map[string]struct {
		program, want string
	}{
		"a missing inner case":   {"fn x\n\tmatch (Some (Some x))\n\t\tSome (Some a) -> a\n\t\tNone -> 0", "match does not cover Some None"},
		"one case for each":      {"fn x\n\tmatch (Some (Some x))\n\t\tSome (Some v) -> v", "match does not cover None, Some None"},
		"a whole constructor":    {"fn x\n\tmatch (Some x)\n\t\tSome _ -> 1", "match does not cover None"},
		"a list length":          {"fn x\n\tmatch [x]\n\t\t~ -> 0\n\t\tcons a ~ -> a", "match does not cover cons _ (cons _ _)"},
		"in a pair":              {"fn x\n\tmatch ⟨(Some x) [x]⟩\n\t\t⟨(Some a) _⟩ -> a\n\t\t⟨None ~⟩ -> 0", "match does not cover ⟨None (cons _ _)⟩"},
		"a pair of three":        {"fn x\n\tmatch ⟨x ~ (Some x)⟩\n\t\t⟨a ~ None⟩ -> a\n\t\t⟨a (cons _ _) _⟩ -> a", "match does not cover ⟨_ ~ (Some _)⟩"},
		"a repeated arm":         {"fn x\n\tmatch (Some x)\n\t\tSome a -> a\n\t\tSome b -> b\n\t\tNone -> 0", "column 3: this arm is unreachable"},
		"covered by two":         {"fn x\n\tmatch [x]\n\t\t~ -> 0\n\t\tcons _ _ -> 1\n\t\t_ -> 2", "this arm is unreachable"},
		"covered inside":         {"fn x\n\tmatch (Some (Some x))\n\t\tSome _ -> 1\n\t\tSome None -> 2\n\t\tNone -> 0", "this arm is unreachable"},
		"after an irrefutable":   {"fn x\n\tmatch ⟨x x⟩\n\t\t⟨a _⟩ -> a\n\t\t⟨_ b⟩ -> b", "this arm is unreachable"},
		"a part's type":          {"fn x\n\tmatch (Some (+ x 1))\n\t\tSome ⟨a b⟩ -> 1\n\t\t_ -> 0", "but this is Int"},
		"a part's sum":           {"fn x\n\tmatch (Some (Ok x))\n\t\tSome None -> 1\n\t\t_ -> 0", "None belongs to Option, but the value it is matched against is Result"},
		"a list pattern inside":  {"fn x\n\tmatch (Some (Some x))\n\t\tSome ~ -> 1\n\t\t_ -> 0", "~ is a list pattern, but the value it is matched against is Option"},
		"a pair on a sum":        {"fn x\n\tmatch (Some x)\n\t\t⟨a b⟩ -> 1", "⟨…⟩ is a pair pattern, but the match is on Option"},
		"a pair on a list":       {"fn x\n\tmatch [x]\n\t\t⟨a b⟩ -> 1", "⟨…⟩ is a pair pattern, but the match is on list"},
		"a sum on a pair":        {"fn x\n\tmatch ⟨x x⟩\n\t\tSome a -> a\n\t\t_ -> 0", "expected Option"},
		"no payload":             {"fn x\n\tmatch None\n\t\tNone ⟨a b⟩ -> 0\n\t\t_ -> 1", "None has no payload to bind"},
		"a name twice":           {"fn x\n\tmatch ⟨x [x]⟩\n\t\t⟨a (cons a _)⟩ -> 0\n\t\t_ -> 1", "a is named twice in the pattern"},
		"one part":               {"fn x\n\tmatch ⟨x x⟩\n\t\t⟨a⟩ -> a", "a pair needs two parts"},
		"not closed":             {"fn x\n\tmatch ⟨x x⟩\n\t\t(a b) -> a", "expected ) here"},
		"a primitive":            {"fn x\n\tmatch ⟨x x⟩\n\t\t⟨fst _⟩ -> 0", "fst is a primitive, and cannot be bound"},
		"a literal":              {"fn x\n\tmatch ⟨x x⟩\n\t\t⟨0 a⟩ -> a", "expected a pattern here"},
		"a payload, no brackets": {"fn x\n\tmatch [(Some x)]\n\t\tcons Some a t -> a\n\t\t_ -> 0", "expected -> here"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := build(t, map[string]string{"main.l2": source("", patternTypes+c.program)})
			if err == nil {
				t.Fatal("compiled")
			}

			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%q, want %q in it", err, c.want)
			}
		})
	}
}
