package fast

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
)

// Patterns on a Str (../l3/SPEC.md section 6), which Prototype 10 has not, so they are not compared with it.
type (
	// strPat is a pattern of a Str: any (name or _), a whole string, a beginning and what follows, or a first code point and what follows.
	strPat struct {
		kind strKind
		name string
		text []rune
		// heads are the code points the first may be, or none for any.
		heads []rune
		rest *strPat
	}

	strKind int

	strArm struct {
		alts []*strPat
	}
)

const (
	strAny strKind = iota
	strText
	strPrefix
	strCons
)

// The characters of the patterns and, with another that none of them has, of the strings.
var strAlphabet = []rune{'a', 'é', '😀'}

func TestStrPatternRefusals(t *testing.T) {
	const (
		head string = "f : Str -> Int\nf match\n"
		rest string = "\n\t_ => 0\ntest f \"\" == 0\n"
	)

	t.Parallel()

	stages, err := SeedStages()
	if err != nil {
		t.Fatal(err)
	}

	for arm, want := range map[string]string{
		`"" .. r => 1`: `"" .. says nothing`,
		`"ab" .. "" => 1`: "only a name or _ may follow ..",
		`"a" .. "b" .. r => 1`: "only a name or _ may follow ..",
		`"a" .. (c :. r) => 1`: "only a name or _ may follow ..",
		`r .. "x" => 1`: "only a string may come before ..",
		`_ .. "x" => 1`: "only a string may come before ..",
		"'a' .. r => 1": "only a string may come before ..",
		"-1 :. r => 1": "-1 is no code point",
		"55296 :. r => 1": "55296 is no code point",
		"1114112 :. r => 1": "1114112 is no code point",
		"(97 | -1) :. r => 1": "-1 is no code point",
		"(-1 as c) :. r => c": "-1 is no code point",
		"[] => 1": "expected Str, but this is [",
		"c :: r => c":            ":: is for lists",
		"_ :: _ => 1":            ":: is for lists",
		"['a'] => 1": "expected Str, but this is [",
		`"a" .. r as whole => 1`: "",
		`"a" :. r => 1`: "expected Int, but this is Str",
		"c :. 'b' => 1": "expected Str, but this is Int",
		`"-" .. _ => 1` + "\n\t" + `"->" .. _ => 2`: "never reached",
		`"-" .. _ => 1` + "\n\t" + "'-' :. '>' :. _ => 2": "never reached",
		`'a' :. 'b' :. "" => 1` + "\n\t" + `"ab" => 2`: "never reached",
		`"ab" => 1` + "\n\t" + `'a' :. 'b' :. "" => 2`: "never reached",
		`"a" .. _ | "ab" => 1`: "this alternative is never reached",
	} {
		if _, err := Compile(stages, files({
			"a.l3": head + "\t" + arm + rest,
		}), "a.l3"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, not %q", arm, err, want)
		}
	}

	// Whole programs.
	for src, want := range map[string]string{
		// "" and c :: rest are every Str.
		"f : Str -> Int\nf match\n\t\"\" => 0\n\t_ :. r => f r\ntest f \"abé\" == 0\n": "",
		"f : Str -> Int\nf match\n\tc :. _ => c\ntest f \"a\" == 97\n": `match does not cover ""`,
		// Where no pattern looks into a Str, what is missing is _, as before there were such patterns.
		"f : Str -> Int\nf match\n\t\"\" => 0\ntest f \"\" == 0\n": "match does not cover _",
		"f : Str -> Int\nf match\n\t\"a\" => 0\ntest f \"a\" == 0\n": "match does not cover _",
		"f : Str -> Int\nf match\n\t\"a\" .. _ => 0\ntest f \"a\" == 0\n": `match does not cover ""`,
		"f : Str -> Int\nf match\n\t\"\" => 0\n\t'a' :. _ => 1\ntest f \"\" == 0\n": "match does not cover (_ :. _)",
		// Each cons has its symbol, in patterns and in expressions.
		"f : [Int] -> Int\nf match\n\tc :. _ => c\n\t_ => 0\ntest f [] == 0\n": ":. is for a Str",
		"f : Str -> Str\nf s = 'a' :: s\ntest f \"\" == \"\"\n":                                 ":: is for lists, and a Str is not one",
		"f : Int -> Str\nf c = c :: \"b\"\ntest f 1 == \"\"\n":                                  ":: is for lists, and a Str is not one",
		"f : Str -> [Int]\nf s = 'a' :: s\ntest f \"\" == []\n":                                   ":: is for lists, and a Str is not one",
		"f : Int -> [Int]\nf c = c :. []\ntest f 1 == []\n":                                         ":. is only a pattern",
		// :. says that what it matches is a Str, also where nothing else does yet.
		"f : Str -> Int\nf s =\n\tlet g = \\x ->\n\t\tmatch x\n\t\t\tc :. _ => c\n\t\t\t\"\" => 0\n\tg s\ntest f \"a\" == 97\n": "",
		// Where the type is not known, :: is a list's.
		"f : Int -> Int\nf n =\n\tlet g = \\x ->\n\t\tmatch x\n\t\t\tc :: _ => c\n\t\t\t[] => n\n\tg [n]\ntest f 1 == 1\n": "",
		"f : Str -> Bool\nf s = s is \"--\" .. _ or s is 'x' :. _\ntest f \"--a\" and f \"x\" and not (f \"-\")\n": "",
		"f : Str -> Bool\nf s = s is c :. _\ntest f \"a\"\n": "binds no names",
		"f : Str -> Bool\nf s = s is \"a\" .. r\ntest f \"a\"\n": "binds no names",
		"f : Str -> Int\nf s =\n\tlet c :. _ = s\n\tc\ntest f \"a\" == 97\n": "a let takes a pattern that every value matches",
		"f : Str -> Str\nf s =\n\tlet \"a\" .. r = s\n\tr\ntest f \"a\" == \"\"\n": "a let takes a pattern that every value matches",
		// A head that is matched further in: a constructor's value, a tuple, a list.
		"f : [Option Str] -> Str\nf match\n\tSome (\"é\" .. (r)) :: _ => r\n\tSome ((c :. _) as w) :: _ if c > 0 => w\n\t_ => \"no\"\ntest f [Some \"é😀\"] == \"😀\" and f [Some \"z€\"] == \"z€\" and f [Some \"\"] == \"no\" and f [None] == \"no\"\n": "",
		"f : (Str, Str) -> Int\nf match\n\t(a :. \"éé\" .. r, b :. _) if a == b => str.length r\n\t_ => -1\ntest f (\"xééyz\", \"x\") == 2 and f (\"xéyz\", \"x\") == -1\nuse str\n": "",
		// A literal too long to be read byte by byte.
		"f : Str -> Str\nf match\n\t\"abcdefghij😀\" .. r => r\n\t_ => \"no\"\ntest f \"abcdefghij😀k\" == \"k\" and f \"abcdefghij\" == \"no\" and f \"abcdefghiJ😀\" == \"no\"\n": "",
		// Alternatives that bind, as, a switch around the patterns and a ?.
		"use str\n\ntype T = | A Str | B Str Int | C\n\n; Names bound by alternatives, which are found by different ways, and as.\neither : Str -> Str\neither match\n\t\"a\" .. r | \"é😀\" .. r => r\n\tc :. 'x' :. _ | _ :. c :. 'y' :. _ => str.show_int c\n\t('q' :. _) as w => w\n\t_ => \"no\"\n\ntest either \"abc\" == \"bc\" and either \"é😀z\" == \"z\" and either \"😀x\" == \"128512\" and either \"bay\" == \"97\"\ntest either \"béy\" == \"233\" and either \"qq\" == \"qq\" and either \"é\" == \"no\"\n\n; Arms of a switch on a tag, that fall to what follows.\ntagged : T -> Str\ntagged match\n\tT.A (\"-\" .. r) => r\n\tT.A (c :. _) if c > 200 => \"wide\"\n\tT.B ('é' :. r) 0 => r\n\tT.B _ n if n > 0 => \"positive\"\n\t_ => \"other\"\n\ntest tagged (T.A \"-x\") == \"x\" and tagged (T.A \"é\") == \"wide\" and tagged (T.A \"a\") == \"other\" and tagged (T.A \"\") == \"other\"\ntest tagged (T.B \"éz\" 0) == \"z\" and tagged (T.B \"éz\" 1) == \"positive\" and tagged (T.B \"\" 0) == \"other\" and tagged T.C == \"other\"\n\n; With a ?, which makes what follows a function.\ntried : Result Str Str -> Result Str Str\ntried r =\n\tmatch r ?\n\t\t\"ok:\" .. rest => Ok (rest .. r ?)\n\t\tc :. d :. rest => Ok (str.show_int (c + d) .. rest .. r ?)\n\t\t_ => Err \"short\"\n\ntest tried (Ok \"ok:é\") == Ok \"éok:é\" and tried (Ok \"abc\") == Ok \"195cabc\" and tried (Ok \"a\") == Err \"short\" and tried (Err \"e\") == Err \"e\"\n": "",
		// The head of a character of each width.
		"f : Str -> Int\nf match\n\tc :. \"\" => c\n\t_ => -1\ntest f \"\\0\" == 0 and f \"é\" == 233 and f \"€\" == 8364 and f \"😀\" == 128512 and f \"ab\" == -1\n": "",
	} {
		c, err := Compile(stages, files({
			"a.l3": src,
		}), "a.l3")

		if want != "" {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%q: %v, not %q", src, err, want)
			}

			continue
		}

		if err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}

		for i, test := range c.Tests {
			if o, _, _ := c.RunTest(i); !Passed(o) {
				t.Errorf("%q: line %d: %s %s", src, test.Line, o.Status, o.Message)
			}
		}
	}
}

