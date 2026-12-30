package fast

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// The L3 compiler written in L3 (../l3/compiler3/) so far is its first stage, the tokenizer and layout. It is used only here: p10 compiles with the stages in L2. The stage is held against ../l3/compiler/lex.l2, whose values it must give exactly, since the L2 parser reads them. No adapter is needed: an L3 constructor, tuple, list, Str, Bool and Result are laid out as L2's are, and the types of ../l3/compiler3/token.l3 are declared in the order of ../l3/compiler/ast.l2's.

const l3Compiler3 = "../l3/compiler3/"

// l3Function is the function that a file of a compiled program defines at the top level, as a program of its own, which takes its one argument as a stage takes its input. The module keeps no names, so it is found by the line of its signature, which is the line the machine keeps for it.
func l3Function(c *L3Compiled, load Loader, file, name string) (*Program, error) {
	text, _ := load(file)
	line := 0

	for i, s := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimPrefix(s, "pub "), name+" :") {
			line = i + 1
		}
	}

	var found []*Def

	for _, d := range c.Program.Defs {
		if f, l := c.Place(d); f == file && l == line && d.Arity == 1 {
			found = append(found, d)
		}
	}

	if len(found) != 1 {
		return nil, fmt.Errorf("%s: %d functions on line %d of %s", name, len(found), line, file)
	}

	return &Program{
		Defs: c.Program.Defs,
		Entry: found[0].Index,
	}, nil
}

// l3Built holds each stage that l3Stage has built, so that the tests that run a stage compile it once between them.
var l3Built sync.Map

// l3Stage is a stage as the L2 compiler's sources give it and as ../l3/compiler3 does: the function of that name, in the file of that name.
func l3Stage(t testing.TB, name string) (old, new *Program) {
	t.Helper()

	// What runs a stage written in L3 compares it with the one in L2, which takes long.
	if testing.Short() {
		t.Skip("differential: not run with -short")
	}

	build, _ := l3Built.LoadOrStore(name, sync.OnceValues(func() ([2]*Program, error) {
		stages, err := L3Stages()
		if err != nil {
			return [2]*Program{}, err
		}

		l2, err := SeedStages()
		if err != nil {
			return [2]*Program{}, err
		}

		new, err := l3InL3Stage(stages, l2, name)

		return [2]*Program{stages[name], new}, err
	}))

	both, err := build.(func() ([2]*Program, error))()
	if err != nil {
		t.Fatal(err)
	}

	return both[0], both[1]
}

// l3InL3Stage is the stage of ../l3/compiler3 with this name, compiled by these stages.
func l3InL3Stage(stages, l2 Stages, name string) (*Program, error) {
	load := FileLoader(l3Compiler3)

	c, err := CompileL3(stages, l2, load, name+".l3")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}

	return l3Function(c, load, name+".l3", name)
}

// sameResult runs two versions of a stage on one input, and reports whether they gave Ok or an error message. They must give the same bytes; when they do not, the test fails and the value is nil. It may be called from any goroutine.
func sameResult(t testing.TB, old, new *Program, name, text string, input Value) (Value, bool) {
	t.Helper()

	run := func(p *Program) (Outcome, []byte) {
		o := RunBody(p, input, Unlimited)
		if o.Status != "value" {
			return o, nil
		}

		b, err := EncodeValue(o.Value)
		if err != nil {
			t.Error(err)
		}

		return o, b
	}

	a, ab := run(old)
	b, bb := run(new)

	if a.Status != b.Status || a.Message != b.Message || !bytes.Equal(ab, bb) {
		t.Errorf("%s: %q\nin L2: %s %s %s\nin L3: %s %s %s", name, text, a.Status, a.Message, l3Shown(a.Value), b.Status, b.Message, l3Shown(b.Value))

		return nil, false
	}

	if a.Status != "value" {
		t.Errorf("%s: %q: both %s %s", name, text, a.Status, a.Message)

		return nil, false
	}

	con := a.Value.(*Con)

	return con.Payload, con.Tag == 0
}

// l3Shown is a stage's result for a failure's message: an error's text, or else the value.
func l3Shown(v Value) string {
	if con, ok := v.(*Con); ok && con.Tag == 1 {
		return pipeText(con.Payload)
	}

	if v == nil {
		return ""
	}

	return FormatValue(v)
}

