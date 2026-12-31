package fast

import (
	"regexp"
	"testing"
)

// A pipeline is typed as the call it stands for: each of the two is accepted, or refused with the same message, but for where it is.
func TestL3PipelineTyping(t *testing.T) {
	t.Parallel()

	const head = "use int\nuse list\nuse option\n" +
		"pub(all) type T a = T a a\n" +
		"pub first : T Natural -> Natural\nfirst (T.T a _) = a\n" +
		"pub second : T Natural -> Natural\nsecond (T.T _ b) = b\n" +
		"pub both : Int -> Natural\nboth n = option.or_else 0 (int.natural n)\n" +
		"pub g : Natural -> Int -> Natural -> (Natural, Int)\ng a s b = (a + b, s)\n" +
		"pub sizes : [Natural] -> [Natural]\nsizes xs = list.map int.as_natural (list.map (\\x -> x + 1) xs)\n"

	cases := []struct {
		signature, pipeline, call string
		refused bool
	}{
		// A number that only the result says the type of.
		{"Int -> Natural", "int.natural n |> option.or_else 0", "option.or_else 0 (int.natural n)", false},
		{"Int -> Natural", "int.natural n |> option.or_else 0", "(option.or_else 0) (int.natural n)", false},
		{"Int -> Positive", "int.positive n |> option.or_else 1", "option.or_else 1 (int.positive n)", false},
		{"Int -> Positive", "int.positive n |> option.or_else 0", "option.or_else 0 (int.positive n)", true},
		// Nothing says it, so it is an Int, both ways.
		{"Int -> Int", "let x = int.natural n |> option.or_else 0\n\tint.value x", "let x = option.or_else 0 (int.natural n)\n\tint.value x", true},
		// A constructor's values.
		{"Natural -> T Natural", "n |> T.T 0", "T.T 0 n", false},
		{"Natural -> T Natural", "n |> (n |> T.T)", "T.T n n", false},
		{"Natural -> T Natural", "n |> T.T 0 n", "T.T 0 n n", true},
		// State marks.
		{"Natural -> (Natural, Int)", "let s = 1\n\tlet v = n |> g 0 @s\n\t(v, s)", "let s = 1\n\tlet v = g 0 @s n\n\t(v, s)", false},
		// Lambdas, whose parameters the other arguments type, and more than two steps.
		{"[Natural] -> [Positive]", "xs |> list.map (\\x -> x + 1)", "list.map (\\x -> x + 1) xs", false},
		{"[Natural] -> Natural", "xs |> list.fold (\\a x -> a + x) 0", "list.fold (\\a x -> a + x) 0 xs", false},
		{"Int -> Natural", "n |> int.natural |> option.or_else 0", "option.or_else 0 (int.natural n)", false},
	}
	place := regexp.MustCompile(`line \d+, column \d+: `)

	for _, c := range cases {
		var said [2]string

		for i, body := range []string{c.pipeline, c.call} {
			param := "n"
			if c.signature[0] == '[' {
				param = "xs"
			}

			source := head + "pub f : " + c.signature + "\nf " + param + " =\n\t" + body + "\n"

			if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err != nil {
				said[i] = place.ReplaceAllString(err.Error(), "")
			}
		}

		if said[0] != said[1] || (said[0] != "") != c.refused {
			t.Errorf("%s: %q says %q, %q says %q, refused: %v", c.signature, c.pipeline, said[0], c.call, said[1], c.refused)
		}
	}
}
