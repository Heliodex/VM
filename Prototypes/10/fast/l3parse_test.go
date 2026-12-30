package fast

import (
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// The second stage of the L3 compiler written in L3, the parser, held against ../l3/compiler/parse.l2: as for the tokenizer (l3lex_test.go), it must give the same bytes for the same tokens, which the L2 checker reads as they are. Only this test runs it.

type l3Parsing struct {
	t testing.TB
	lex, old, new *Program
	parsed, refused, unlexed int
	// messages counts the parser's errors by their text without positions and names.
	messages map[string]int
	// workers runs the two parsers. Wait on it before reading parsed, refused or messages.
	workers *workers
}

func newL3Parsing(t testing.TB) *l3Parsing {
	t.Helper()

	old, new := l3Stage(t, "parse")
	stages, err := L3Stages()
	if err != nil {
		t.Fatal(err)
	}

	w := newWorkers()
	t.Cleanup(w.wait)

	return &l3Parsing{
		t: t,
		workers: w,
		lex: stages["lex"],
		old: old,
		new: new,
		messages: map[string]int{},
	}
}

// tokens runs both parsers on a list of tokens.
func (p *l3Parsing) tokens(name, text string, tokens Value) {
	p.t.Helper()

	// The fuzz test gives p another t for each input.
	t := p.t

	p.workers.do(func() {
		v, ok := sameResult(t, p.old, p.new, name, text, tokens)

		p.workers.mu.Lock()
		defer p.workers.mu.Unlock()

		switch {
		case ok:
			p.parsed++
		case v != nil:
			p.refused++
			p.messages[pipeText(v)]++
		}
	})
}

// lexed is the tokens of a text, or false when it has none.
func (p *l3Parsing) lexed(text string) (Value, bool) {
	p.t.Helper()

	source, err := pipeSource(text)
	if err != nil {
		p.t.Fatal(err)
	}

	o := RunBody(p.lex, source, Unlimited)
	if o.Status != "value" {
		p.t.Fatalf("%q: the lexer: %s %s", text, o.Status, o.Message)
	}

	con := o.Value.(*Con)

	return con.Payload, con.Tag == 0
}

func (p *l3Parsing) text(name, text string) {
	p.t.Helper()

	if tokens, ok := p.lexed(text); ok {
		p.tokens(name, text, tokens)
	} else {
		p.unlexed++
	}
}

// mutatedTokens takes out, doubles, swaps and moves tokens of a text, which reaches mistakes that few texts do.
func (p *l3Parsing) mutatedTokens(r *rand.Rand, name, text string, pool []Value, times int) {
	p.t.Helper()

	v, ok := p.lexed(text)
	if !ok {
		return
	}

	all := listItems(v)

	for range times {
		// A part that starts at a declaration and is not too long, so that the mistake is not always behind an earlier one.
		tokens := slices.Clone(all)

		if len(tokens) > 120 {
			var starts []int

			for i, t := range tokens {
				// (kind . (position . spaced)) of a token in the first column.
				if t.(*Con).Payload.(*Cell).Tail.(*Cell).Head.(Small)%100000 == 1 {
					starts = append(starts, i)
				}
			}

			i := starts[r.IntN(len(starts))]
			tokens = tokens[i:min(len(tokens), i+120)]
		}

		for range 1 + r.IntN(3) {
			i := r.IntN(len(tokens))

			switch r.IntN(6) {
			case 0:
				tokens = slices.Delete(tokens, i, i+1)
			case 1:
				tokens = slices.Insert(tokens, i, tokens[i])
			case 2:
				j := r.IntN(len(tokens))
				tokens[i], tokens[j] = tokens[j], tokens[i]
			case 3:
				tokens = slices.Insert(tokens, i, pool[r.IntN(len(pool))])
			case 4:
				tokens[i] = pool[r.IntN(len(pool))]
			case 5:
				tokens = tokens[:i]
			}

			if len(tokens) == 0 {
				break
			}
		}

		p.tokens(name+" with tokens changed", text, pipeList(tokens))
	}
}

// l3Generator writes random programs of the grammar, well formed but for what the parser is left to refuse.
type l3Generator struct {
	r *rand.Rand
}

func (g l3Generator) pick(s ...string) string {
	return s[g.r.IntN(len(s))]
}

func (g l3Generator) list(n int, f func() string) string {
	items := make([]string, g.r.IntN(n)+1)
	for i := range items {
		items[i] = f()
	}

	return strings.Join(items, ", ")
}

func (g l3Generator) typ(depth int) string {
	if depth > 3 {
		return g.pick("Int", "Str", "a", "m.T", "~")
	}

	next := func() string { return g.typ(depth + 1) }

	switch g.r.IntN(9) {
	case 0:
		return next() + " -> " + next()
	case 1:
		return "[" + next() + "]"
	case 2:
		return "(" + g.list(3, next) + ")"
	case 3:
		return g.pick("Option", "Map", "Result", "T", "m.T") + " " + next() + g.pick("", " b")
	default:
		return g.pick("Int", "Str", "Bool", "a", "b", "T", "m.T", "~")
	}
}

func (g l3Generator) pattern(depth int) string {
	if depth > 3 {
		return g.pick("~", "x", "_", "1", "-1", "\"s\"", "'c'", "None", "m.C", "[]")
	}

	next := func() string { return g.pattern(depth + 1) }

	switch g.r.IntN(14) {
	case 12:
		return "(" + next() + ") as " + g.pick("w", "_", "x")
	case 13:
		return next() + " as " + g.pick("w", "v")
	case 0:
		return next() + " :: " + next()
	case 1:
		return "[" + g.list(3, next) + "]"
	case 2:
		return "(" + g.list(3, next) + ")"
	case 3:
		return g.pick("Some", "C", "m.C") + " " + next() + g.pick("", " y")
	case 4:
		return g.pick("P", "m.P") + " { " + g.list(3, func() string { return g.pick("x", "y = "+next()) }) + " }"
	case 5:
		return next() + " | " + next()
	default:
		return g.pick("x", "y", "_", "1", "-2", "\"s\"", "'c'", "None", "m.C", "True", "[]")
	}
}

// block is what follows =, => and the like, at a level of indentation: an expression on the line, or lines below.
func (g l3Generator) block(depth, indent int) string {
	if depth > 3 || g.r.IntN(2) == 0 {
		return " " + g.expr(depth+1, indent)
	}

	tabs := strings.Repeat("\t", indent+1)

	var b strings.Builder

	for range g.r.IntN(3) {
		b.WriteString("\n" + tabs + "let " + g.pattern(2) + " =" + g.block(depth+1, indent+1))
	}

	b.WriteString("\n" + tabs + g.expr(depth+1, indent+1))

	return b.String()
}

func (g l3Generator) expr(depth, indent int) string {
	if depth > 4 {
		return g.pick("x", "1", "\"s\"", "'c'", "m.y", "C", "m.C", "p.f", "-x", "-1", "[]", "(x)")
	}

	next := func() string { return g.expr(depth+1, indent) }
	tabs := strings.Repeat("\t", indent)

	switch g.r.IntN(22) {
	case 20, 21:
		return next() + " is " + g.pattern(1) + g.pick("", "", " and "+next(), " is x", " == 1")
	case 0:
		return next() + " " + g.pick("+", "-", "*", "/", "%", "::", "++", "..", "|>", "==", "!=", "<", "<=", ">", ">=", "and", "or") + " " + next()
	case 1:
		return next() + " " + next() + g.pick("", " "+next(), "?")
	case 2:
		return "(" + g.list(3, next) + ")"
	case 3:
		return "[" + g.list(3, next) + g.pick("]", ", ]")
	case 4:
		return g.pick("P", "m.P") + " { " + g.list(3, func() string { return g.pick("x", "y = "+next()) }) + " }"
	case 5:
		return "{ " + next() + " with " + g.list(2, func() string { return g.pick("x", "y = "+next()) }) + " }"
	case 6:
		return "\\" + g.pick("x", "x y", "(a, b)", "_") + " ->" + g.block(depth, indent)
	case 7:
		return "(\\x ->\n" + tabs + "\t" + g.expr(depth+1, indent+1) + ")"
	case 8:
		return "if " + next() + " then" + g.block(depth, indent) + g.pick(" else", "\n"+tabs+"else") + g.block(depth, indent)
	case 9:
		var b strings.Builder

		b.WriteString("match " + next())

		for range 1 + g.r.IntN(3) {
			b.WriteString("\n" + tabs + "\t" + g.pattern(1))

			if g.r.IntN(5) == 0 {
				b.WriteString("\n" + tabs + "\t| " + g.pattern(2))
			}

			b.WriteString(g.pick("", "", " if x", " if "+next()) + " =>" + g.block(depth, indent+1))
		}

		return b.String()
	case 10:
		return "-" + g.pick("x", "p.f", "(x + 1)")
	default:
		return g.pick("x", "y", "f", "1", "0", "\"s\"", "'c'", "m.y", "C", "Some", "None", "m.C", "p.f", "p.f.g", "(f x)?", "x?")
	}
}

func (g l3Generator) declaration() string {
	pub := g.pick("", "", "pub ", "pub(all) ")
	vars := g.pick("", " a", " a b")

	switch g.r.IntN(10) {
	case 0:
		return "use " + g.pick("list", "a/b", "a/b/c") + g.pick("", " as z")
	case 1:
		return pub + "type T" + vars + " =" + g.pick(" ", "\n\t| ") + g.list(3, func() string { return "C" + g.pick("", " "+g.typ(3), " a ("+g.typ(1)+") [b]") })
	case 2:
		return pub + "type P" + vars + " = { " + g.list(3, func() string { return "f : " + g.typ(1) }) + " }"
	case 3:
		return pub + "alias A" + vars + " = " + g.typ(1)
	case 4:
		return "test " + g.expr(1, 0) + g.pick("", " fuel 100")
	case 5:
		return "test" + g.block(1, 0) + g.pick("", " fuel 100")
	case 6:
		return "test for " + g.list(3, func() string { return "x : " + g.typ(2) }) + "\n\t" + g.expr(2, 1) + g.pick("", " fuel 100", "\n\tfuel 100")
	default:
		name := g.pick("f", "g", "h")
		constraints := g.pick("", "", "Ord a. ", "Eq a, Key b. ")
		params := g.pick("", " x", " x y", " (a, b)", " _ (Some z)", " P { x }", " [a] 1")
		other := name

		if g.r.IntN(20) == 0 {
			other = "other"
		}

		return pub + name + " : " + constraints + g.typ(0) + "\n" + other + params + " =" + g.block(0, 0)
	}
}

func (g l3Generator) program() string {
	var b strings.Builder

	for range 1 + g.r.IntN(5) {
		b.WriteString(g.declaration() + "\n" + g.pick("", "\n", "; c\n"))
	}

	return b.String()
}

// A message for each of the parser's mistakes, by the text that causes it.
var l3ParseMistakes = []string{
	"f : Int\n", "f : Int\ng : Int\n", "f : Int\ng = 1\n", "f = 1\n", "x\n", "1\n", "pub use a\n", "pub(all) use a\n", "pub(all) alias A = Int\n", "pub(all) f : Int\nf = 1\n",
	"pub(x) type T = A\n", "pub(1) type T = A\n", "use 1\n", "use a/1\n", "use a as 1\n", "use a b\n", "type t = A\n", "type T A\n", "type T = a\n", "type T = A =\n", "type T = { X : Int }\n", "type T = { x Int }\n", "type T = { x : Int )\n",
	"alias A = 1\n", "alias A = ()\n", "alias A = [Int)\n", "alias A = Int Int\nalias B = a a\n", "f : Ord a x\n", "f : Ord a, Eq b Int\n", "f : Ord a, b. Int\n", "f : Ord a, Int\n",
	"f : Int\nf 1x\n", "f : Int\nf +\n", "pub(all x) type T = A\n", "f : Int\nf = then\n", "f : Int\nf =\n\tlet x = 1\n", "f : Int\nf =\n\tlet x = 1 =\n", "f : Int\nf =\n\t1\n\t2\n", "f : Int\nf =\n\t1 =\n", "f : Int\nf = 1 =\n",
	"f : Int\nf = if a b\n", "f : Int\nf = if a then b\n", "f : Int\nf = match a\n", "f : Int\nf = match a\n\tx -> 1\n", "f : Int\nf = match a\n\tx 1\n", "f : Int\nf = match a\n\tx => 1 =\n", "f : Int\nf = match a\n\t| x => 1\n", "f : Int\nf = match a\n\tx =>\n\t\t1\n\t\t| y => 1\n",
	"f : Int\nf = \\ -> 1\n", "f : Int\nf = \\x 1\n", "f : Int\nf = 1 < 2 < 3\n", "f : Int\nf = -g 1\n", "f : Int\nf = -g?\n", "f : Int\nf = g \\x -> x\n", "f : Int\nf = a . b\n", "f : Int\nf = a.B\n", "f : Int\nf = a.1\n", "f : Int\nf = m.f.1\n",
	"f : Int\nf = ()\n", "f : Int\nf = (1 2 ]\n", "f : Int\nf = [1 )\n", "f : Int\nf = -\n", "f : Int\nf = - x\n", "f : Int\nf = (- x)\n", "f : Int\nf = { x }\n", "f : Int\nf = { x with 1 }\n", "f : Int\nf = P { x 1 }\n",
	"f : Int\nf () = 1\n", "f : Int\nf = match a\n\t() => 1\n", "f : Int\nf = match a\n\t+ => 1\n", "f : Int\nf = match a\n\t{ => 1\n",
	"f : Int\nf = match a\n\tx :: r as y => 1\n", "f : Int\nf = match a\n\t1 as y | 2 => 1\n", "f : Int\nf = match a\n\t1 as y\n\t| 2 => 1\n", "f : Int\nf x as y = 1\n",
	"f : Int\nf = a is b is c\n", "f : Int\nf = a == b is c\n", "f : Int\nf = a is +\n", "f : Int\nf = a is B |\n",
	"test for x : a\n\tTrue\n", "test for x : T a\n\tTrue\n", "test for x : Int True\n", "test for x : Int\nTrue\n", "test for 1\n", "test for x Int\n", "test 1 =\n", "test\n",
}

func (p *l3Parsing) kinds() []string {
	p.workers.wait()

	position := regexp.MustCompile(`^line \d+, column \d+: `)
	found := map[string]bool{}

	for m := range p.messages {
		found[position.ReplaceAllString(m, "")] = true
	}

	var out []string

	for m := range found {
		out = append(out, m)
	}

	slices.Sort(out)

	return out
}

// Each of the parser's messages is given, by both.
func TestL3ParseInL3Messages(t *testing.T) {
	t.Parallel()

	p := newL3Parsing(t)

	for _, text := range l3ParseMistakes {
		p.text("mistake", text)
	}

	said := strings.Join(p.kinds(), "\n")

	for _, want := range []string{
		"this | continues no pattern", "as follows a pattern that needs no brackets", "expected a name", "expected a capitalized name", "expected a type", "expected a pattern", "expected a value, but found -", "expected a value,", "expected , or ", "expected a new line after the let", "expected the end of the line", "expected the end of the arm", "expected the end of the declaration",
		"expected arms on the lines below", "expected a parameter,", "expected a parameter or =", "expected all", "expected a declaration", "expected Ord, Eq or Key", "expected then", "expected else", "expected =>", "expected ->", "expected with", "expected )", "expected ]", "expected .", "expected :", "expected =",
		"a block ends in an expression", "a block is any number of lets", "an arm uses =>", "comparisons do not chain", "- negates only", "- binds before ?", "put brackets round a lambda", "a . reads a field",
		"a property's types cannot hold", "the body of a property", "has a signature but no definition", "has no signature", "pub(all) is for types", "pub goes on",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("no text gives %q; given:\n%s", want, said)
		}
	}
}

