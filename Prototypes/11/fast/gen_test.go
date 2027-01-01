package fast

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"proto11/fast/machine"
)

type (
	// A part of the syntax as a tree that can be changed: a constructor or record of a type of ast.l3, a tuple, a list, or an Int or Str.
	l3Node struct {
		kind string
		tag int
		kids []*l3Node
		atom machine.Value
	}

	// l3Pool is the parts of programs to put into others, by kind.
	l3Pool map[string][]*l3Node
)

// The declarations that every generated program starts with.
const l3GenPreamble = `use int
use list
use map
use option
use str

pub(all) type Shape =
	| Circle Int
	| Rect Int Int
	| Named Str Shape

pub(all) type P a = {
	x : a,
	y : Int,
}

pub alias Items = [Int]

pub point : P Int
point = P {
	x = 1,
	y = 2,
}

pub same : Eq a. a -> a -> Bool
same a b = a == b

pub pick : Bool -> a -> a -> a
pick c a b = if c then a else b

pub step : Int -> Int -> Int
step k n = n + k

pub tick : Int -> Int -> (Int, Int)
tick k n = (n, n + k)

pub even : Int -> Int -> Result Int Str
even k n = if n % 2 == 0 then Ok (n + k) else Err "odd"

pub one : Positive
one = 1

pub seven : Positive
seven = 7

pub zero : Natural
zero = 0

pub minus : NonZero
minus = -1

pub const eight = 8

`

var (
	l3GenTypes = []string{
		"Int",
		"Str",
		"Bool",
		"[Int]",
		"Shape",
		"P Int",
		"(Int, Str)",
		"Option Int",
		"Result Int Str",
		"Int -> Int",
		"Items",
		"[[Str]]",
		"Map Str Int",
		"~",
		"Result ~ Str",
		"Positive",
		"Natural",
		"NonZero",
	}
	// The records of ast.l3 that are not the one value of a constructor, whose fields are read in the same way. The declarations that hold one record are among them.
	l3Records = map[string]string{
		"AliasDecl": "(i s [s] Syn i)",
		"Arm": "(Pat [Expr] Expr i)",
		"ConstDecl": "(i s i i)",
		"Def": "(i s [(s s i)] Syn [Pat] Expr i)",
		"TestDecl": "([(s Syn i)] Expr i)",
		"TypeDecl": "(i s [s] TBody i)",
	}
	// The values of each constructor of the types of ast.l3, in order: i is an Int, s a Str, a name of a type, [x] a list and (x y) a tuple; o is an Option, which is carried as it is.
	l3Syntax = map[string][]string{
		"Decl": {"s s i", "TypeDecl", "AliasDecl", "Def", "TestDecl", "ConstDecl"},
		"Expr": {
			"i i",
			"i i",
			"s i",
			"s i",
			"s s i",
			"s s i",
			"[Expr] i",
			"[Expr] i",
			"Expr [Expr] i",
			"s Expr Expr i",
			"Expr i",
			"Expr s i",
			"s s [(s Expr i)] i",
			"Expr [(s Expr i)] i",
			"[Pat] Expr i",
			"Pat Expr Expr i",
			"Expr Expr Expr i",
			"Expr [Arm] i",
			"Expr Pat i",
			"s i",
			"Expr i",
			"Expr Expr i",
			"[Expr] i",
			"[(s Expr i)] i",
			"Expr s Expr s Expr i i",
			"Expr Expr i",
			"i",
			"Expr i",
			"Expr i",
			"i",
		},
		"Pat": {
			"i",
			"s i",
			"i i",
			"i i",
			"s i",
			"[Pat] i",
			"[Pat] i",
			"Pat Pat i",
			"s s [Pat] i",
			"s s [(s Pat i)] i",
			"[Pat] i",
			"Pat s i",
			"Pat i",
			"s Pat i",
			"Pat Pat i",
		},
		"Syn": {"s i", "s s [Syn] i", "Syn i", "[Syn] i", "Syn Syn i"},
		"TBody": {"[(s [Syn] i)]", "[(s Syn i)]"},
	}
	// Pieces that the random texts are made of: what the tokenizer or the layout treats apart from other characters.
	lexPieces = []string{
		" ",
		" ",
		" ",
		"\t",
		"\t",
		"\n",
		"\n",
		"\n",
		"\r",
		";",
		`"`,
		"'",
		`\`,
		"(",
		")",
		"[",
		"]",
		"{",
		"}",
		`\x ->`,
		"const ",
		"->",
		"=>",
		"-",
		"--",
		"+",
		"++",
		"*",
		"/",
		"%",
		"::",
		":",
		"..",
		".",
		"==",
		"=",
		"!=",
		"!",
		"<",
		"<=",
		">",
		">=",
		"|>",
		"|",
		",",
		"?",
		"#",
		"@",
		" @x",
		" @st",
		"_",
		"`",
		"`{",
		"}`",
		"a",
		"x",
		"B",
		"n",
		"t",
		"r",
		"0",
		"1",
		"99999999999999999999",
		"use",
		"as",
		"is",
		" is ",
		"~",
		"and",
		"or",
		"if",
		"match",
		"é",
		"😀",
		"\x00",
	}
)

