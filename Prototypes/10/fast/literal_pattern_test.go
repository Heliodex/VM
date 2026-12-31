package fast

import (
	"strings"
	"testing"
)

const literalTypes = "type Option a = None | Some a\n"

func TestLiteralPatternErrors(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a part of a sum": {
			program: "fn x\n\tmatch [(Some x)]\n\t\tcons \"a\" _ -> 1\n\t\t_ -> 3",
			want: `"a" is a Str pattern, but the value it is matched against is Option`,
		},
		"a record field": {
			program: "fn x\n\tmatch x\n\t\tR\n\t\t\ta = 1\n\t\t-> 1",
			want: "expected",
		},
		"a repeated one": {
			program: "fn x\n\tmatch x\n\t\t1 -> 1\n\t\t1 -> 2\n\t\t_ -> 3",
			want: "this arm is unreachable",
		},
		"a repeated string": {
			program: "fn x\n\tmatch (Some \"a\")\n\t\tSome \"a\" -> x\n\t\tSome \"a\" -> x\n\t\t_ -> x",
			want: "this arm is unreachable",
		},
		"a string in a let": {
			program: "fn x\n\tlet ⟨\"a = b\" y⟩ = ⟨\"c\" x⟩\n\ty",
			want: `does not cover ⟨"" _⟩: use match`,
		},
		"after the catch-all": {
			program: "fn x\n\tmatch x\n\t\t_ -> 1\n\t\t2 -> 2",
			want: "an arm after a catch-all arm is unreachable",
		},
		"in a let": {
			program: "fn x\n\tlet 1 = x\n\tx",
			want: "let needs a pattern that every value matches, but this one does not cover 0: use match",
		},
		"inside": {
			program: "fn x\n\tmatch (Some x)\n\t\tSome 0 -> 1\n\t\tNone -> 2",
			want: "match does not cover Some 1",
		},
		"inside a list": {
			program: "fn x\n\tmatch [x]\n\t\t~ -> 1\n\t\tcons 0 _ -> 2",
			want: "match does not cover cons 1 _",
		},
		"no catch-all": {
			program: "fn x\n\tmatch x\n\t\t0 -> 1\n\t\t1 -> 2",
			want: "match does not cover 2",
		},
		"no catch-all, Str": {
			program: "fn x\n\tmatch \"\"\n\t\t\"b\" -> x",
			want: `match does not cover ""`,
		},
		"on a sum": {
			program: "fn x\n\tmatch (Some x)\n\t\t1 -> 1\n\t\t_ -> 3",
			want: "1 is an Int pattern, but the match is on Option",
		},
		"the empty one used": {
			program: "fn x\n\tmatch \"\"\n\t\t\"\" -> x\n\t\t\"a\" -> x",
			want: `match does not cover "aa"`,
		},
		"two columns": {
			program: "fn x\n\tmatch ⟨x x⟩\n\t\t⟨0 _⟩ -> 1\n\t\t⟨_ 0⟩ -> 2",
			want: "match does not cover ⟨1 1⟩",
		},
		"two types": {
			program: "fn x\n\tmatch x\n\t\t1 -> 1\n\t\t\"a\" -> 2\n\t\t_ -> 3",
			want: "expected",
		},
		"zero is free": {
			program: "fn x\n\tmatch x\n\t\t5 -> 1\n\t\t-1 -> 1",
			want: "match does not cover 0",
		},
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

// Literal patterns: integers and strings, wherever a pattern goes.
func TestLiteralPatterns(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a large one": {
			program: "fn x\n\tmatch (* x 900719925474099)\n\t\t900719925474099 -> 1\n\t\t_ -> 0",
			want: "1",
		},
		"a list head": {
			program: "fn x\n\tmatch [110 x]\n\t\tcons 110 (cons n _) -> n\n\t\t_ -> 0",
			want: "1",
		},
		"a payload": {
			program: "fn x\n\tmatch (Some x)\n\t\tSome 0 -> 0\n\t\tSome 1 -> 5\n\t\tSome n -> n\n\t\tNone -> 9",
			want: "5",
		},
		"a quote and ;": {
			program: "fn x\n\tmatch \"\\\" -> ;\"\n\t\t\"\\\" -> ;\" ->\n\t\t\tx\n\t\t_ -> 2",
			want: "1",
		},
		"a string": {
			program: "fn x\n\tmatch \"let\"\n\t\t\"le\" -> 0\n\t\t\"let\" -> x\n\t\t_ -> 2",
			want: "1",
		},
		"an arrow inside": {
			program: "fn x\n\tmatch \"a -> b\"\n\t\t\"a -> b\" -> x\n\t\t_ -> 2",
			want: "1",
		},
		"an integer": {
			program: "fn x\n\tmatch x\n\t\t0 -> 10\n\t\t1 -> 20\n\t\t_ -> 30",
			want: "20",
		},
		"an outer test too": {
			program: "fn x\n\tmatch None\n\t\tSome \"a\" -> 0\n\t\t_ -> x",
			want: "1",
		},
		"in a pair": {
			program: "fn x\n\tmatch ⟨\"Int\" x⟩\n\t\t⟨\"Str\" _⟩ -> 0\n\t\t⟨\"Int\" 1⟩ -> 7\n\t\t⟨_ n⟩ -> n",
			want: "7",
		},
		"negative": {
			program: "fn x\n\tmatch (- 0 x)\n\t\t1 -> 0\n\t\t-1 -> 5\n\t\t_ -> 9",
			want: "5",
		},
		"the catch-all": {
			program: "fn x\n\tmatch (+ x 5)\n\t\t1 -> 0\n\t\tn -> n",
			want: "6",
		},
		"the empty string": {
			program: "fn x\n\tmatch \"\"\n\t\t\"a\" -> 0\n\t\t\"\" -> x\n\t\t_ -> 2",
			want: "1",
		},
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