// P10_L3PARSE_FULL=1 runs the whole sweep.
func TestL3ParseInL3(t *testing.T) {
	t.Parallel()

	p := newL3Parsing(t)
	sources := repoSources(t)

	// whole is how many of the tests' strings are skipped between two that are parsed as they are.
	whole, every, cuts, mutations, generated := 8, 256, 2, 2, 100
	if os.Getenv("P10_L3PARSE_FULL") != "" {
		whole, every, cuts, mutations, generated = 1, 1, 60, 30, 20000
	}

	var names []string

	for name := range sources {
		names = append(names, name)
	}

	slices.Sort(names)

	// Tokens to put into others: those of a text that has every kind.
	poolText := "use a/b as c\npub(all) type T = { x : Int } | A [a]\nf : Ord a. a -> a\nf x = if x then match x\n\t_ | 1 :: \"s\" => -x?\n\t\\y -> { y with z = m.C.d }\n\ttest for fuel 3 let and or . .. ++ :: < == |> ( ) ] }\n"

	v, ok := p.lexed("f : Int\nuse as type alias pub test if then else match let and or with x y X 1 \"s\" fuel for Ord Int ( ) [ ] { } , . : ? \\ | -> => = + - * / % :: ++ .. == != < <= > >= |> -x\n\ty\n\t\tz\n")
	if !ok {
		t.Fatal("the pool of tokens has no tokens")
	}

	pool := listItems(v)
	r := rand.New(rand.NewPCG(3, 4))

	p.text("pool", poolText)

	for n, name := range names {
		text := sources[name]

		if n%whole == 0 || strings.HasSuffix(name, ".l3") {
			p.text(name, text)
		}

		// Every L3 file, and one in every few of the tests' strings.
		if n%every != 0 && !strings.HasSuffix(name, ".l3") {
			continue
		}

		// Outside the whole sweep, long files are only read as they are.
		if every > 1 && len(text) > 3000 {
			continue
		}

		for range cuts {
			if len(text) == 0 {
				break
			}

			i := r.IntN(len(text))
			for !utf8.RuneStart(text[i]) {
				i--
			}

			p.text(name+" truncated", text[:i])
		}

		p.mutatedTokens(r, name, text, pool, mutations)

		lines := strings.SplitAfter(text, "\n")

		for range mutations {
			changed := slices.Clone(lines)
			i := r.IntN(len(changed))

			switch r.IntN(4) {
			case 0:
				changed = slices.Delete(changed, i, i+1)
			case 1:
				changed = slices.Insert(changed, i, changed[r.IntN(len(changed))])
			case 2:
				changed[i] = "\t" + changed[i]
			case 3:
				changed[i] = strings.TrimPrefix(changed[i], "\t")
			}

			p.text(name+" with a line changed", strings.Join(changed, ""))
		}
	}

	p.workers.wait()
	before := p.parsed
	g := l3Generator{rand.New(rand.NewPCG(5, 6))}

	for i := range generated {
		text := g.program()
		name := "generated " + strconv.Itoa(i)

		p.text(name, text)
		p.text(name+" mutated", mutate(r, text))
		p.mutatedTokens(r, name, text, pool, 3)
	}

	for range generated {
		p.text("lines", randomLines(r))
		p.text("random", randomText(r, r.IntN(40)))
	}

	p.workers.wait()
	t.Logf("%d texts and token lists parsed, %d refused with %d kinds of message, %d refused by the lexer; %d parsed before the generated ones", p.parsed, p.refused, len(p.kinds()), p.unlexed, before)
}

