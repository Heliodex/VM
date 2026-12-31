package fast

import (
	"strings"
	"testing"
)

func TestOrPatternLines(t *testing.T) {
	const (
		header = "type T = A | B | C | D\nf : T -> Bool -> Int\n"
		stray  = "this | continues no pattern"
	)

	t.Parallel()

	got := failures(t, header+`f t strict =
	match t
		A
		; a comment

		| B
		| C if strict => 1
		_ =>
			match (Some t)
				Some (A
					| B)
				| None => 2
				_ => 3

test f A True == 1 and f C True == 1 and f C False == 3 and f B False == 2 and f D True == 3
test (\t ->
	match t
		A
		| B => True
		_ => False) B
`)

	for i, g := range got {
		if g != "pass" {
			t.Errorf("test %d: %s", i, g)
		}
	}

	for _, body := range []string{
		"\tmatch t\n\t\t| A => 1\n\t\t_ => 2\n",
		"\tmatch t\n\t\tA => 1\n\t\t| B => 2\n\t\t_ => 3\n",
		"\tmatch t\n\t\tA\n\t\t\t| B => 1\n\t\t_ => 2\n",
		"\tmatch t\n\t\tA\n\t| B => 1\n\t\t_ => 2\n",
		"\tmatch t\n\t\tA if strict\n\t\t| B => 1\n\t\t_ => 2\n",
		"\tmatch t\n\t\tA => 1\n\t\t\t| B => 2\n\t\t_ => 3\n",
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
