package fast

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
)

// Programs written at random to the types of their parts, so that the checker gets far into them: most are well typed, and the rest are wrong in a few places.

// The declarations that every generated program starts with.
const l3GenPreamble = `use list
use map
use option
use str

type Shape =
	| Circle Int
	| Rect Int Int
	| Named Str Shape

type P a = { x : a, y : Int }

alias Items = [Int]

same : Eq a. a -> a -> Bool
same a b = a == b

pick : Bool -> a -> a -> a
pick c a b = if c then a else b

`

var l3GenTypes = []string{"Int", "Str", "Bool", "[Int]", "Shape", "P Int", "(Int, Str)", "Option Int", "Result Int Str", "Int -> Int", "Items", "[[Str]]", "Map Str Int", "~", "Result ~ Str"}

type l3Typed struct {
	r *rand.Rand
	// wrong is how often, in a thousand, a part is made of another type than the one wanted.
	wrong int
	// vars are the names in scope, with their types.
	vars []struct{ name, typ string }
	funcs []struct {
		name string
		args []string
		result string
	}
	// returns is the result of the enclosing definition, for ?.
	returns string
	next int
}

func (g *l3Typed) pick(s ...string) string {
	return s[g.r.IntN(len(s))]
}

func (g *l3Typed) typ() string {
	return l3GenTypes[g.r.IntN(len(l3GenTypes))]
}

func (g *l3Typed) name() string {
	g.next++

	return fmt.Sprintf("v%d", g.next)
}

func (g *l3Typed) bind(name, typ string) {
	g.vars = append(g.vars, struct{ name, typ string }{name, typ})
}

func (g *l3Typed) canon(t string) string {
	if t == "Items" {
		return "[Int]"
	}

	return t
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
		return g.pick(found...)
	}

	switch g.canon(t) {
	case "~":
		return "~"
	case "Result ~ Str":
		return g.pick("(Ok ~)", `(Err "no")`)
	case "Int":
		return g.pick("0", "1", "-2", "'c'", "7")
	case "Str":
		return g.pick(`""`, `"a"`)
	case "Bool":
		return g.pick("True", "False")
	case "[Int]":
		return g.pick("[]", "[1, 2]")
	case "[[Str]]":
		return g.pick("[]", `[["a"], []]`)
	case "Shape":
		return g.pick("(Circle 1)", "(Rect 1 2)")
	case "P Int":
		return g.pick("P { x = 1, y = 2 }", "(P { y = 0, x = 3 })")
	case "(Int, Str)":
		return `(1, "b")`
	case "Option Int":
		return g.pick("None", "(Some 1)")
	case "Result Int Str":
		return g.pick("(Ok 1)", `(Err "no")`, "(1 / 0)")
	case "Int -> Int":
		return g.pick(`(\n -> n)`, `(pick True (\n -> n + 1) (\n -> n))`)
	default:
		return "map.empty"
	}
}

