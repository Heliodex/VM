package fast

import (
	"strings"
	"testing"
)

// A field of one of several constructors may only be reached by a match.
func TestFieldOfSeveralConstructors(t *testing.T) {
	const types = "type T =\n\t| A\n\t\tx: Int\n\t| B Int\n"

	t.Parallel()

	for name, program := range map[string]string{
		"a field function": "fn n\n\t(x (B n))",
		"a with": "fn n\n\tlet v =\n\t\twith (B n)\n\t\t\tx = 1\n\tn",
	} {
		t.Run(name, func(t *testing.T) {
			const want string = "x is a field of T, which has more than one constructor: use match"

			t.Parallel()

			if _, err := NewCompiler(testStages(t), func(string) (string, bool) {
				return source("", types+program), true
			}).Compile("main.l2"); err == nil || !strings.Contains(err.Error(), want) {
				t.Fatal(err)
			}
		})
	}
}
