package fast

import (
	"strings"
	"testing"
)

const literalTypes = "type Option a = None | Some a\n"

// Literal patterns: integers and strings, wherever a pattern goes.
func TestLiteralPatterns(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"an integer":         {"fn x\n\tmatch x\n\t\t0 -> 10\n\t\t1 -> 20\n\t\t_ -> 30", "20"},
		"the catch-all":      {"fn x\n\tmatch (+ x 5)\n\t\t1 -> 0\n\t\tn -> n", "6"},
		"negative":           {"fn x\n\tmatch (- 0 x)\n\t\t1 -> 0\n\t\t-1 -> 5\n\t\t_ -> 9", "5"},
		"a large one":        {"fn x\n\tmatch (* x 900719925474099)\n\t\t900719925474099 -> 1\n\t\t_ -> 0", "1"},
		"a string":           {"fn x\n\tmatch \"let\"\n\t\t\"le\" -> 0\n\t\t\"let\" -> x\n\t\t_ -> 2", "1"},
		"the empty string":   {"fn x\n\tmatch \"\"\n\t\t\"a\" -> 0\n\t\t\"\" -> x\n\t\t_ -> 2", "1"},
		"an arrow inside":    {"fn x\n\tmatch \"a -> b\"\n\t\t\"a -> b\" -> x\n\t\t_ -> 2", "1"},
		"a quote and ;":      {"fn x\n\tmatch \"\\\" -> ;\"\n\t\t\"\\\" -> ;\" ->\n\t\t\tx\n\t\t_ -> 2", "1"},
		"a list head":        {"fn x\n\tmatch [110 x]\n\t\tcons 110 (cons n _) -> n\n\t\t_ -> 0", "1"},
		"in a pair":          {"fn x\n\tmatch ⟨\"Int\" x⟩\n\t\t⟨\"Str\" _⟩ -> 0\n\t\t⟨\"Int\" 1⟩ -> 7\n\t\t⟨_ n⟩ -> n", "7"},
		"a payload":          {"fn x\n\tmatch (Some x)\n\t\tSome 0 -> 0\n\t\tSome 1 -> 5\n\t\tSome n -> n\n\t\tNone -> 9", "5"},
		"an outer test too":  {"fn x\n\tmatch None\n\t\tSome \"a\" -> 0\n\t\t_ -> x", "1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			compiled, err := NewCompiler(testStages(t), func(string) (string, bool) {
				return source("", literalTypes+c.program), true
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

func TestLiteralPatternErrors(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"no catch-all":        {"fn x\n\tmatch x\n\t\t0 -> 1\n\t\t1 -> 2", "match does not cover 2"},
		"zero is free":        {"fn x\n\tmatch x\n\t\t5 -> 1\n\t\t-1 -> 1", "match does not cover 0"},
		"no catch-all, Str":   {"fn x\n\tmatch \"\"\n\t\t\"b\" -> x", "match does not cover \"\""},
		"the empty one used":  {"fn x\n\tmatch \"\"\n\t\t\"\" -> x\n\t\t\"a\" -> x", "match does not cover \"aa\""},
		"inside":              {"fn x\n\tmatch (Some x)\n\t\tSome 0 -> 1\n\t\tNone -> 2", "match does not cover Some 1"},
		"inside a list":       {"fn x\n\tmatch [x]\n\t\t~ -> 1\n\t\tcons 0 _ -> 2", "match does not cover cons 1 _"},
		"two columns":         {"fn x\n\tmatch ⟨x x⟩\n\t\t⟨0 _⟩ -> 1\n\t\t⟨_ 0⟩ -> 2", "match does not cover ⟨1 1⟩"},
		"a repeated one":      {"fn x\n\tmatch x\n\t\t1 -> 1\n\t\t1 -> 2\n\t\t_ -> 3", "this arm is unreachable"},
		"a repeated string":   {"fn x\n\tmatch (Some \"a\")\n\t\tSome \"a\" -> x\n\t\tSome \"a\" -> x\n\t\t_ -> x", "this arm is unreachable"},
		"after the catch-all": {"fn x\n\tmatch x\n\t\t_ -> 1\n\t\t2 -> 2", "an arm after a catch-all arm is unreachable"},
		"two types":           {"fn x\n\tmatch x\n\t\t1 -> 1\n\t\t\"a\" -> 2\n\t\t_ -> 3", "expected"},
		"on a sum":            {"fn x\n\tmatch (Some x)\n\t\t1 -> 1\n\t\t_ -> 3", "1 is an Int pattern, but the match is on Option"},
		"a part of a sum":     {"fn x\n\tmatch [(Some x)]\n\t\tcons \"a\" _ -> 1\n\t\t_ -> 3", "\"a\" is a Str pattern, but the value it is matched against is Option"},
		"in a let":            {"fn x\n\tlet 1 = x\n\tx", "let needs a pattern that every value matches, but this one does not cover 0: use match"},
		"a string in a let":   {"fn x\n\tlet ⟨\"a = b\" y⟩ = ⟨\"c\" x⟩\n\ty", "does not cover ⟨\"\" _⟩: use match"},
		"a record field":      {"fn x\n\tmatch x\n\t\tR\n\t\t\ta = 1\n\t\t-> 1", "expected"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := build(t, map[string]string{"main.l2": source("", literalTypes+c.program)})
			if err == nil {
				t.Fatal("compiled")
			}

			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%q, want %q in it", err, c.want)
			}
		})
	}
}
