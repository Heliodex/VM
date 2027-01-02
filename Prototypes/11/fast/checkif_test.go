package fast

import "testing"

// A check that runs only when a condition holds is an if without else, and no if with an else that gives nothing.
func TestL3ConditionalCheck(t *testing.T) {
	const (
		// types is lines 1 to 3, and start lines 4 to 7.
		types string = "pub check : Int -> Result ~ Str\ncheck n = if n > 0 then Ok ~ else Err \"no\"\n\n"
		start string = "f : Int -> Option Int -> Result Int Str\nf n o =\n"
		end string = "\tOk (if o is Some _ then n else n)\n\ntest f 1 (Some 1) == Ok 1\n"
		only string = "a check that runs only when a condition holds is an if without else: write if "
		under string = " then, with the check on the line below it"
		line string = "a check that runs only when a condition holds is an if without else: write if condition then"
	)

	t.Parallel()

	one := func(name, body, want string) l3Source {
		return {
			name: name,
			source: types + start + body + end,
			want: want,
		}
	}
	says := func(condition string) string {
		return only + condition + under
	}

	runSources(t, {
		one("else gives nothing", "\t(if n > 5 then check n else Ok ~) ?\n", "line 6, column 2: "+says("n > 5")),
		one("then gives nothing", "\t(if n > 5 then Ok ~ else check n) ?\n", says("not (n > 5)")),
		one("then gives nothing, under not", "\t(if not (n > 5) then Ok ~ else check n) ?\n", says("n > 5")),
		one("then gives nothing, under is", "\t(if o is Some _ then Ok ~ else check n) ?\n", says("o is not Some _")),
		one("then gives nothing, under is not", "\t(if o is not Some _ then Ok ~ else check n) ?\n", says("o is Some _")),
		one("and in the condition", "\t(if n > 5 and n != 7 then check n else Ok ~) ?\n", says("n > 5 and n != 7")),
		one("over lines", "\t(if n > 5 then\n\t\tcheck n\n\telse\n\t\tOk ~\n\t) ?\n", says("n > 5")),
		one("an error in a branch", "\t(if n > 5 then Err \"big\" else Ok ~) ?\n", says("n > 5")),
		one("nested ifs that give nothing", "\t(if n > 5 then check n else if n < 0 then Ok ~ else Ok ~) ?\n", says("n > 5")),
		one("nested, one within", "\t(if n > 5 then (if n > 7 then check n else Ok ~) else Ok ~) ?\n", says("n > 5")),
		one("in an if without else", "\tif n > 0 then\n\t\t(if n > 5 then check n else Ok ~) ?\n", says("n > 5")),
		one("? on the check in a branch", "\tif n > 5 then check n ? else ~\n", line),
		one("? after else", "\tif n > 5 then ~ else check n ?\n", line),
		one("an Option", "\tlet a =\n\t\tmatch o\n\t\t\tx\n\t\t\t\tif n > 0 => x\n\t\t\t\telse => None\n\tlet _ = a\n", ""),
		one("two branches that check", "\t(if n > 5 then check n else check 1) ?\n", ""),
		one("an else if that gives nothing at its end", "\t(if n > 5 then check n else if n > 0 then check 1 else Ok ~) ?\n", ""),
		one("the block's value", "\tlet a = n\n\t(if a > 5 then check a else Ok ~) ?\n", says("a > 5")),
		{
			name: "the last line",
			source: types + "f : Int -> Result ~ Str\nf n = if n > 5 then check n else Ok ~\n\ng : Int -> Result ~ Str\ng n =\n\tlet a = n\n\tif a > 5 then check a else Ok ~\n\ntest f 1 == Ok ~ and g 1 == Ok ~\n",
		},
		{
			name: "an Option's check",
			source: "g : Int -> Option ~\ng n = if n > 0 then Some ~ else None\n\nf : Int -> Option Int\nf n =\n\t(if n > 5 then g n else Some ~) ?\n\tSome n\n\ntest f 1 == Some 1\n",
			want: says("n > 5"),
		},
		{
			name: "what is said to write",
			source: types + start + "\tif n > 5 then\n\t\tcheck n ?\n\tif o is not Some _ then\n\t\tcheck n ?\n" + end,
		},
		{
			name: "a value that is not thrown away",
			source: types + start + "\tlet a = (if n > 5 then check n else Ok ~) ?\n\tlet b = [a]\n\tlet _ = b\n" + end,
		},
	})
}
