package fast

import (
	"strings"
	"testing"
)

// A test's limit, written test fuel N: before it (../l3/SPEC.md, "Tests").
func TestL3Fuel(t *testing.T) {
	const (
		fuel = "fuel : Int -> Bool\nfuel n = n == 5\n"
		hint = "a test's limit goes before it: write test fuel 100000"
	)

	t.Parallel()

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

	for _, c := range []struct {
		source, want string
	}{
		{
			source: "test fuel 10 : True\n",
			want: "line 1, column 14: write fuel 100: with the : against the number",
		},
		{
			source: "test True fuel 10\n",
			want: "line 1, column 11: " + hint,
		},
		{
			source: "test 1 == 1 fuel 10\n",
			want: "line 1, column 13: " + hint,
		},
		{
			source: "test \"a\" == \"a\" fuel 10\n",
			want: "line 1, column 17: " + hint,
		},
		{
			source: "test for n : Int\n\tn == n fuel 10\n",
			want: "line 2, column 9: " + hint,
		},
		{
			source: "test for n : Int\n\tn == n\n\tfuel 10\n",
			want: "line 3, column 2: a block is any number of lets and then one expression",
		},
		{
			source: fuel + "test 1 == fuel 5\n",
			want: "expected Bool, but this is Int",
		},
		{
			source: "test fuel 10: \n",
			want: "expected",
		},
		{
			source: "test\n\tfuel 10: True\n",
			want: "line 2, column",
		},
		{
			source: "test fuel x: True\n",
			want: "line 1, column",
		},
	} {
		if _, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, not %s", c.source, err, c.want)
		}
	}
}