// randomStrPat is a pattern that takes at most room code points from the front, with names counted by next when it may bind.
func randomStrPat(r *rand.Rand, room int, next *int, depth int) *strPat {
	name := func() string {
		if next == nil || r.IntN(2) == 0 {
			return "_"
		}

		*next++

		return fmt.Sprintf("x%d", *next)
	}
	text := func(least, most int) []rune {
		out := make([]rune, least+r.IntN(most-least+1))

		for i := range out {
			out[i] = strAlphabet[r.IntN(len(strAlphabet))]
		}

		return out
	}

	switch kind := strKind(r.IntN(4)); {
	case kind == strText:
		return {
			kind: strText,
			text: text(0, min(room, 3)),
		}
	case kind == strPrefix && room > 0:
		p := &strPat{
			kind: strPrefix,
			text: text(1, min(room, 3)),
		}
		p.rest = &strPat{
			name: name(),
		}

		return p
	case kind == strCons && room > 0 && depth < 4:
		p := &strPat{
			kind: strCons,
		}

		switch r.IntN(4) {
		case 0:
			p.heads = text(1, 1)
		case 1:
			p.heads = slices.Clone(strAlphabet[:2])
			p.name = "_"
		default:
			p.name = name()
		}

		p.rest = randomStrPat(r, room-1, next, depth+1)

		return p
	}

	return {
		name: name(),
	}
}

