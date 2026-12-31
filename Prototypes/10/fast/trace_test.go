package fast

import (
	"slices"
	"testing"
)

// A run that does not give a value says the lines of the functions it was in, the innermost first.
func TestAt(t *testing.T) {
	t.Parallel()
	// The program starts on line 5 of the file.
	for name, c := range map[string]struct {
		program, status string
		lines []int
	}{
		"a loop": {
			program: "fn x\n\tletrec go = fn k\n\t\t(go (+ k 1))\n\t(go x)",
			status: "out_of_fuel",
			lines: {6},
		},
		"a mutual group": {
			program: "fn x\n\tletrec\n\t\tping = fn k\n\t\t\t(+ 0 (pong k))\n\t\tpong = fn k\n\t\t\t(+ 0 (ping k))\n\t(ping x)",
			status: "out_of_fuel",
			lines: {7, 9},
		},
		"an error": {
			program: "fn x\n\tlet f = fn y\n\t\ty\n\tlet bad = fn k\n\t\t(mapPut mapEmpty f k)\n\t(+ 0 (mapGet (bad x) f 0))",
			status: "error",
			lines: {8, 5},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			compiled, err := NewCompiler(testStages(t), func(string) (string, bool) {
				return source("", c.program), true
			}).Compile("main.l2")
			if err != nil {
				t.Fatal(err)
			}

			out := Run(compiled.Program, Small(1), 100_000)

			var lines []int

			for _, d := range out.At {
				lines = append(lines, d.Line)
			}

			for _, line := range c.lines {
				if out.Status != c.status || !slices.Contains(lines, line) {
					t.Fatalf("%s at %v, want %s at %v", out.Status, lines, c.status, c.lines)
				}
			}
		})
	}
}