// sameTokens runs both lexers on a text, and reports whether they gave tokens or an error message.
func sameTokens(t testing.TB, old, new *Program, name, text string) bool {
	t.Helper()

	source, err := pipeSource(text)
	if err != nil {
		t.Error(err)

		return false
	}

	_, ok := sameResult(t, old, new, name, text, source)

	return ok
}

// repoSources are the sources of every L3 file of the prototype, and every string of the Go tests here, which hold the sources of the error cases.
func repoSources(t testing.TB) (sources map[string]string) {
	t.Helper()

	sources = map[string]string{}

	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".l3" {
			return err
		}

		b, err := os.ReadFile(path)
		sources[path] = string(b)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	tests, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range tests {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}

		n := 0

		ast.Inspect(f, func(node ast.Node) bool {
			if lit, ok := node.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil && utf8.ValidString(s) {
					n++
					sources[path+" string "+strconv.Itoa(n)] = s
				}
			}

			return true
		})
	}

	return sources
}

// Pieces that the random texts are made of: what the tokenizer or the layout treats apart from other characters.
var lexPieces = []string{
	" ", " ", " ", "\t", "\t", "\n", "\n", "\n", "\r", ";", "\"", "'", "\\", "(", ")", "[", "]", "{", "}",
	"\\x ->", "->", "=>", "-", "--", "+", "++", "*", "/", "%", "::", ":", "..", ".", "==", "=", "!=", "!", "<", "<=", ">", ">=", "|>", "|", ",", "?", "#", "@", "_",
	"a", "x", "B", "n", "t", "r", "0", "1", "99999999999999999999", "use", "as", "is", " is ", "~", "and", "or", "if", "match", "é", "😀", "\x00",
}

func randomText(r *rand.Rand, n int) string {
	var b strings.Builder

	for range n {
		switch r.IntN(40) {
		case 0:
			c := rune(r.IntN(utf8.MaxRune + 1))
			if utf8.ValidRune(c) {
				b.WriteRune(c)
			}
		case 1:
			b.WriteByte(byte(r.IntN(128)))
		default:
			b.WriteString(lexPieces[r.IntN(len(lexPieces))])
		}
	}

	return b.String()
}

// randomLines is lines of odd indentation, with brackets and lambdas that open and close blocks.
func randomLines(r *rand.Rand) string {
	starts := []string{"", "", "", "+ ", "- ", "-", "|> ", "and ", "| ", ") ", "] ", "; "}
	middles := []string{"a", "a", "f x", "1", "match y", "_ => 0", "let z = 1", "(", "[", "{", ")", "]", "}", "f (g", "\"s", "'c'"}
	ends := []string{"", "", "", "", " \\x ->", " (\\x ->", " (\\x y -> ; c", " [\\a ->", " \\x", " ->", ")", " )", "]", " +", ",", " ", "\r"}

	var b strings.Builder

	for range 1 + r.IntN(14) {
		b.WriteString(strings.Repeat("\t", r.IntN(5)))

		if r.IntN(25) == 0 {
			b.WriteString(strings.Repeat(" ", 1+r.IntN(3)))
		}

		b.WriteString(starts[r.IntN(len(starts))])
		b.WriteString(middles[r.IntN(len(middles))])
		b.WriteString(ends[r.IntN(len(ends))])
		b.WriteString("\n")
	}

	return b.String()
}

// mutate changes a few places of a text: something is put in, taken out or doubled.
func mutate(r *rand.Rand, text string) string {
	runes := []rune(text)

	for range 1 + r.IntN(4) {
		i := r.IntN(len(runes) + 1)
		j := min(len(runes), i+r.IntN(4))

		var in []rune

		switch r.IntN(3) {
		case 0:
			in = []rune(lexPieces[r.IntN(len(lexPieces))])
			j = i
		case 1:
			in = []rune(lexPieces[r.IntN(len(lexPieces))])
		}

		runes = append(runes[:i:i], append(in, runes[j:]...)...)
	}

	return string(runes)
}

