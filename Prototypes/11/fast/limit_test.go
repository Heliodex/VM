package fast

import (
	"strings"
	"testing"
)

// A test has no limit written in it: fuel is a name like any other, and what was once a limit is an ordinary expression.
func TestL3NoFuel(t *testing.T) {
	const fuel = "fuel : Int -> Bool\nfuel n = n == 5\n"

	t.Parallel()

	for _, source := range []string{
		fuel + "test fuel 5\n",
		fuel + "test True and fuel 5\n",
		"test fuel == 1\nfuel : Int\nfuel = 1\n",
	} {
		if _, err := compileL3(t, files({
			"a.l3": source,
		}), "a.l3"); err != nil {
			t.Errorf("%q: %v", source, err)
		}
	}

	for _, source := range []string{"test fuel 10: True\n", fuel + "test True fuel 5\n"} {
		if _, err := compileL3(t, files({
			"a.l3": source,
		}), "a.l3"); err == nil || strings.Contains(err.Error(), "limit") {
			t.Errorf("%q: %v", source, err)
		}
	}
}
