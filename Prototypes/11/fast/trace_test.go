package fast

import (
	"slices"
	"testing"
)

// A run that does not give a value says the lines of the functions it was in, the innermost first.
func TestAt(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		source string
		lines []int
	}{
		"a loop": {
			source: "go : Int -> Bool\ngo k = go (k + 1)\ntest fuel 100000: go 0\n",
			lines: {1},
		},
		"a mutual group": {
			source: "ping : Int -> Int\nping k = 0 + pong k\npong : Int -> Int\npong k = 0 + ping k\ntest fuel 100000: ping 0 == 0\n",
			lines: {1, 3},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			compiled, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3")
			if err != nil {
				t.Fatal(err)
			}

			out := compiled.Test(0)

			var lines []int

			for _, d := range out.At {
				_, line := compiled.Place(d)
				lines = append(lines, line)
			}

			for _, line := range c.lines {
				if out.Status != "out_of_fuel" || !slices.Contains(lines, line) {
					t.Fatalf("%s at %v, want out_of_fuel at %v", out.Status, lines, c.lines)
				}
			}
		})
	}
}
