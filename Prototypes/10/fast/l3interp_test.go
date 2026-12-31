package fast

import (
	"strings"
	"testing"
)

// Backtick strings (../l3/SPEC.md, "Backtick strings"): what is refused, and where.
func TestL3BacktickRefused(t *testing.T) {
	t.Parallel()

	// Each is what is written after `pub f : Str -> Str` and `f x = ` on line 2.
	for _, c := range []struct{ name, body, want string }{
		{"nothing interpolated", "`abc`", "column 7: this backtick string has nothing in braces"},
		{"empty", "``", "column 7: this backtick string has nothing in braces"},
		{"empty braces", "`a{}`", "column 9: there is nothing between { and }"},
		{"blank braces", "`a{  }`", "column 9: there is nothing between { and }"},
		{"an unmatched }", "`{x}b}`", "column 12: write \\} for a } in a backtick string"},
		{"not closed", "`{x}", "column 7: a backtick string is never closed"},
		{"braces not closed", "`ab{x", "column 10: this { is not closed"},
		{"a new line in the braces", "`{x\n\t}`", "column 8: this { is not closed"},
		{"an unknown escape", "`{x}\\q`", "column 11: unknown escape"},
		{"one inside another", "`{`{x}`}`", "column 9: a backtick string cannot be inside the braces of another"},
		{"a comment", "`{x ; c}`", "column 11: a comment cannot be inside a backtick string"},
		{"an Int", "`a{1}`", "column 10: expected Str, but this is Int"},
		{"an unknown name", "`ab{x}{y}`", "column 14: y is not defined"},
		{"a mistake of spacing", "`{x ..x}`", "column 11: put a space on both sides of .."},
		{"two expressions", "`{x, x}`", "column 10: expected }"},
		{"a mark", "`{x @x}`", "@x cannot be here"},
		{"a match", "`{match x}`", "column 16: expected arms on the lines below"},
	} {
		_, err := compileL3(t, files(map[string]string{"a.l3": "pub f : Str -> Str\nf x = " + c.body + "\n"}), "a.l3")
		if err == nil || !strings.Contains(err.Error(), "a.l3: line ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.name, err, c.want)
		}
	}

	for _, c := range []struct{ name, source, want string }{
		{"a pattern", "pub f : Str -> Int\nf x =\n\tmatch x\n\t\t`a{x}` => 1\n\t\t_ => 0\n", "line 4, column 3: a backtick string cannot be a pattern"},
		{"a pattern after is", "pub f : Str -> Bool\nf x = x is `{x}`\n", "line 2, column 12: a backtick string cannot be a pattern"},
		{"a parameter", "pub f : Str -> Int\nf `{x}` = 1\n", "line 2, column 3: a backtick string cannot be a pattern"},
		{"where an Int goes", "pub f : Str -> Int\nf x = `{x}`\n", "line 2, column 7: expected Int, but this is Str"},
	} {
		_, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.name, err, c.want)
		}
	}
}