// P10_L3LEX_FULL=1 runs the whole sweep.
func TestL3LexInL3(t *testing.T) {
	t.Parallel()

	old, new := l3Stage(t, "lex")
	sources := repoSources(t)

	var tokens, errs int

	// The whole sweep takes a minute, so it is asked for.
	whole, every, cuts, mutations, random := 4, 256, 4, 2, 300
	if os.Getenv("P10_L3LEX_FULL") != "" {
		whole, every, cuts, mutations, random = 1, 1, 60, 10, 20000
	}

	w := newWorkers()
	defer w.wait()

	check := func(name, text string) {
		w.do(func() {
			ok := sameTokens(t, old, new, name, text)

			w.mu.Lock()
			defer w.mu.Unlock()

			if ok {
				tokens++
			} else {
				errs++
			}
		})
	}

	r := rand.New(rand.NewPCG(1, 2))

	var names []string

	for name := range sources {
		names = append(names, name)
	}

	// The order of a map is not the same from run to run, and the random texts should be.
	slices.Sort(names)

	checked := 0

	for n, name := range names {
		if n%whole == 0 || strings.HasSuffix(name, ".l3") {
			check(name, sources[name])
			checked++
		}
	}

	for n, name := range names {
		text := sources[name]

		// Every L3 file, and one in every few of the tests' strings.
		if n%every != 0 && !strings.HasSuffix(name, ".l3") {
			continue
		}

		// Outside the whole sweep, long files are only read as they are.
		if every > 1 && len(text) > 3000 {
			continue
		}

		// Every prefix of a short source, and some of a long one.
		if len(text) <= 10*cuts {
			for i := range text {
				check(name+" truncated", text[:i])
			}
		} else {
			for range cuts {
				i := r.IntN(len(text))
				for !utf8.RuneStart(text[i]) {
					i--
				}

				check(name+" truncated", text[:i])
			}
		}

		// A mutation of part of a long source is as good as one of all of it, and quicker.
		for range mutations {
			part := []rune(text)
			if len(part) > 500 {
				start := r.IntN(len(part) - 500)
				part = part[start : start+500]
			}

			check(name+" mutated", mutate(r, string(part)))
		}
	}

	for range random {
		check("random", randomText(r, r.IntN(40)))
	}

	for range random {
		check("lines", randomLines(r))
	}

	w.wait()
	t.Logf("%d sources as they are; %d texts in all, %d with tokens and %d with an error", checked, tokens+errs, tokens, errs)
}

// Every message the tokenizer has is given by at least one text, and both stages give it.
func TestL3LexInL3Messages(t *testing.T) {
	t.Parallel()

	old, new := l3Stage(t, "lex")

	for _, text := range []string{
		"  a", "f =\n\t\ta\n\tb", "(", ")", "  \n f", "\"a", "'a\n", "\"\\q\"", "\"ab\\", "''", "'ab'", "1a", "-1a", "#", "a!", "a-b", "a+b", "a- b",
		"f (\\x ->\n\tx)", "f =\n\tg (\\x ->\n\t\tx\n\t1)", "f =\n  1", "a\r\n\t\"\\n\\t\\r\\0\\'\\\"\\\\\" '\\'' -x (-1) [-y] a -b", "use a/b\nx = a / b", "a ; c", "",
		"(a,b)", "[1,\r\n2,\t3]", "a ;", "a;", "; c\n  ; d\na", "[\n  ; c\n\t; d\n]", "[1 ;\n]", "f (\\x -> ; c\n\tx)", "\";\" ';'", "a +; c", "a -;c", "a ,; c", "a ,b", ",", "~", "a~b", "-~", "a -~", "~~", "a ~ b", "a is(b)", "a is b", "a\n\tis b", "is", "a .is", "a,", "a,;", "\",\" ',' ; ,x",
	} {
		sameTokens(t, old, new, "message", text)
	}
}

func FuzzL3Lex(f *testing.F) {
	for name, text := range repoSources(f) {
		if strings.HasSuffix(name, ".l3") && len(text) < 2000 {
			f.Add(text)
		}
	}

	old, new := l3Stage(f, "lex")

	f.Fuzz(func(t *testing.T, text string) {
		if utf8.ValidString(text) && len(text) < 4000 {
			sameTokens(t, old, new, "fuzz", text)
		}
	})
}