// l3Fields splits a list of types at the spaces outside brackets.
func l3Fields(s string) (out []string) {
	var depth, start int

	for i, r := range s + " " {
		switch r {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ' ':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}

	return out
}

func (g l3Generator) list(n int, f func() string) string {
	items := make([]string, g.r.IntN(n)+1)

	for i := range items {
		items[i] = f()
	}

	return strings.Join(items, ", ")
}

func (g l3Generator) pick(s ...string) string {
	return s[g.r.IntN(len(s))]
}

func (n *l3Node) clone() *l3Node {
	c := *n
	c.kids = make([]*l3Node, len(n.kids))

	for i, k := range n.kids {
		c.kids[i] = k.clone()
	}

	return &c
}

// l3Generator writes random programs of the grammar, well formed but for what the parser is left to refuse.
type l3Generator struct {
	r *rand.Rand
}

func (n *l3Node) value() machine.Value {
	if n.atom != nil {
		return n.atom
	}

	kids := make([]machine.Value, len(n.kids))

	for i, k := range n.kids {
		kids[i] = k.value()
	}

	switch {
	case n.kind[0] == '[':
		return machine.ListOf(kids...)
	case n.kind[0] == '(' || l3Records[n.kind] != "":
		return record(kids...)
	}

	return ctor(n.tag, kids...)
}

func (n *l3Node) walk(f func(*l3Node)) {
	f(n)

	for _, k := range n.kids {
		k.walk(f)
	}
}

func (p l3Pool) add(n *l3Node) {
	n.walk(func(k *l3Node) {
		if len(p[k.kind]) < 4_000 {
			p[k.kind] = append(p[k.kind], k)
		}
	})
}

func l3Read(kind string, v machine.Value) *l3Node {
	n := &l3Node{
		kind: kind,
	}

	switch {
	case kind == "i" || kind == "s" || kind == "o":
		n.atom = v
	case kind[0] == '[':
		for _, item := range listOf(v) {
			n.kids = append(n.kids, l3Read(kind[1:len(kind)-1], item))
		}
	case kind[0] == '(':
		types := l3Fields(kind[1 : len(kind)-1])

		for i, x := range fieldsOf(v, len(types)) {
			n.kids = append(n.kids, l3Read(types[i], x))
		}
	case l3Records[kind] != "":
		types := l3Fields(l3Records[kind][1 : len(l3Records[kind])-1])

		for i, x := range fieldsOf(v, len(types)) {
			n.kids = append(n.kids, l3Read(types[i], x))
		}
	default:
		n.tag, _ = tagOf(v)
		types := l3Fields(l3Syntax[kind][n.tag])

		for i, x := range valuesOf(v, len(types)) {
			n.kids = append(n.kids, l3Read(types[i], x))
		}
	}

	return n
}

func (t *l3Typed) bind(name, typ string) {
	t.vars = append(t.vars, {
		name: name,
		typ: typ,
	})
}

// binding is what is written where a name is bound, once its scope is made.
func (t *l3Typed) binding(name string) string {
	if t.used[name] {
		return name
	}

	return "_"
}

func (*l3Typed) canon(t string) string {
	if t == "Items" {
		return "[Int]"
	}

	return t
}

func (t *l3Typed) name() string {
	t.next++

	return fmt.Sprintf("v%d", t.next)
}

func (t *l3Typed) pick(s ...string) string {
	return s[t.r.IntN(len(s))]
}

func (g l3Generator) pattern(depth int) string {
	if depth > 3 {
		return g.pick("~", "x", "_", "1", "-1", `"s"`, "'c'", "None", "m.C", "[]")
	}

	switch next := func() string {
		return g.pattern(depth + 1)
	}; g.r.IntN(15) {
	case 14:
		return g.pick("x", "_", "w", "1", "(x)") + g.pick(" + 1", " + 1", " + 1", " + 2", "+1", " + x")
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
		return g.pick("P", "m.P") + " { " + g.list(3, func() string {
			return g.pick("x", "y = "+next())
		}) + " }"
	case 5:
		return next() + " | " + next()
	}

	return g.pick("x", "y", "_", "1", "-2", `"s"`, "'c'", "None", "m.C", "True", "[]")
}

func (t *l3Typed) typ() string {
	return l3GenTypes[t.r.IntN(len(l3GenTypes))]
}

func (g l3Generator) typ(depth int) string {
	if depth > 3 {
		return g.pick("Int", "Str", "a", "m.T", "~")
	}

	switch next := func() string {
		return g.typ(depth + 1)
	}; g.r.IntN(9) {
	case 0:
		return next() + " -> " + next()
	case 1:
		return "[" + next() + "]"
	case 2:
		return "(" + g.list(3, next) + ")"
	case 3:
		return g.pick("Option", "Map", "Result", "T", "m.T") + " " + next() + g.pick("", " b")
	}

	return g.pick("Int", "Str", "Bool", "a", "b", "T", "m.T", "~")
}

// use notes that a name is read.
func (t *l3Typed) use(name string) {
	t.used[name] = true

	delete(t.unread, name)
}

// leaf is a short expression of a type.
func (g *l3Typed) leaf(t string) string {
	var found []string

	for _, v := range g.vars {
		if g.canon(v.typ) == g.canon(t) {
			found = append(found, v.name)
		}
	}

	if len(found) > 0 && g.r.IntN(3) > 0 {
		name := g.pick(found...)

		g.use(name)

		return name
	}

	switch g.canon(t) {
	case "~":
		return "~"
	case "Result ~ Str":
		return g.pick("(Ok ~)", `(Err "no")`)
	case "Int":
		return g.pick("0", "1", "-2", "'c'", "7", "eight")
	case "Str":
		return g.pick(`""`, `"a"`)
	case "Bool":
		return g.pick("True", "False")
	case "[Int]":
		return g.pick("[]", "[1, 2]")
	case "[[Str]]":
		return g.pick("[]", `[["a"], []]`)
	case "Shape":
		return g.pick("(Shape.Circle 1)", "(Shape.Rect 1 2)")
	case "P Int":
		// A record takes lines, which a backtick string has none of.
		if g.quoting {
			return "point"
		}

		return g.pick("P { x = 1, y = 2\n}", "(P { y = 0, x = 3\n})")
	case "(Int, Str)":
		return `(1, "b")`
	case "Option Int":
		return g.pick("None", "(Some 1)")
	case "Result Int Str":
		return g.pick("(Ok 1)", `(Err "no")`, "(Ok (1 / 1))")
	case "Positive":
		return g.pick("one", "seven", "eight")
	case "Natural":
		return "zero"
	case "NonZero":
		return "minus"
	case "Int -> Int":
		return g.pick(`(\n -> n)`, `(pick True (\n -> n + 1) (\n -> n))`)
	}

	return "map.empty"
}

// marked writes a line or a let with a state mark, if there is a local it may be on.
func (t *l3Typed) marked(b *strings.Builder, tabs string) {
	var found []string

	for _, v := range t.vars {
		if v.typ == "Int" {
			found = append(found, v.name)
		}
	}

	if len(found) == 0 {
		return
	}

	n := t.pick(found...)

	t.use(n)

	// The line is written as a token, and as the line or as the same without @ once it is known whether the new value is read.
	t.marks++
	token := fmt.Sprintf("\x02%d\x02", t.marks)

	var with, without string

	switch {
	case t.r.IntN(3) == 0:
		m := t.name()
		with, without = fmt.Sprintf("let %s = tick 2 @%s", m, n), fmt.Sprintf("let (%s, _) = tick 2 %s", m, n)

		t.bind(m, "Int")
	case t.returns == "Result Int Str" && t.r.IntN(2) == 0:
		with, without = fmt.Sprintf("even 2 @%s ?", n), fmt.Sprintf("let _ = even 2 %s ?", n)
	default:
		with, without = fmt.Sprintf("step 1 @%s", n), fmt.Sprintf("let _ = step 1 %s", n)
	}

	fmt.Fprintf(b, "%s%s\n", tabs, token)

	t.lines[token], t.plain[token], t.unread[n] = with, without, token
}

// block is what follows =, => and the like, at a level of indentation: an expression on the line, or lines below.
func (g l3Generator) block(depth, indent int) string {
	if depth > 3 || g.r.IntN(2) == 0 {
		return " " + g.expr(depth+1, indent)
	}

	tabs := strings.Repeat("\t", indent+1)

	var b strings.Builder

	for range g.r.IntN(3) {
		b.WriteString("\n")
		b.WriteString(tabs)
		b.WriteString("let ")
		b.WriteString(g.pattern(2))
		b.WriteString(" =")
		b.WriteString(g.block(depth+1, indent+1))

		if g.r.IntN(6) == 0 {
			b.WriteString("\n")
			b.WriteString(tabs)
			b.WriteString(g.pick("", "let v = "))
			b.WriteString(g.pick("f @x", "f @x @y ?", "(x |> f @y)?"))
		}
	}

	b.WriteString("\n")
	b.WriteString(tabs)
	b.WriteString(g.expr(depth+1, indent+1))

	return b.String()
}

type l3Typed struct {
	r *rand.Rand
	// wrong is how often, in a thousand, a part is made of another type than the one wanted.
	wrong int
	// vars are the names in scope, with their types.
	vars []struct {
		name, typ string
	}
	funcs []struct {
		name string
		args []string
		result string
	}
	// returns is the result of the enclosing definition, for ?.
	returns string
	next int
	// quoting is whether the expression being made is in the braces of a backtick string.
	quoting bool
	// used are the names that have been read, and unread the marks whose new value has not been, by name: nothing may be unused. A mark's line is written as a token, and lines says what each stands for, plain what it is without @.
	used map[string]bool
	unread, lines, plain map[string]string
	marks int
}

func (g l3Generator) expr(depth, indent int) string {
	if depth > 4 {
		return g.pick("x", "1", `"s"`, "'c'", "m.y", "C", "m.C", "p.f", "-x", "-1", "[]", "(x)")
	}

	next := func() string {
		return g.expr(depth+1, indent)
	}

	switch tabs := strings.Repeat("\t", indent); g.r.IntN(25) {
	case 24:
		return "`" + g.pick("", "a ", `\{`) + "{" + next() + "}" + g.pick("", " b", "{x}") + "`"
	case 22, 23:
		call := g.pick("f @x", "f @x y", "f y @x @y", "x |> f @y")

		return g.pick("", "", "(") + call + g.pick("", "?", " ?", ")", ")?")
	case 20, 21:
		return next() + g.pick(" is ", " is not ") + g.pattern(1) + g.pick("", "", " and "+next(), " is x", " == 1")
	case 0:
		return next() + " " + g.pick("+", "-", "*", "/", "%", "::", "++", "..", "|>", "==", "!=", "<", "<=", ">", ">=", "and", "or") + " " + next()
	case 1:
		return next() + " " + next() + g.pick("", " "+next(), "?")
	case 2:
		return "(" + g.list(3, next) + ")"
	case 3:
		return "[" + g.list(3, next) + g.pick("]", ", ]")
	case 4:
		return g.pick("P", "m.P") + " { " + g.list(3, func() string {
			return g.pick("x", "y = "+next())
		}) + "\n}"
	case 5:
		return "{ " + next() + " with " + g.list(2, func() string {
			return g.pick("x", "y = "+next())
		}) + "\n}"
	case 6:
		return `\` + g.pick("x", "x y", "(a, b)", "_") + " ->" + g.block(depth, indent)
	case 7:
		return "(\\x ->\n" + tabs + "\t" + g.expr(depth+1, indent+1) + ")"
	case 8:
		return "if " + next() + " then" + g.block(depth, indent) + g.pick(" else", "\n"+tabs+"else") + g.block(depth, indent)
	case 9:
		var b strings.Builder

		b.WriteString("match ")
		b.WriteString(next())

		for range 1 + g.r.IntN(3) {
			b.WriteString("\n")
			b.WriteString(tabs)
			b.WriteString("\t")
			b.WriteString(g.pattern(1))

			if g.r.IntN(5) == 0 {
				b.WriteString("\n")
				b.WriteString(tabs)
				b.WriteString("\t| ")
				b.WriteString(g.pattern(2))
			}

			b.WriteString(g.pick("", "", " if x", " if "+next()))
			b.WriteString(" =>")
			b.WriteString(g.block(depth, indent+1))
		}

		return b.String()
	case 10:
		return "-" + g.pick("x", "p.f", "(x + 1)")
	}

	return g.pick("x", "y", "f", "1", "0", `"s"`, "'c'", "m.y", "C", "Some", "None", "m.C", "p.f", "p.f.g", "(f x)?", "x?")
}

// expr is an expression of a type on one line.
func (g *l3Typed) expr(t string, depth int) string {
	if g.r.IntN(1_000) < g.wrong {
		t = g.typ()
	}

	if depth > 3 {
		return g.leaf(t)
	}

	next := func(t string) string {
		return g.expr(t, depth+1)
	}

	switch g.r.IntN(12) {
	case 0:
		return "(if " + next("Bool") + " then " + next(t) + " else " + next(t) + ")"
	case 1:
		for _, i := range g.r.Perm(len(g.funcs)) {
			f := g.funcs[i]
			if g.canon(f.result) != g.canon(t) {
				continue
			}

			call := f.name

			for _, a := range f.args {
				call += " " + next(a)
			}

			return "(" + call + ")"
		}
	case 2:
		return "(pick " + next("Bool") + " " + next(t) + " " + next(t) + ")"
	case 3:
		if g.canon(t) != "Int -> Int" {
			n := g.name()
			of := g.typ()
			value := next(of)

			g.bind(n, of)

			body := next(t)
			g.vars = g.vars[:len(g.vars)-1]

			return `((\` + g.binding(n) + " -> " + body + ") " + value + ")"
		}
	}

	switch g.canon(t) {
	case "Positive":
		switch g.r.IntN(4) {
		case 0:
			return "(" + next("Positive") + g.pick(" + ", " * ") + next("Positive") + ")"
		case 1:
			return "(" + next("Natural") + " + " + next("Positive") + ")"
		}
	case "Natural":
		switch g.r.IntN(5) {
		case 0:
			return "(" + next("Natural") + g.pick(" + ", " * ") + next("Natural") + ")"
		case 1:
			return "(" + next("Int") + " % " + g.pick("seven", "7") + ")"
		case 2:
			return "(int.as_natural " + next("Positive") + ")"
		}
	case "NonZero":
		switch g.r.IntN(4) {
		case 0:
			return "(" + next("NonZero") + " * " + next("NonZero") + ")"
		case 1:
			return "(-" + next("Positive") + ")"
		}
	case "Int":
		switch g.r.IntN(6) {
		case 0:
			return "(" + next("Int") + g.pick(" + ", " - ", " * ") + next("Int") + ")"
		case 4:
			return "(" + next("Int") + g.pick(" / ", " % ") + g.pick("2", "-3", "100", "(int.as_non_zero 3)") + ")"
		case 5:
			// What int.value is given must say its own type: a number would be an Int.
			return "(int.value (int." + g.pick("as_natural", "as_non_zero") + " " + next("Positive") + "))"
		case 1:
			return "(" + next("P Int") + ").y"
		case 2:
			return "(list.sum " + next("[Int]") + ")"
		case 3:
			if g.returns == "Result Int Str" {
				return "(" + next("Result Int Str") + ")?"
			}

			if g.returns == "Option Int" {
				return "(" + next("Option Int") + ")?"
			}
		}
	case "Str":
		switch g.r.IntN(3) {
		case 0:
			return "(" + next("Str") + " .. " + next("Str") + ")"
		case 1:
			if !g.quoting {
				g.quoting = true

				defer func() {
					g.quoting = false
				}()

				return "`" + g.pick("", "a", `\{ `, "é") + "{" + next("Str") + "}" + g.pick("", " b", `\n`, `{"c"}`) + "`"
			}
		}
	case "Bool":
		switch of := g.pick("Int", "Str", "Int", "Shape", "[Int]", "(Int, Str)", "~"); g.r.IntN(6) {
		case 0:
			return "(" + next(of) + g.pick(" == ", " != ") + next(of) + ")"
		case 1:
			of = g.pick("Int", "Str")

			return "(" + next(of) + g.pick(" < ", " <= ", " > ", " >= ") + next(of) + ")"
		case 2:
			return "(" + next("Bool") + g.pick(" and ", " or ") + next("Bool") + ")"
		case 3:
			of = g.pick("Shape", "Option Int", "[Int]", "(Int, Str)")

			return "(" + next(of) + " is " + g.pick(map[string][]string{
				"(Int, Str)": {`(_, "a")`},
				"Option Int": {"None", "Some (1 | 2)"},
				"Shape": {"Shape.Circle _", "Shape.Rect 1 _ | Shape.Named _ _"},
				"[Int]": {"[]", "_ :: _", "[_, 1]"},
			}[of]...) + ")"
		case 4:
			return "(same " + next(of) + " " + next(of) + ")"
		}
	case "[Int]":
		switch g.r.IntN(5) {
		case 0:
			return "(" + next("Int") + " :: " + next("[Int]") + ")"
		case 1:
			return "(" + next("[Int]") + " ++ " + next("[Int]") + ")"
		case 2:
			return "(list.map " + next("Int -> Int") + " " + next("[Int]") + ")"
		case 3:
			return "(" + next("[Int]") + " |> list.sort)"
		}
	case "Shape":
		if g.r.IntN(2) == 0 {
			return "(Shape.Named " + next("Str") + " " + next("Shape") + ")"
		}
	case "P Int":
		if g.r.IntN(2) == 0 {
			base := next("P Int")
			// An update's base is on the line of its {.
			if strings.Contains(base, "\n") || g.quoting {
				base = "point"
			}

			if !g.quoting {
				return "{ " + base + " with " + g.pick("x = ", "y = ") + next("Int") + "\n}"
			}
		}
	case "Option Int":
		switch g.r.IntN(3) {
		case 0:
			return "(Some " + next("Int") + ")"
		case 1:
			return "(map.get " + next("Map Str Int") + " " + next("Str") + ")"
		}
	case "Map Str Int":
		return "(map.put " + next("Map Str Int") + " " + next("Str") + " " + next("Int") + ")"
	case "Int -> Int":
		n := g.name()

		g.bind(n, "Int")

		body := next("Int")
		g.vars = g.vars[:len(g.vars)-1]

		return `(\` + g.binding(n) + " -> " + body + ")"
	}

	return g.leaf(t)
}

// block is the lines of a body of type t, at an indentation: lets, and then an expression, a match or an if.
func (g *l3Typed) block(t string, indent, depth int) string {
	tabs := strings.Repeat("\t", indent)
	mark := len(g.vars)

	defer func() {
		g.vars = g.vars[:mark]
	}()

	var (
		b strings.Builder
		// The left sides of the lets, which are written once it is known what reads their names, and the marks made here.
		lefts []func(string) string
	)

	made := g.marks
	left := func(f func() string) string {
		token := fmt.Sprintf("\x01%d\x01", len(lefts))
		lefts = append(lefts, func(s string) string {
			return strings.Replace(s, token, f(), 1)
		})

		return token
	}
	finish := func() string {
		out := b.String()

		for _, f := range lefts {
			out = f(out)
		}

		// A mark made in this block whose new value nothing here reads is written without @.
		for name, token := range g.unread {
			var n int
			if fmt.Sscanf(token, "\x02%d", &n); n > made {
				g.lines[token] = g.plain[token]

				delete(g.unread, name)
			}
		}

		return out
	}

	for range g.r.IntN(3) {
		of := g.typ()
		value := g.expr(of, 1)

		// Now and then a state mark, on a local Int.
		if g.r.IntN(4) == 0 {
			g.marked(&b, tabs)
		}

		switch {
		case of == "(Int, Str)" && g.r.IntN(2) == 0:
			x, y := g.name(), g.name()

			fmt.Fprintf(&b, "%slet %s = %s\n", tabs, left(func() string {
				return "(" + g.binding(x) + ", " + g.binding(y) + ")"
			}), value)
			g.bind(x, "Int")
			g.bind(y, "Str")
		case of == "P Int" && g.r.IntN(2) == 0:
			// The fields' own names, where they mean nothing yet: a name may not be shadowed.
			x, y := "x", "y"
			punned := !slices.ContainsFunc(g.vars, func(v struct {
				name, typ string
			}) bool {
				return v.name == "x"
			})

			if !punned {
				x, y = g.name(), g.name()
			}

			delete(g.used, x)
			delete(g.used, y)

			whole := g.name()
			field := func(field, name string) string {
				if punned && g.used[name] {
					return field
				}

				return field + " = " + g.binding(name)
			}
			written := left(func() string {
				pattern := "P { " + field("x", x) + ", " + field("y", y) + " }"

				if g.used[whole] {
					pattern += " as " + whole
				}

				return pattern
			})

			fmt.Fprintf(&b, "%slet %s = %s\n", tabs, written, value)
			g.bind(x, "Int")
			g.bind(y, "Int")
			g.bind(whole, "P Int")
		default:
			n := g.name()

			fmt.Fprintf(&b, "%slet %s = %s\n", tabs, left(func() string {
				return g.binding(n)
			}), value)
			g.bind(n, of)
		}
	}

	if depth < 2 && g.r.IntN(3) == 0 {
		type arm struct {
			pattern string
			binds []string
		}

		of := g.pick("Shape", "Option Int", "[Int]", "(Int, Str)", "Bool", "Int", "~", "Result ~ Str", "Natural")

		fmt.Fprintf(&b, "%smatch %s\n", tabs, g.expr(of, 1))

		var arms []arm

		n := g.name()

		switch of {
		case "Shape":
			arms = {
				{
					pattern: "Shape.Circle " + n,
					binds: {n, "Int"},
				},
				{
					pattern: "Shape.Rect 0 " + n + " | Shape.Rect " + n + " _",
					binds: {n, "Int"},
				},
				{
					pattern: "Shape.Named " + n + " (Shape.Circle _)",
					binds: {n, "Str"},
				},
				{
					pattern: "Shape.Named _ " + n,
					binds: {n, "Shape"},
				},
			}
		case "Option Int":
			arms = {
				{
					pattern: "Some 0",
					binds: nil,
				},
				{
					pattern: "Some " + n,
					binds: {n, "Int"},
				},
				{
					pattern: "None",
					binds: nil,
				},
			}
		case "[Int]":
			arms = {
				{
					pattern: "[]",
					binds: nil,
				},
				{
					pattern: "[1]",
					binds: nil,
				},
				{
					pattern: n + " :: _ :: _",
					binds: {n, "Int"},
				},
				{
					pattern: "(_ :: _) as " + n,
					binds: {n, "[Int]"},
				},
			}
		case "(Int, Str)":
			arms = {
				{
					pattern: "(0, _)",
					binds: nil,
				},
				{
					pattern: `(_, "a")`,
					binds: nil,
				},
				{
					pattern: "(" + n + ", _)",
					binds: {n, "Int"},
				},
			}
		case "Bool":
			arms = {
				{
					pattern: "True",
					binds: nil,
				},
				{
					pattern: "False",
					binds: nil,
				},
			}
		case "~":
			arms = {
				{
					pattern: "~",
					binds: nil,
				},
			}
		case "Natural":
			arms = {
				{
					pattern: "0",
					binds: nil,
				},
				{
					pattern: n + " + 1",
					binds: {n, "Natural"},
				},
			}

			if g.r.IntN(3) == 0 {
				arms = {
					{
						pattern: "0",
						binds: nil,
					},
					{
						pattern: "1",
						binds: nil,
					},
					{
						pattern: n + " + 1",
						binds: {n, "Natural"},
					},
					{
						pattern: "_ + 1",
						binds: nil,
					},
				}
			}
		case "Result ~ Str":
			arms = {
				{
					pattern: "Ok ~",
					binds: nil,
				},
				{
					pattern: "Err " + n,
					binds: {n, "Str"},
				},
			}
		default:
			arms = {
				{
					pattern: "0 | 1",
					binds: nil,
				},
				{
					pattern: "-1",
					binds: nil,
				},
				{
					pattern: n,
					binds: {n, "Int"},
				},
			}
		}

		// Now and then an arm too few or too many, or out of order.
		if g.r.IntN(12) == 0 {
			switch i := g.r.IntN(len(arms)); g.r.IntN(3) {
			case 0:
				arms = append(arms[:i], arms[i+1:]...)
			case 1:
				arms = append(arms, arms[i])
			case 2:
				arms[0], arms[i] = arms[i], arms[0]
			}
		}

		var guarded bool

		for _, a := range arms {
			held := len(g.vars)

			if a.binds != nil {
				g.bind(a.binds[0], a.binds[1])
			}

			delete(g.used, n)

			var guard string

			if g.r.IntN(8) == 0 {
				guard = " if " + g.expr("Bool", 2)
				guarded = true
			}

			body := g.block(t, indent+2, depth+1)
			pattern := a.pattern

			if a.binds != nil && !g.used[n] {
				pattern = regexp.MustCompile(`\b`+n+`\b`).ReplaceAllString(strings.TrimSuffix(pattern, " as "+n), "_")
				// Without the name, the two alternatives differ in one part, and are written as one.
				pattern = strings.Replace(pattern, "Shape.Rect 0 _ | Shape.Rect _ _", "Shape.Rect (0 | _) _", 1)
			}

			fmt.Fprintf(&b, "%s\t%s%s =>\n%s", tabs, pattern, guard, body)

			g.vars = g.vars[:held]
		}

		if guarded {
			fmt.Fprintf(&b, "%s\t_ => %s\n", tabs, g.expr(t, 2))
		}

		return finish()
	}

	b.WriteString(tabs)
	b.WriteString(g.expr(t, 0))
	b.WriteString("\n")

	return finish()
}

func (g l3Generator) declaration() string {
	pub := g.pick("", "", "pub ", "pub(all) ")

	switch vars := g.pick("", " a", " a b"); g.r.IntN(10) {
	case 0:
		return "use " + g.pick("list", "a/b", "a/b/c") + g.pick("", " as z")
	case 1:
		return pub + "type T" + vars + " =" + g.pick(" ", "\n\t| ") + g.list(3, func() string {
			return "C" + g.pick("", " "+g.typ(3), " a ("+g.typ(1)+") [b]")
		})
	case 2:
		return pub + "type P" + vars + " = { " + g.list(3, func() string {
			return "f : " + g.typ(1)
		}) + "\n}"
	case 3:
		return pub + "alias A" + vars + " = " + g.typ(1)
	case 4:
		return "test " + g.expr(1, 0)
	case 5:
		return "test" + g.block(1, 0)
	case 6:
		return "test for " + g.list(3, func() string {
			return "x : " + g.typ(2)
		}) + "\n\t" + g.expr(2, 1)
	}

	name := g.pick("f", "g", "h")
	constraints := g.pick("", "", "Ord a. ", "Eq a, Key b. ")
	params := g.pick("", " x", " x y", " (a, b)", " _ (Some z)", " P { x }", " [a] 1")
	other := name

	if g.r.IntN(20) == 0 {
		other = "other"
	}

	return pub + name + " : " + constraints + g.typ(0) + "\n" + other + params + " =" + g.block(0, 0)
}

func (g l3Generator) program() string {
	var b strings.Builder

	for range 1 + g.r.IntN(5) {
		b.WriteString(g.declaration())
		b.WriteString("\n")
		b.WriteString(g.pick("", "\n", "; c\n"))
	}

	return laid(b.String())
}

func (t *l3Typed) program() string {
	t.vars, t.funcs, t.next, t.marks = nil, nil, 0, 0
	t.used, t.unread, t.lines, t.plain = {}, {}, {}, {}

	var b strings.Builder

	b.WriteString("")

	for i := range 1 + t.r.IntN(5) {
		name := fmt.Sprintf("f%d", i)
		result := t.typ()

		var args, params []string

		t.vars = nil

		for range t.r.IntN(3) {
			of := t.typ()
			n := t.name()

			args = append(args, of)
			params = append(params, n)

			t.bind(n, of)
		}

		var written string

		for _, a := range args {
			if strings.Contains(a, "->") {
				a = "(" + a + ")"
			}

			written += a + " -> "
		}

		t.returns = result

		if strings.Contains(result, "->") {
			fmt.Fprintf(&b, "pub %s : %s(%s)\n", name, written, result)
		} else {
			fmt.Fprintf(&b, "pub %s : %s%s\n", name, written, result)
		}

		body := t.block(result, 1, 0)
		written = ""

		for _, p := range params {
			written += " " + t.binding(p)
		}

		fmt.Fprintf(&b, "%s%s =\n%s\n", name, written, body)

		t.funcs = append(t.funcs, {
			name: name,
			args: args,
			result: result,
		})
	}

	t.vars, t.returns = nil, ""

	fmt.Fprintf(&b, "test %s\n", t.expr("Bool", 1))

	if t.r.IntN(3) == 0 {
		of := t.pick("Int", "[Int]", "Shape", "P Int", "(Int, Str)", "Option (P Str)", "Map Str Shape", "[~]", "Map ~ (Result ~ Str)")
		n := t.name()

		t.bind(n, of)

		body := t.expr("Bool", 1)

		if !t.used[n] {
			body = "((" + n + " == " + n + ") and " + body + ")"
		}

		fmt.Fprintf(&b, "test for %s : %s\n\t%s\n", n, of, body)
	}

	out := b.String()

	for token, line := range t.lines {
		if m := regexp.MustCompile(`^let (v\d+) = `).FindStringSubmatch(line); m != nil && !t.used[m[1]] {
			line = "let _ = " + line[len(m[0]):]
		}

		if m := regexp.MustCompile(`^let \((v\d+), _\) = `).FindStringSubmatch(line); m != nil && !t.used[m[1]] {
			line = "let (_, _) = " + line[len(m[0]):]
		}

		out = strings.Replace(out, token, line, 1)
	}

	// Only the files that are named are used.
	preamble := l3GenPreamble

	for _, file := range []string{"int", "list", "map", "option", "str"} {
		if !regexp.MustCompile(`\b` + file + `\.`).MatchString(preamble + out) {
			preamble = strings.Replace(preamble, "use "+file+"\n", "\n", 1)
		}
	}

	return laid(preamble + out)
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

// randomLines is lines of odd indentation, with brackets and lambdas that open and close blocks.
func randomLines(r *rand.Rand) string {
	ends := []string{
		"",
		"",
		"",
		"",
		` \x ->`,
		` (\x ->`,
		` (\x y -> ; c`,
		` [\a ->`,
		` \x`,
		" ->",
		")",
		" )",
		"]",
		" +",
		",",
		" ",
		"\r",
	}
	middles := []string{
		"a",
		"a",
		"f x",
		"1",
		"match y",
		"_ => 0",
		"let z = 1",
		"(",
		"[",
		"{",
		")",
		"]",
		"}",
		"f (g",
		`"s`,
		"'c'",
	}
	starts := []string{"", "", "", "+ ", "- ", "-", "|> ", "and ", "| ", ") ", "] ", "; "}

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

func randomText(r *rand.Rand, n int) string {
	var b strings.Builder

	for range n {
		switch r.IntN(40) {
		case 0:
			if c := rune(r.IntN(utf8.MaxRune + 1)); utf8.ValidRune(c) {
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

// Sources made up at random, for the tests that must hold of any source (l3crash_test.go) and for the comparison with Prototype 10 (same_test.go).

// repoSources are the sources of every L3 file of the prototype, and every string of the Go tests here, which hold the sources of the error cases.
func repoSources(tb testing.TB) (sources map[string]string) {
	tb.Helper()

	sources = {}

	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".l3" {
			return err
		}

		b, err := os.ReadFile(path)
		sources[path] = string(b)

		return err
	})
	if err != nil {
		tb.Fatal(err)
	}

	tests, err := filepath.Glob("*_test.go")
	if err != nil {
		tb.Fatal(err)
	}

	for _, path := range tests {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			tb.Fatal(err)
		}

		var n int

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

func sortedKeys[V any](m map[string]V) (keys []string) {
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return
}

// change makes one to three changes to the declarations of a file, each of which leaves them well formed, as the parser could not give them all: the checker is to refuse them.
func (p l3Pool) change(r *rand.Rand, decls *l3Node) {
	for range 1 + r.IntN(3)*r.IntN(2) {
		nodes := map[string][]*l3Node{}

		decls.walk(func(n *l3Node) {
			nodes[n.kind] = append(nodes[n.kind], n)
		})

		kinds := sortedKeys(nodes)
		// Expressions, patterns, names and lists matter most.
		weighted := []string{"Expr", "Expr", "Expr", "Expr", "Pat", "Pat", "Syn", "s", "s", "s", "list", "list", "i"}
		kind := weighted[r.IntN(len(weighted))]

		if kind == "list" {
			var lists []*l3Node

			for _, k := range kinds {
				if k[0] == '[' {
					for _, l := range nodes[k] {
						if len(l.kids) > 0 {
							lists = append(lists, l)
						}
					}
				}
			}

			if len(lists) == 0 {
				continue
			}

			l := lists[r.IntN(len(lists))]

			switch i := r.IntN(len(l.kids)); r.IntN(4) {
			case 0:
				l.kids = slices.Delete(l.kids, i, i+1)
			case 1:
				l.kids = slices.Insert(l.kids, i, l.kids[i].clone())
			case 2:
				j := r.IntN(len(l.kids))
				l.kids[i], l.kids[j] = l.kids[j], l.kids[i]
			case 3:
				if pool := p[l.kids[i].kind]; len(pool) > 0 {
					l.kids = slices.Insert(l.kids, i, pool[r.IntN(len(pool))].clone())
				}
			}

			continue
		}

		of := nodes[kind]
		if len(of) == 0 {
			continue
		}

		n := of[r.IntN(len(of))]
		// Half the time from the same file, whose names are the likeliest to mean something.
		from := p[kind]

		if r.IntN(2) == 0 {
			from = of
		}

		if len(from) == 0 {
			continue
		}

		other := from[r.IntN(len(from))].clone()
		*n = *other
	}
}