func strLiteral(r []rune) string {
	return `"` + string(r) + `"`
}

func (p *strPat) binds() (names []string, codes []bool) {
	if p.kind == strCons && len(p.heads) == 0 && p.name != "_" {
		names, codes = {p.name}, {true}
	}

	if p.kind == strAny && p.name != "_" {
		return {p.name}, {false}
	}

	if p.rest != nil {
		n, c := p.rest.binds()
		names, codes = append(names, n...), append(codes, c...)
	}

	return names, codes
}

// match gives whether s is matched, adding what the names get, in the order they are written.
func (p *strPat) match(s []rune, got *[]string) bool {
	switch p.kind {
	case strAny:
		if p.name != "_" {
			*got = append(*got, string(s))
		}

		return true
	case strText:
		return slices.Equal(s, p.text)
	case strPrefix:
		return len(s) >= len(p.text) && slices.Equal(s[:len(p.text)], p.text) && p.rest.match(s[len(p.text):], got)
	}

	if len(s) == 0 || len(p.heads) > 0 && !slices.Contains(p.heads, s[0]) {
		return false
	}

	if len(p.heads) == 0 && p.name != "_" {
		*got = append(*got, fmt.Sprint(int(s[0])))
	}

	return p.rest.match(s[1:], got)
}

// narrowed is p with the i'th of the two at this depth.
func (p *strPat) narrowed(depth, i int) *strPat {
	out := *p

	if depth == 0 {
		out.heads = p.heads[i : i+1]
	} else {
		out.rest = p.rest.narrowed(depth-1, i)
	}

	return &out
}

