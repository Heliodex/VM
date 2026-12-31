package fast

import (
	"strings"
	"testing"
)

// An error names the line and column of the file, whatever the layout stage rewrites around it.
func TestErrorPositions(t *testing.T) {
	t.Parallel()
	// The program starts on line 5 of the file.
	for name, c := range map[string]struct {
		program, want string
	}{
		"a block in brackets": {
			program: "fn x\n\t(match x\n\t\tOk v -> v)",
			want: "line 6 opens a bracket",
		},
		"a field's value": {
			program: "type R = R\n\tone: Int\nfn x\n\tR\n\t\tone = zz",
			want: "line 9, column 9: zz",
		},
		"a let value": {
			program: "fn x\n\tlet abc = zz\n\tabc",
			want: "line 6, column 12: zz",
		},
		"a type after a let": {
			program: "let a = 1\ntype A =\n\t| A\nfn x\n\tx",
			want: "line 6: a type is declared at the top",
		},
		"after comments and blank lines": {
			program: "; c\n\nfn x\n\n\t; c\n\ty",
			want: "line 10, column 2: y",
		},
		"an arm's body": {
			program: "fn x\n\tmatch (Ok x)\n\t\tOk v -> zz\n\t\tErr e -> 0",
			want: "line 7, column 11: zz",
		},
		"an elseif's test": {
			program: "fn x\n\tif x\n\t\t1\n\telseif zz\n\t\t2\n\telse\n\t\t3",
			want: "line 8, column 9: zz",
		},
		"in a line": {
			program: "fn x\n\tlet a = 1\n\t(+ a zz)",
			want: "line 7, column 7: zz",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := build(t, map[string]string{"main.l2": source("", c.program)}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
		})
	}
}
