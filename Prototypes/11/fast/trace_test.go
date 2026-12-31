package fast

import (
	"slices"
	"testing"
	"time"
)

// A run that does not give a value says the lines of the functions it was in, the innermost first.
func TestAt(t *testing.T) {
	// Not beside the others, as the limit is every run's.
	smallStack(t, 1<<20)

	for name, c := range map[string]struct {
		source, status string
		lines          []int
	}{
		"a loop": {
			source: "go : Int -> Bool\ngo k = go (k + 1)\ntest go 0\n",
			status: "timeout",
			lines:  {1},
		},
		"a mutual group": {
			source: "ping : Int -> Int\nping k = 0 + pong k\npong : Int -> Int\npong k = 0 + ping k\ntest ping 0 == 0\n",
			status: "host_limit",
			lines:  {1, 3},
		},
	} {
		t.Run(name, func(t *testing.T) {
			compiled, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3")
			if err != nil {
				t.Fatal(err)
			}

			compiled.Limit = 200 * time.Millisecond

			if c.status == "host_limit" {
				compiled.Limit = TestLimit
			}

			out := compiled.Test(0)

			var lines []int

			for _, d := range out.At {
				_, line := compiled.Place(d)
				lines = append(lines, line)
			}

			for _, line := range c.lines {
				if out.Status != c.status || !slices.Contains(lines, line) {
					t.Fatalf("%s at %v, want %s at %v", out.Status, lines, c.status, c.lines)
				}
			}
		})
	}
}
