package fast

import (
	"strings"
	"testing"
)

// A line of a block may be a ? whose value is ~, with no let, and that is the only way to write it.
func TestL3CheckLines(t *testing.T) {
	const (
		fail string = "check : Bool -> Result ~ Str\ncheck ok = if ok then Ok ~ else Err \"no\"\n\n"
		drop string = "a check needs no let"
		value string = "a line without let is a check, whose value is ~"
		block string = "a block is any number of lets and then one expression"
	)

	t.Parallel()

	for _, c := range []struct {
		name, source, want string
	}{
		{
			name: "a Result",
			source: fail + "f : Int -> Result Int Str\nf n =\n\tcheck (n > 0)?\n\tlet m = n + 1\n\tcheck (m < 9) ?\n\tOk m\n\ntest f 1 == Ok 2 and f 0 == Err \"no\" and f 8 == Err \"no\"\n",
		},
		{
			name: "an Option",
			source: "g : Int -> Option ~\ng n = if n > 0 then Some ~ else None\n\nf : Int -> Option Int\nf n =\n\tg n ?\n\tSome n\n\ntest f 1 == Some 1 and f 0 == None\n",
		},
		{
			name: "in an arm, a lambda and a test",
			source: fail + "f : Int -> Result Int Str\nf match\n\t0 =>\n\t\tcheck False ?\n\t\tOk 0\n\tn =>\n\t\tlet g = \\m ->\n\t\t\tcheck (m > 0) ?\n\t\t\tOk m\n\t\tg n\n\ntest f 1 == Ok 1 and f 0 == Err \"no\"\n",
		},
		{
			name: "a generic value",
			source: "stop : Str -> Result a Str\nstop s = Err s\n\nf : Int -> Result Int Str\nf n =\n\tstop \"x\" ?\n\tOk n\n\ntest f 1 == Err \"x\"\n",
		},
		{
			name: "the last line is the value",
			source: fail + "f : Int -> Result ~ Str\nf n =\n\tcheck (n > 0) ?\n\tOk (check (n > 1) ?)\n\ntest f 2 == Ok ~\n",
		},
		{
			name: "after a pipeline in brackets",
			source: fail + "f : Bool -> Result Int Str\nf b =\n\t(b |> check)?\n\tOk 1\n\ntest f True == Ok 1\n",
		},
		{
			name: "let _ of another value",
			source: "f : Option Int -> Option Int\nf o =\n\tlet _ = o ?\n\tSome 1\n\ntest f (Some 2) == Some 1\n",
		},
		{
			name: "let _ without ?",
			source: fail + "f : Int -> Int\nf n =\n\tlet _ = check (n > 0)\n\tn\n\ntest f 1 == 1\n",
		},
		{
			name: "let _ of a check",
			source: fail + "f : Int -> Result Int Str\nf n =\n\tlet _ = check (n > 0) ?\n\tOk n\n",
			want: "line 6, column 6: " + drop,
		},
		{
			name: "let ~ of a check",
			source: fail + "f : Int -> Result Int Str\nf n =\n\tlet ~ = check (n > 0)?\n\tOk n\n",
			want: drop,
		},
		{
			name: "let _ of a generic value",
			source: "stop : Str -> Result a Str\nstop s = Err s\n\nf : Int -> Result Int Str\nf n =\n\tlet _ = stop \"x\" ?\n\tOk n\n",
			want: drop,
		},
		{
			name: "another value",
			source: "f : Option Int -> Option Int\nf o =\n\to ?\n\tSome 1\n",
			want: "line 3, column 2: " + value + ", and this one gives Int: bind it with let",
		},
		{
			name: "no ?",
			source: fail + "f : Int -> Result Int Str\nf n =\n\tcheck (n > 0)\n\tOk n\n",
			want: block,
		},
		{
			name: "? inside brackets",
			source: fail + "f : Int -> Result Int Str\nf n =\n\t(check (n > 0)?)\n\tOk n\n",
			want: block,
		},
		{
			name: "? not of the line",
			source: fail + "f : Int -> Result Int Str\nf n =\n\tn + check (n > 0)?\n\tOk n\n",
			want: block,
		},
		{
			name: "? on neither",
			source: "f : Int -> Option Int\nf n =\n\tn ?\n\tSome 1\n",
			want: "? takes a Result or an Option",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			switch compiled, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3"); {
			case c.want != "":
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("%v, not %q", err, c.want)
				}
			case err != nil:
				t.Error(err)
			default:
				for _, report := range compiled.RunTests() {
					for _, f := range report.Failures {
						t.Errorf("test on line %d: %s %s %s", f.Line, f.Status, f.Message, f.Values)
					}
				}
			}
		})
	}
}
