package fast

import (
	"strings"
	"testing"
)

// A test's limit, written test fuel N: before it (../l3/SPEC.md, "Tests").
func TestL3Fuel(t *testing.T) {
	t.Parallel()

	const fuel = "fuel : Int -> Bool\nfuel n = n == 5\n"

	for _, source := range []string{
		"test fuel 10: True\n",
		"test fuel 1000:\n\tlet x = 1\n\tx == 1\n",
		"test fuel 1000: for n : Int\n\tn == n\n",
		"test fuel 1000: [1,\n\t2] == [1, 2]\n",
		fuel + "test fuel 5\n",
		fuel + "test True and fuel 5\n",
		fuel + "test fuel 1000: fuel 5\n",
		"test fuel == 1\nfuel : Int\nfuel = 1\n",
	} {
		if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err != nil {
			t.Errorf("%q: %v", source, err)
		}
	}

	const hint = "a test's limit goes before it: write test fuel 100000"

	for _, c := range []struct{ source, want string }{
		{"test fuel 10 : True\n", "line 1, column 14: write fuel 100: with the : against the number"},
		{"test True fuel 10\n", "line 1, column 11: " + hint},
		{"test 1 == 1 fuel 10\n", "line 1, column 13: " + hint},
		{"test \"a\" == \"a\" fuel 10\n", "line 1, column 17: " + hint},
		{"test for n : Int\n\tn == n fuel 10\n", "line 2, column 9: " + hint},
		{"test for n : Int\n\tn == n\n\tfuel 10\n", "line 3, column 2: a block is any number of lets and then one expression"},
		{fuel + "test 1 == fuel 5\n", "expected Bool, but this is Int"},
		{"test fuel 10: \n", "expected"},
		{"test\n\tfuel 10: True\n", "line 2, column"},
		{"test fuel x: True\n", "line 1, column"},
	} {
		_, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, not %s", c.source, err, c.want)
		}
	}
}