// orHeads are how far in the first code points of two kinds are.
func (p *strPat) orHeads() map[int]bool {
	out := map[int]bool{}

	for depth := 0; p != nil; p, depth = p.rest, depth+1 {
		if len(p.heads) > 1 {
			out[depth] = true
		}
	}

	return out
}

func (p *strPat) source() string {
	switch p.kind {
	case strAny:
		return p.name
	case strText:
		return strLiteral(p.text)
	case strPrefix:
		return strLiteral(p.text) + " .. " + p.rest.name
	}

	head := p.name

	switch len(p.heads) {
	case 0:
	case 1:
		head = "'" + string(p.heads[0]) + "'"
	default:
		parts := make([]string, len(p.heads))

		for i, h := range p.heads {
			parts[i] = "'" + string(h) + "'"
		}

		head = "(" + strings.Join(parts, " | ") + ")"
	}

	return head + " :. " + p.rest.source()
}

func strings4(alphabet []rune, length int) (out [][]rune) {
	out = {nil}
	last := out

	for range length {
		var grown [][]rune

		for _, s := range last {
			for _, c := range alphabet {
				grown = append(grown, append(slices.Clone(s), c))
			}
		}

		out, last = append(out, grown...), grown
	}

	return out
}

// Random matches on a Str: what the compiler says of coverage and reachability is what trying every short string says, and an accepted match takes the arm and gives the names that the patterns say.
func TestStrPatternsRandom(t *testing.T) {
	t.Parallel()

	trials := 150

	if os.Getenv("P11_STRPAT_FULL") != "" {
		trials = 20_000
	}

	stages, err := SeedStages()
	if err != nil {
		t.Fatal(err)
	}

	r := rand.New(rand.NewPCG(51, 52))
	// No pattern looks past 4 code points, so 5 are enough to tell any two apart.
	inputs := strings4(append(slices.Clone(strAlphabet), 'z'), 5)

	var accepted, unreached, uncovered, unjoined, orAlts int

	for trial := range trials {
		var (
			arms []strArm
			next int
		)

		for range 1 + r.IntN(4) {
			var a strArm

			if r.IntN(6) == 0 {
				for range 2 + r.IntN(2) {
					a.alts = append(a.alts, randomStrPat(r, 4, nil, 0))
				}
			} else {
				a.alts = {randomStrPat(r, 4, &next, 0)}
			}

			arms = append(arms, a)
		}

		if r.IntN(3) > 0 {
			arms = append(arms, {
				alts: {
					{
						name: "_",
					},
				},
			})
		}

		// The scrutinee is a variable, or a part of one, which the patterns reach by another way.
		wrapped := r.IntN(3) == 0
		head, indent, open, close := "main match\n", "\t", "", ""

		if wrapped {
			head, indent, open, close = "main s =\n\tmatch (s, 0)\n", "\t\t", "(", ", _)"
		}

		var src strings.Builder

		fmt.Fprintf(&src, "pub main : Str -> Str\n%s", head)

		var shows bool

		for i, a := range arms {
			alts := make([]string, len(a.alts))

			for j, p := range a.alts {
				alts[j] = p.source()
			}

			names, codes := a.alts[0].binds()
			value := fmt.Sprintf("`%d", i)

			for j, name := range names {
				if codes[j] {
					value += "|{str.show_int " + name + "}"
					shows = true
				} else {
					value += "|{" + name + "}"
				}
			}

			value += "`"

			if len(names) == 0 {
				value = fmt.Sprintf(`"%d"`, i)
			}

			fmt.Fprintf(&src, "%s%s%s%s => %s\n", indent, open, strings.Join(alts, " | "), close, value)
		}

		text := src.String()

		if shows {
			text = "use str\n" + text
		}

		// Which arm and alternative each string takes first.
		takes := func(s []rune) (arm int, got []string) {
			for i, a := range arms {
				for _, p := range a.alts {
					got = got[:0]

					if p.match(s, &got) {
						return i, got
					}
				}
			}

			return -1, nil
		}
		// An arm, or an alternative of one, is dead when no string reaches it past those before. A first code point of two kinds is an alternative too.
		dead := func() bool {
			var seen []*strPat

			reaches := func(p *strPat, also []*strPat) bool {
				return slices.ContainsFunc(inputs, func(s []rune) bool {
					var got []string

					matched := func(q *strPat) bool {
						return q.match(s, &got)
					}

					return p.match(s, &got) && !slices.ContainsFunc(seen, matched) && !slices.ContainsFunc(also, matched)
				})
			}

			for _, a := range arms {
				for _, p := range a.alts {
					if !reaches(p, nil) {
						return true
					}

					for at := range p.orHeads() {
						if first := p.narrowed(at, 0); !reaches(first, nil) || !reaches(p.narrowed(at, 1), {first}) {
							return true
						}
					}

					seen = append(seen, p)
				}
			}

			return false
		}()
		open2 := slices.ContainsFunc(inputs, func(s []rune) bool {
			arm, _ := takes(s)

			return arm < 0
		})
		c, err := Compile(stages, files({
			"a.l3": text,
		}), "a.l3")

		switch {
		case err != nil && strings.Contains(err.Error(), "never reached"):
			if !dead {
				t.Fatalf("trial %d: every arm is reached, but: %v\n%s", trial, err, src.String())
			}

			unreached++

			continue
		case err != nil && strings.Contains(err.Error(), "differ in one part"):
			// Whether it is also a match with a dead arm is not asked: an arm before may have been refused first.
			unjoined++

			continue
		case dead:
			t.Fatalf("trial %d: an arm is never reached, but: %v\n%s", trial, err, src.String())
		case err != nil && strings.Contains(err.Error(), "does not cover"):
			if !open2 {
				t.Fatalf("trial %d: the match covers every string, but: %v\n%s", trial, err, src.String())
			}

			uncovered++

			continue
		case open2:
			t.Fatalf("trial %d: the match does not cover every string, but: %v\n%s", trial, err, src.String())
		case err != nil:
			t.Fatalf("trial %d: %v\n%s", trial, err, src.String())
		}

		accepted++

		for _, a := range arms {
			orAlts += len(a.alts) - 1
		}

		for _, s := range inputs {
			// Every string up to 3, and some of those longer.
			if len(s) > 3 && r.IntN(16) > 0 {
				continue
			}

			arm, got := takes(s)
			want := strings.Join(append([]string{fmt.Sprint(arm)}, got...), "|")

			if o, err := c.Main([]byte(string(s))); err != nil || o.Status != "value" || textOf(o.Value) != want {
				t.Fatalf("trial %d on %q: %v %s %s %q, not %q\n%s", trial, string(s), err, o.Status, o.Message, textOf(o.Value), want, src.String())
			}
		}
	}

	t.Logf("%d accepted, %d with an arm never reached, %d not covering, %d with alternatives to be one", accepted, unreached, uncovered, unjoined)

	if accepted < trials/5 || unreached < trials/20 || uncovered < trials/20 || orAlts == 0 {
		t.Errorf("the trials are too alike: %d accepted, %d unreached, %d uncovered, %d to be joined", accepted, unreached, uncovered, unjoined)
	}
}
