package fast

import "testing"

// A guard keeps its value to itself in a match that has a ? and is followed by more, where each body gives its value on.
func TestL3GuardBesideTry(t *testing.T) {
	const source = "g : Int -> Result Int Str\ng n = Ok n\n\nf : Int -> Result Int Str\nf n =\n\tlet k =\n\t\tmatch (n, 0)\n\t\t\t(m, _) if m > 5 => g (m + 90) ?\n\t\t\t_ => g 7 ?\n\tOk (k + 1)\n\ntest f 10 == Ok 101 and f 1 == Ok 8\n"

	t.Parallel()
	runSources(t, {
		{
			name: "guarded",
			source: source,
		},
	})
}
