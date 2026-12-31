package fast

import (
	"strings"
	"testing"
)

// Backtick strings (../l3/SPEC.md, "Backtick strings"): what is refused, and where.
func TestL3BacktickRefused(t *testing.T) {
	t.Parallel()
	// Each is what is written after `pub f : Str -> Str` and `f x = ` on line 2.
	for _, c := range []struct {
		name, body, want string
	}{
		{
			name: "nothing interpolated",
			body: "`abc`",
			want: "column 7: this backtick string has nothing in braces",
		},
		{
			name: "empty",
			body: "``",
			want: "column 7: this backtick string has nothing in braces",
		},
		{
			name: "empty braces",
			body: "`a{}`",
			want: "column 9: there is nothing between { and }",
		},
		{
			name: "blank braces",
			body: "`a{  }`",
			want: "column 9: there is nothing between { and }",
		},
		{
			name: "an unmatched }",
			body: "`{x}b}`",
			want: `column 12: write \} for a } in a backtick string`,
		},
		{
			name: "not closed",
			body: "`{x}",
			want: "column 7: a backtick string is never closed",
		},
		{
			name: "braces not closed",
			body: "`ab{x",
			want: "column 10: this { is not closed",
		},
		{
			name: "a new line in the braces",
			body: "`{x\n\t}`",
			want: "column 8: this { is not closed",
		},
		{
			name: "an unknown escape",
			body: "`{x}\\q`",
			want: "column 11: unknown escape",
		},
		{
			name: "one inside another",
			body: "`{`{x}`}`",
			want: "column 9: a backtick string cannot be inside the braces of another",
		},
		{
			name: "a comment",
			body: "`{x ; c}`",
			want: "column 11: a comment cannot be inside a backtick string",
		},
		{
			name: "an Int",
			body: "`a{1}`",
			want: "column 10: expected Str, but this is Int",
		},
		{
			name: "an unknown name",
			body: "`ab{x}{y}`",
			want: "column 14: y is not defined",
		},
		{
			name: "a mistake of spacing",
			body: "`{x ..x}`",
			want: "column 11: put a space on both sides of ..",
		},
		{
			name: "two expressions",
			body: "`{x, x}`",
			want: "column 10: expected }",
		},
		{
			name: "a mark",
			body: "`{x @x}`",
			want: "@x cannot be here",
		},
		{
			name: "a match",
			body: "`{match x}`",
			want: "column 16: expected arms on the lines below",
		},
	} {
		if _, err := compileL3(t, files(map[string]string{"a.l3": "pub f : Str -> Str\nf x = " + c.body + "\n"}), "a.l3"); err == nil || !strings.Contains(err.Error(), "a.l3: line ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.name, err, c.want)
		}
	}

	for _, c := range []struct {
		name, source, want string
	}{
		{
			name:   "a pattern",
			source: "pub f : Str -> Int\nf x =\n\tmatch x\n\t\t`a{x}` => 1\n\t\t_ => 0\n",
			want:   "line 4, column 3: a backtick string cannot be a pattern",
		},
		{
			name:   "a pattern after is",
			source: "pub f : Str -> Bool\nf x = x is `{x}`\n",
			want:   "line 2, column 12: a backtick string cannot be a pattern",
		},
		{
			name:   "a parameter",
			source: "pub f : Str -> Int\nf `{x}` = 1\n",
			want:   "line 2, column 3: a backtick string cannot be a pattern",
		},
		{
			name:   "where an Int goes",
			source: "pub f : Str -> Int\nf x = `{x}`\n",
			want:   "line 2, column 7: expected Int, but this is Str",
		},
	} {
		if _, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.name, err, c.want)
		}
	}
}
