package fast

import (
	"strings"
	"testing"
)

// types are declarations the cases below share.
const patternTypes = "type Option a = None | Some a\ntype Tree = Leaf | Node ⟨Tree ⟨Int Tree⟩⟩\ntype P = P\n\ta: Int\n\tb: Int\n"

func TestNestedPatternErrors(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a list length": {
			program: "fn x\n\tmatch [x]\n\t\t~ -> 0\n\t\tcons a ~ -> a",
			want: "match does not cover cons _ (cons _ _)",
		},
		"a list pattern inside": {
			program: "fn x\n\tmatch (Some (Some x))\n\t\tSome ~ -> 1\n\t\t_ -> 0",
			want: "~ is a list pattern, but the value it is matched against is Option",
		},
		"a missing inner case": {
			program: "fn x\n\tmatch (Some (Some x))\n\t\tSome (Some a) -> a\n\t\tNone -> 0",
			want: "match does not cover Some None",
		},
		"a name twice": {
			program: "fn x\n\tmatch ⟨x [x]⟩\n\t\t⟨a (cons a _)⟩ -> 0\n\t\t_ -> 1",
			want: "a is named twice in the pattern",
		},
		"a pair of three": {
			program: "fn x\n\tmatch ⟨x ~ (Some x)⟩\n\t\t⟨a ~ None⟩ -> a\n\t\t⟨a (cons _ _) _⟩ -> a",
			want: "match does not cover ⟨_ ~ (Some _)⟩",
		},
		"a pair on a list": {
			program: "fn x\n\tmatch [x]\n\t\t⟨a b⟩ -> 1",
			want: "⟨…⟩ is a pair pattern, but the match is on list",
		},
		"a pair on a sum": {
			program: "fn x\n\tmatch (Some x)\n\t\t⟨a b⟩ -> 1",
			want: "⟨…⟩ is a pair pattern, but the match is on Option",
		},
		"a part's sum": {
			program: "fn x\n\tmatch (Some (Ok x))\n\t\tSome None -> 1\n\t\t_ -> 0",
			want: "None belongs to Option, but the value it is matched against is Result",
		},
		"a part's type": {
			program: "fn x\n\tmatch (Some (+ x 1))\n\t\tSome ⟨a b⟩ -> 1\n\t\t_ -> 0",
			want: "but this is Int",
		},
		"a payload, no brackets": {
			program: "fn x\n\tmatch [(Some x)]\n\t\tcons Some a t -> a\n\t\t_ -> 0",
			want: "expected -> here",
		},
		"a primitive": {
			program: "fn x\n\tmatch ⟨x x⟩\n\t\t⟨fst _⟩ -> 0",
			want: "fst is a primitive, and cannot be bound",
		},
		"a repeated arm": {
			program: "fn x\n\tmatch (Some x)\n\t\tSome a -> a\n\t\tSome b -> b\n\t\tNone -> 0",
			want: "column 3: this arm is unreachable",
		},
		"a sum on a pair": {
			program: "fn x\n\tmatch ⟨x x⟩\n\t\tSome a -> a\n\t\t_ -> 0",
			want: "expected Option",
		},
		"a whole constructor": {
			program: "fn x\n\tmatch (Some x)\n\t\tSome _ -> 1",
			want: "match does not cover None",
		},
		"after an irrefutable": {
			program: "fn x\n\tmatch ⟨x x⟩\n\t\t⟨a _⟩ -> a\n\t\t⟨_ b⟩ -> b",
			want: "this arm is unreachable",
		},
		"covered by two": {
			program: "fn x\n\tmatch [x]\n\t\t~ -> 0\n\t\tcons _ _ -> 1\n\t\t_ -> 2",
			want: "this arm is unreachable",
		},
		"covered inside": {
			program: "fn x\n\tmatch (Some (Some x))\n\t\tSome _ -> 1\n\t\tSome None -> 2\n\t\tNone -> 0",
			want: "this arm is unreachable",
		},
		"in a pair": {
			program: "fn x\n\tmatch ⟨(Some x) [x]⟩\n\t\t⟨(Some a) _⟩ -> a\n\t\t⟨None ~⟩ -> 0",
			want: "match does not cover ⟨None (cons _ _)⟩",
		},
		"no payload": {
			program: "fn x\n\tmatch None\n\t\tNone ⟨a b⟩ -> 0\n\t\t_ -> 1",
			want: "None has no payload to bind",
		},
		"not closed": {
			program: "fn x\n\tmatch ⟨x x⟩\n\t\t(a b) -> a",
			want: "expected ) here",
		},
		"one case for each": {
			program: "fn x\n\tmatch (Some (Some x))\n\t\tSome (Some v) -> v",
			want: "match does not cover None, Some None",
		},
		"one part": {
			program: "fn x\n\tmatch ⟨x x⟩\n\t\t⟨a⟩ -> a",
			want: "a pair needs two parts",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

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

// Patterns inside patterns, and pair patterns: what they bind, and which arm is reached when an inner part does not match.
func TestNestedPatterns(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		program, want string
	}{
		"a list of pairs": {
			program: "fn x\n\tletrec sum = fn l\n\t\tmatch l\n\t\t\t~ -> 0\n\t\t\tcons ⟨a b⟩ t -> (+ (* a b) (sum t))\n\t(sum [⟨x 2⟩ ⟨3 4⟩])",
			want: "14",
		},
		"a pair": {
			program: "fn x\n\tmatch ⟨x 2⟩\n\t\t⟨a b⟩ -> (+ (* a 10) b)",
			want: "12",
		},
		"a payload": {
			program: "fn x\n\tmatch (Some ⟨x 2⟩)\n\t\tSome ⟨_ b⟩ -> b\n\t\tNone -> 0",
			want: "2",
		},
		"a record inside": {
			program: "fn x\n\tlet p =\n\t\tP\n\t\t\ta = x\n\t\t\tb = 2\n\tmatch (Some p)\n\t\tSome P\n\t\t\ta = _\n\t\t\tb = q\n\t\t-> q\n\t\tNone -> 0",
			want: "2",
		},
		"an inner failure": {
			program: "fn x\n\tmatch ⟨(Some x) (Ok 2)⟩\n\t\t⟨(Some a) (Err _)⟩ -> a\n\t\t⟨None _⟩ -> 0\n\t\t⟨(Some _) (Ok b)⟩ -> b",
			want: "2",
		},
		"cons as a part": {
			program: "fn x\n\tmatch ⟨x 2⟩\n\t\t⟨cons b⟩ -> cons",
			want: "1",
		},
		"constructors": {
			program: "fn x\n\tmatch (Node ⟨Leaf x (Node ⟨Leaf 5 Leaf⟩)⟩)\n\t\tNode ⟨Leaf a (Node ⟨_ b Leaf⟩)⟩ -> (+ (* a 10) b)\n\t\t_ -> 0",
			want: "15",
		},
		"early return": {
			program: "fn x\n\tmatch (Some ⟨x 0⟩)\n\t\tNone -> (Ok 0)\n\t\tSome ⟨a b⟩ ->\n\t\t\tlet q = (/ a b)?\n\t\t\t(Ok q)",
			want: `Err "division by zero"`,
		},
		"falls through": {
			program: "fn x\n\tmatch (Some (Some x))\n\t\tSome None -> 0\n\t\tSome (Some v) -> v\n\t\tNone -> 9",
			want: "1",
		},
		"matched in an arm": {
			program: "fn x\n\tmatch ⟨x ⟨2 3⟩⟩\n\t\t⟨a p⟩ ->\n\t\t\tmatch p\n\t\t\t\t⟨b c⟩ -> [a b c]",
			want: "[1 2 3]",
		},
		"names in order": {
			program: "fn x\n\tlet y = 100\n\tmatch ⟨⟨x 2⟩ ⟨3 4⟩⟩\n\t\t⟨⟨a b⟩ c d⟩ -> [y x a b c d]",
			want: "[100 1 1 2 3 4]",
		},
		"parentheses": {
			program: "fn x\n\tmatch ⟨x 2⟩\n\t\t(⟨(a) (_)⟩) -> a",
			want: "1",
		},
		"the rest": {
			program: "fn x\n\tmatch ⟨x 2 3⟩\n\t\t⟨_ r⟩ -> r",
			want: "⟨2 3⟩",
		},
		"three parts": {
			program: "fn x\n\tmatch ⟨x 2 3⟩\n\t\t⟨a b c⟩ -> [a b c]",
			want: "[1 2 3]",
		},
		"too short": {
			program: "fn x\n\tmatch [x]\n\t\tcons a (cons b _) -> b\n\t\tcons a ~ -> a\n\t\t~ -> 0",
			want: "1",
		},
		"two elements": {
			program: "fn x\n\tmatch [x 2 3]\n\t\tcons a (cons b _) -> (+ (* a 10) b)\n\t\t_ -> 0",
			want: "12",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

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
