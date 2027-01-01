package fast

import "testing"

// A line of a block may be an if with no else, which binds again what its lines mark, and returns where one of its checks fails.
func TestL3IfWithoutElse(t *testing.T) {
	t.Parallel()

	const (
		// types is lines 1 to 11.
		types string = `step : Int -> Int -> (Int, Int)
step by s = (s, s + by)

add : Int -> Int -> Int
add by s = s + by

check : Int -> Result ~ Str
check n = if n > 0 then Ok ~ else Err "none"

type W = {
	n : Int,
	m : Int,
}

`
		used string = `
test step 1 1 == (1, 2) and add 1 1 == 2 and check 1 == Ok ~ and both (W {
	n = 1,
	m = 2,
}) == [1, 2]

both : W -> [Int]
both w = [w.n, w.m]
`
		noValue string = "an if without else has no value"
		nothing string = "its body needs a line with @, or a check"
		last    string = "an if without else is not the last line of its block"
		unseen  string = "cannot be used here: what comes after could still see the old"
	)

	one := func(name, body, want string) l3Source {
		return l3Source{name: name, source: types + body + used, want: want}
	}

	runSources(t, []l3Source{
		one("one state", "f : Bool -> Int -> Int\nf b n =\n\tif b then\n\t\tadd 1 @n\n\tn\n\ntest f True 5 == 6 and f False 5 == 5\n", ""),
		one("the condition reads what is marked", "f : Int -> Int\nf n =\n\tif n < 3 then\n\t\tadd 10 @n\n\tif n > 3 then\n\t\tadd 100 @n\n\tn\n\ntest f 1 == 111 and f 3 == 3 and f 4 == 104\n", ""),
		one("several states, and what one does not mark is as it was", "f : Bool -> Int -> Int -> [Int]\nf b n m =\n\tif b then\n\t\tadd 1 @n\n\t\tadd 2 @m\n\t\tadd 3 @n\n\t[n, m]\n\ntest f True 0 0 == [4, 2] and f False 0 0 == [0, 0]\n", ""),
		one("fields", "f : Bool -> W -> [Int]\nf b w =\n\tif b then\n\t\tadd 1 @w.n\n\t\tlet k = step 1 @w.m\n\t\tadd k @w.n\n\tboth w\n\ntest f True (W {\n\tn = 0,\n\tm = 5,\n}) == [6, 6] and f False (W {\n\tn = 0,\n\tm = 5,\n}) == [0, 5]\n", ""),
		one("lets in the body", "f : Bool -> Int -> Int\nf b n =\n\tif b then\n\t\tlet k = n * 2\n\t\tlet (j, i) = (k, k + 1)\n\t\tadd (i + j) @n\n\tn\n\ntest f True 2 == 11 and f False 2 == 2\n", ""),
		one("a local of the body that is marked stays in it", "f : Bool -> Int -> Int\nf b n =\n\tif b then\n\t\tlet k = 1\n\t\tadd 1 @k\n\t\tadd k @n\n\tn\n\ntest f True 0 == 2\n", ""),
		one("a marked let may end the body", "f : Bool -> Int -> Int\nf b n =\n\tif b then\n\t\tlet _ = step 7 @n\n\tn\n\ntest f True 0 == 7\n", ""),
		one("nested", "f : Int -> Int -> [Int]\nf n m =\n\tif n > 0 then\n\t\tadd 1 @m\n\t\tif n > 1 then\n\t\t\tadd 10 @m\n\t\t\tif n > 2 then\n\t\t\t\tadd 100 @m\n\t\t\tadd 1000 @m\n\t[n, m]\n\ntest f 0 0 == [0, 0] and f 1 0 == [1, 1] and f 2 0 == [2, 1011] and f 3 0 == [3, 1111]\n", ""),
		one("a check is run only when the condition holds", "f : Bool -> Int -> Result Int Str\nf b n =\n\tif b then\n\t\tcheck n ?\n\tOk n\n\ntest f True 0 == Err \"none\" and f False 0 == Ok 0 and f True 1 == Ok 1\n", ""),
		one("a check, then a mark, then another check", "f : Int -> Int -> Result Int Str\nf n m =\n\tif n > 0 then\n\t\tcheck n ?\n\t\tadd n @m\n\t\tcheck (m - 10) ?\n\tOk m\n\ntest f 0 3 == Ok 3 and f 5 6 == Ok 11 and f 5 1 == Err \"none\"\n", ""),
		one("an Option", "g : Int -> Option ~\ng n = if n > 0 then Some ~ else None\n\nf : Bool -> Int -> Option Int\nf b n =\n\tif b then\n\t\tg n ?\n\tSome n\n\ntest f True 0 == None and f False 0 == Some 0\n", ""),
		one("? in the condition", "yes : Int -> Result Bool Str\nyes n = if n < 0 then Err \"neg\" else Ok (n > 0)\n\nf : Int -> Int -> Result Int Str\nf n m =\n\tif yes n ? then\n\t\tadd 1 @m\n\tOk m\n\ntest f -1 0 == Err \"neg\" and f 0 0 == Ok 0 and f 1 0 == Ok 1\n", ""),
		one("? in a marked line of the body", "take : Int -> Result (Int, Int) Str\ntake s = if s > 0 then Ok (s, s - 1) else Err \"empty\"\n\nf : Bool -> Int -> Result Int Str\nf b s =\n\tif b then\n\t\tlet a = take @s ?\n\t\tlet c = take @s ?\n\t\tcheck (a + c) ?\n\tOk s\n\ntest f True 1 == Err \"empty\" and f True 5 == Ok 3 and f False 0 == Ok 0\n", ""),
		one("in a lambda, where ? leaves the lambda", "over : (Int -> Result Int Str) -> Int -> Result Int Str\nover g n = g n\n\nf : Int -> Int\nf n =\n\tlet r = over (\\m ->\n\t\tif m > 0 then\n\t\t\tcheck (m - 1) ?\n\t\tOk m\n\t) n\n\tmatch r\n\t\tOk k => k\n\t\tErr _ => -1\n\ntest f 0 == 0 and f 1 == -1 and f 2 == 2\n", ""),
		one("in an arm that ends the function", "f : Int -> Int -> Int\nf n m =\n\tmatch n\n\t\t0 =>\n\t\t\tif m > 0 then\n\t\t\t\tadd 1 @m\n\t\t\tm\n\t\t_ => m\n\ntest f 0 1 == 2 and f 1 1 == 1\n", ""),
		one("in a test", "test\n\tlet n = 1\n\tif n == 1 then\n\t\tadd 1 @n\n\tn == 2\n", ""),
		one("only checks, in a let's block", "f : Int -> Result Int Str\nf n =\n\tlet k =\n\t\tif n > 0 then\n\t\t\tcheck n ?\n\t\tn + 1\n\tOk k\n\ntest f 1 == Ok 2\n", ""),
		one("a definition that ends in match", "f : Int -> Int -> Int\nf m match\n\t0 =>\n\t\tif m > 0 then\n\t\t\tadd 1 @m\n\t\tm\n\t_ => m\n\ntest f 1 0 == 2\n", ""),

		one("the last line of a block", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\tadd 1 @n\n", last),
		one("the last line of a body in a block", "f : Int -> Int\nf n =\n\tlet k =\n\t\tif n > 0 then\n\t\t\tadd 1 @n\n\tn + k\n", last),
		one("on one line", "f : Int -> Int\nf n =\n\tif n > 0 then add 1 @n\n\tn\n", "expected else"),
		one("a value at the end", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\tn + 1\n\tn\n", noValue),
		one("a value after a mark", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\tadd 1 @n\n\t\tn\n\tn\n", noValue),
		one("an if with else in the body", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\tif n > 1 then\n\t\t\tn\n\t\telse\n\t\t\tn\n\tn\n", noValue),
		one("a match in the body", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\tmatch n\n\t\t\t_ => n\n\tn\n", noValue),
		one("only lets", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\tlet k = n\n\tn\n", nothing),
		one("a let with ? is no check", "g : Int -> Result Int Str\ng n = Ok n\n\nf : Int -> Result Int Str\nf n =\n\tif n > 0 then\n\t\tlet k = g n ?\n\tOk n\n", nothing),
		one("an else if", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\tadd 1 @n\n\telse if n < 0 then\n\t\tadd 1 @n\n\tn\n", "may not be the last of its block"),
		one("the condition is no Bool", "f : Int -> Int\nf n =\n\tif n then\n\t\tadd 1 @n\n\tn\n", "expected Bool"),
		one("a mark in the condition", "g : Int -> (Bool, Int)\ng n = (True, n)\n\nf : Int -> Int\nf n =\n\tif g @n then\n\t\tadd 1 @n\n\tn\n", "@n cannot be here"),
		one("a check of another value", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\tadd (n - 1)?\n\tn\n", "? takes a Result or an Option"),
		one("a check that gives a value", "f : Int -> Result Int Str\nf n =\n\tif n > 0 then\n\t\tOk n ?\n\tOk n\n", "a line without let is a check, whose value is ~"),
		one("a value nothing reads after", "f : Int -> Int -> Int\nf n m =\n\tif n > 0 then\n\t\tadd 1 @m\n\tn\n\ntest f 1 1 == 1\n", "the new m that @m binds in this if is never used after it"),
		one("a field's value nothing reads after", "f : Int -> W -> Int\nf n w =\n\tif n > 0 then\n\t\tadd 1 @w.n\n\tn\n\ntest f 1 (W {\n\tn = 1,\n\tm = 2,\n}) == 1\n", "the new w that @w.n binds in this if is never used after it"),
		one("read only inside the if", "f : Int -> Result Int Str\nf n =\n\tif n > 0 then\n\t\tadd 1 @n\n\t\tcheck n ?\n\tOk 1\n\ntest f 1 == Ok 1\n", "the new n that @n binds in this if is never used after it"),
		one("a local of the body that nothing reads", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\tlet k = 1\n\t\tadd 1 @n\n\tn\n\ntest f 1 == 2\n", "k is never used"),
		one("shadowing in the body", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\tlet n = 1\n\t\tadd 1 @n\n\tn\n", "n is already a local"),
		one("a name of the body after it", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\tlet k = 1\n\t\tadd k @n\n\tk\n", "k is not defined"),
		one("followed by code outside the function's end", "f : Int -> Int\nf n =\n\tlet k =\n\t\tif n > 0 then\n\t\t\tadd 1 @n\n\t\tn\n\tk + n\n", "@n "+unseen),
		one("in a branch followed by more", "f : Bool -> Int -> Int\nf b n =\n\tlet k =\n\t\tif b then\n\t\t\tif n > 0 then\n\t\t\t\tadd 1 @n\n\t\t\tn\n\t\telse\n\t\t\t0\n\tk + n\n", "@n "+unseen),
		one("a lambda marking what is outside", "over : (Int -> Int) -> Int\nover g = g 1\n\nf : Int -> Int\nf n =\n\tover (\\m ->\n\t\tif m > 0 then\n\t\t\tadd 1 @n\n\t\tm + n\n\t)\n", "a lambda may mark only the names it binds itself"),
		one("indented more than one tab", "f : Int -> Int\nf n =\n\tif n > 0 then\n\t\t\tadd 1 @n\n\tn\n\ntest f 1 == 2\n", "line 18, column 4: the body of an if without else is indented by one tab"),
	})
}