// expr is an expression of a type on one line.
func (g *l3Typed) expr(t string, depth int) string {
	if g.r.IntN(1000) < g.wrong {
		t = g.typ()
	}

	if depth > 3 {
		return g.leaf(t)
	}

	next := func(t string) string { return g.expr(t, depth+1) }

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

			return "((\\" + n + " -> " + body + ") " + value + ")"
		}
	}

	switch g.canon(t) {
	case "Int":
		switch g.r.IntN(5) {
		case 0:
			return "(" + next("Int") + g.pick(" + ", " - ", " * ") + next("Int") + ")"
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
		if g.r.IntN(2) == 0 {
			return "(" + next("Str") + " .. " + next("Str") + ")"
		}
	case "Bool":
		of := g.pick("Int", "Str", "Int", "Shape", "[Int]", "(Int, Str)", "~")

		switch g.r.IntN(6) {
		case 0:
			return "(" + next(of) + g.pick(" == ", " != ") + next(of) + ")"
		case 1:
			of = g.pick("Int", "Str")

			return "(" + next(of) + g.pick(" < ", " <= ", " > ", " >= ") + next(of) + ")"
		case 2:
			return "(" + next("Bool") + g.pick(" and ", " or ") + next("Bool") + ")"
		case 3:
			of = g.pick("Shape", "Option Int", "[Int]", "(Int, Str)")

			return "(" + next(of) + " is " + g.pick(map[string][]string{"Shape": {"Circle _", "Rect 1 _ | Named _ _"}, "Option Int": {"None", "Some (1 | 2)"}, "[Int]": {"[]", "_ :: _", "[_, 1]"}, "(Int, Str)": {`(_, "a")`}}[of]...) + ")"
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
			return "(Named " + next("Str") + " " + next("Shape") + ")"
		}
	case "P Int":
		if g.r.IntN(2) == 0 {
			return "{ " + next("P Int") + " with " + g.pick("x = ", "y = ") + next("Int") + " }"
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

		return "(\\" + n + " -> " + body + ")"
	}

	return g.leaf(t)
}

// block is the lines of a body of type t, at an indentation: lets, and then an expression, a match or an if.
func (g *l3Typed) block(t string, indent, depth int) string {
	tabs := strings.Repeat("\t", indent)
	mark := len(g.vars)
	defer func() { g.vars = g.vars[:mark] }()

	var b strings.Builder

	for range g.r.IntN(3) {
		of := g.typ()
		value := g.expr(of, 1)

		switch {
		case of == "(Int, Str)" && g.r.IntN(2) == 0:
			x, y := g.name(), g.name()
			fmt.Fprintf(&b, "%slet (%s, %s) = %s\n", tabs, x, y, value)
			g.bind(x, "Int")
			g.bind(y, "Str")
		case of == "P Int" && g.r.IntN(2) == 0:
			fmt.Fprintf(&b, "%slet P { x, y } as whole = %s\n", tabs, value)
			g.bind("x", "Int")
			g.bind("y", "Int")
			g.bind("whole", "P Int")
		default:
			n := g.name()
			fmt.Fprintf(&b, "%slet %s = %s\n", tabs, n, value)
			g.bind(n, of)
		}
	}

	if depth < 2 && g.r.IntN(3) == 0 {
		of := g.pick("Shape", "Option Int", "[Int]", "(Int, Str)", "Bool", "Int", "~", "Result ~ Str")
		fmt.Fprintf(&b, "%smatch %s\n", tabs, g.expr(of, 1))

		type arm struct {
			pattern string
			binds []string
		}

		var arms []arm

		n := g.name()

		switch of {
		case "Shape":
			arms = []arm{{"Circle " + n, []string{n, "Int"}}, {"Rect " + n + " _ | Rect _ " + n, []string{n, "Int"}}, {"Named " + n + " (Circle _)", []string{n, "Str"}}, {"Named _ " + n, []string{n, "Shape"}}}
		case "Option Int":
			arms = []arm{{"Some 0", nil}, {"Some " + n, []string{n, "Int"}}, {"None", nil}}
		case "[Int]":
			arms = []arm{{"[]", nil}, {"[1]", nil}, {n + " :: _ :: _", []string{n, "Int"}}, {"(_ :: _) as " + n, []string{n, "[Int]"}}}
		case "(Int, Str)":
			arms = []arm{{"(0, _)", nil}, {`(_, "a")`, nil}, {"(" + n + ", _)", []string{n, "Int"}}}
		case "Bool":
			arms = []arm{{"True", nil}, {"False", nil}}
		case "~":
			arms = []arm{{"~", nil}}
		case "Result ~ Str":
			arms = []arm{{"Ok ~", nil}, {"Err " + n, []string{n, "Str"}}}
		default:
			arms = []arm{{"0 | 1", nil}, {"-1", nil}, {n, []string{n, "Int"}}}
		}

		// Now and then an arm too few or too many, or out of order.
		if g.r.IntN(12) == 0 {
			i := g.r.IntN(len(arms))

			switch g.r.IntN(3) {
			case 0:
				arms = append(arms[:i], arms[i+1:]...)
			case 1:
				arms = append(arms, arms[i])
			case 2:
				arms[0], arms[i] = arms[i], arms[0]
			}
		}

		guarded := false

		for _, a := range arms {
			held := len(g.vars)

			if a.binds != nil {
				g.bind(a.binds[0], a.binds[1])
			}

			guard := ""
			if g.r.IntN(8) == 0 {
				guard = " if " + g.expr("Bool", 2)
				guarded = true
			}

			fmt.Fprintf(&b, "%s\t%s%s =>\n%s", tabs, a.pattern, guard, g.block(t, indent+2, depth+1))
			g.vars = g.vars[:held]
		}

		if guarded {
			fmt.Fprintf(&b, "%s\t_ => %s\n", tabs, g.expr(t, 2))
		}

		return b.String()
	}

	b.WriteString(tabs + g.expr(t, 0) + "\n")

	return b.String()
}

func (g *l3Typed) program() string {
	g.vars, g.funcs, g.next = nil, nil, 0

	var b strings.Builder

	b.WriteString(l3GenPreamble)

	for i := range 1 + g.r.IntN(5) {
		name := fmt.Sprintf("f%d", i)
		result := g.typ()

		var args, params []string

		g.vars = nil

		for range g.r.IntN(3) {
			of := g.typ()
			n := g.name()
			args = append(args, of)
			params = append(params, n)
			g.bind(n, of)
		}

		written := ""
		for _, a := range args {
			if strings.Contains(a, "->") {
				a = "(" + a + ")"
			}

			written += a + " -> "
		}

		g.returns = result
		if strings.Contains(result, "->") {
			fmt.Fprintf(&b, "%s : %s(%s)\n", name, written, result)
		} else {
			fmt.Fprintf(&b, "%s : %s%s\n", name, written, result)
		}

		fmt.Fprintf(&b, "%s%s =\n%s\n", name, strings.Join(append([]string{""}, params...), " "), g.block(result, 1, 0))

		g.funcs = append(g.funcs, struct {
			name string
			args []string
			result string
		}{name, args, result})
	}

	g.vars, g.returns = nil, ""
	fmt.Fprintf(&b, "test %s\n", g.expr("Bool", 1))

	if g.r.IntN(3) == 0 {
		of := g.pick("Int", "[Int]", "Shape", "P Int", "(Int, Str)", "Option (P Str)", "Map Str Shape", "[~]", "Map ~ (Result ~ Str)")
		n := g.name()
		g.bind(n, of)
		fmt.Fprintf(&b, "test for %s : %s\n\t%s\n", n, of, g.expr("Bool", 1))
	}

	return b.String()
}

// P10_L3CHECK_FULL=1 runs the whole sweep.
func TestL3CheckInL3Generated(t *testing.T) {
	t.Parallel()

	c := newL3Checking(t)

	n := 60
	if os.Getenv("P10_L3CHECK_FULL") != "" {
		n = 4000
	}

	g := &l3Typed{
		r: rand.New(rand.NewPCG(11, 12)),
	}

	for i := range n {
		g.wrong = []int{0, 0, 3, 10, 40}[i%5]
		c.source(fmt.Sprintf("generated %d", i), g.program())
	}

	c.workers.wait()

	// The programs are of the grammar, and most of them are to be checked through.
	if c.unparsed > n/20 || c.checked < n/5 || c.refused < n/10 {
		t.Errorf("%d checked, %d refused, %d not parsed: %v", c.checked, c.refused, c.unparsed, c.why)
	}

	t.Logf("%d checked, %d refused with %d messages, %d not parsed", c.checked, c.refused, len(c.messages), c.unparsed)
}