func FuzzL3Parse(f *testing.F) {
	for _, text := range l3ParseMistakes {
		f.Add(text)
	}

	g := l3Generator{rand.New(rand.NewPCG(7, 8))}

	for range 40 {
		f.Add(g.program())
	}

	p := newL3Parsing(f)

	f.Fuzz(func(t *testing.T, text string) {
		if utf8.ValidString(text) && len(text) < 4000 {
			p.t = t
			p.text("fuzz", text)
			p.workers.wait()
		}
	})
}

// A program that nests deeply must end the same way in both: the machine limits how deep a run goes, and the two stages need not use the same depth for one level of the source.
func TestL3ParseInL3Depth(t *testing.T) {
	t.Parallel()

	p := newL3Parsing(t)

	deep := func(open, close string, n int) string {
		return "f : Int\nf = " + strings.Repeat(open, n) + "1" + strings.Repeat(close, n) + "\n"
	}

	for _, shape := range [][2]string{{"(", ")"}, {"[", "]"}, {"", " + 1"}, {"", " :: x"}, {"x or ", ""}} {
		source, err := pipeSource(deep(shape[0], shape[1], 2000))
		if err != nil {
			t.Fatal(err)
		}

		tokens := RunBody(p.lex, source, Unlimited).Value.(*Con).Payload

		sameResult(t, p.old, p.new, "deep "+shape[0]+shape[1], "", tokens)
	}

	// These take ten seconds, so they are part of the whole sweep. tail_test.go holds what they found.
	if os.Getenv("P10_L3PARSE_FULL") == "" {
		return
	}

	// Long, where the parser loops: these pass only if both loop in tail calls. The second did not while a ? cost the calls beside it their tail position.
	for name, text := range map[string]string{
		"a long sum": deep("", " + 1", 64000),
		"many declarations": strings.Repeat("f : Int\nf = 1\n", 20000),
	} {
		tokens, ok := p.lexed(text)
		if !ok {
			t.Fatal(name, "has no tokens")
		}

		if _, ok := sameResult(t, p.old, p.new, name, "", tokens); !ok {
			t.Error(name, "is refused")
		}
	}
}
