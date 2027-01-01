package fast

import (
	"strings"
	"testing"
)

func TestOrPatternLines(t *testing.T) {
	const (
		header = "type T = A | B | C | D\nf : T -> Bool -> Int\n"
		stray = "this | continues no pattern"
	)

	t.Parallel()

	got := failures(t, header+`f t strict =
	match t
		T.A
		; a comment

		| T.B
		| T.C if strict => 1
		_ =>
			match (Some t)
				Some (T.A
					| T.B
				)
				| None => 2
				_ => 3

test f T.A True == 1 and f T.C True == 1 and f T.C False == 3 and f T.B False == 2 and f T.D True == 3
test (\t ->
	match t
		T.A
		| T.B => True
		_ => False
) T.B
`)

	for i, g := range got {
		if g != "pass" {
			t.Errorf("test %d: %s", i, g)
		}
	}

	for _, body := range []string{
		"\tmatch t\n\t\t| T.A => 1\n\t\t_ => 2\n",
		"\tmatch t\n\t\tT.A => 1\n\t\t| T.B => 2\n\t\t_ => 3\n",
		"\tmatch t\n\t\tT.A\n\t\t\t| T.B => 1\n\t\t_ => 2\n",
		"\tmatch t\n\t\tT.A\n\t| T.B => 1\n\t\t_ => 2\n",
		"\tmatch t\n\t\tT.A if strict\n\t\t| T.B => 1\n\t\t_ => 2\n",
		"\tmatch t\n\t\tT.A => 1\n\t\t\t| T.B => 2\n\t\t_ => 3\n",
		"\tlet x = 1\n\t| 2\n",
		"\t1\n\t| 2\n",
		"\t1\n| 2\n",
	} {
		if _, err := compileL3(t, files({
			"a.l3": header + "f t strict =\n" + body,
		}), "a.l3"); err == nil || !strings.Contains(err.Error(), stray) {
			t.Errorf("%q: %v, not %s", body, err, stray)
		}
	}
}
