package fast

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"proto11/fast/machine"
)

// Formatting L3 (../l3/FORMAT.md). The formatter is written in L3 (../l3/compiler/format.l3) and is in the seed beside the compiler's stages. What it gives is not trusted: it is parsed, and compared with what it was given.

var (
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
)

// The constructors that are looked at here, by tag.
const (
	exprBrackets = 20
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

// sameSyntax is whether two values of a type of ast.l3 are the same syntax: positions, which are the Ints that end a constructor, record or tuple, are not looked at, and brackets, which the parser keeps round marks, are as what is in them.
func sameSyntax(kind string, a, b machine.Value) bool {
	switch {
	case kind == "i":
		return a == b
	case kind == "s":
		return textOf(a) == textOf(b)
	case kind[0] == '[':
		return slices.EqualFunc(listOf(a), listOf(b), func(x, y machine.Value) bool {
			return sameSyntax(kind[1:len(kind)-1], x, y)
		})
	}

	var (
		types []string
		x, y []machine.Value
	)

	switch {
	case kind[0] == '(':
		types = l3Fields(kind[1 : len(kind)-1])
		x, y = fieldsOf(a, len(types)), fieldsOf(b, len(types))
	case l3Records[kind] != "":
		types = l3Fields(l3Records[kind][1 : len(l3Records[kind])-1])
		x, y = fieldsOf(a, len(types)), fieldsOf(b, len(types))
	default:
		a, b = unbracketed(kind, a), unbracketed(kind, b)
		tag, _ := tagOf(a)
		if other, _ := tagOf(b); tag != other {
			return false
		}

		types = l3Fields(l3Syntax[kind][tag])
		x, y = valuesOf(a, len(types)), valuesOf(b, len(types))
	}

	for len(types) > 0 && types[len(types)-1] == "i" {
		// An Int expression or pattern is its number and then its position.
		types = types[:len(types)-1]
	}

	for i, t := range types {
		if !sameSyntax(t, x[i], y[i]) {
			return false
		}
	}

	return true
}

func unbracketed(kind string, v machine.Value) machine.Value {
	for kind == "Expr" {
		if tag, _ := tagOf(v); tag != exprBrackets {
			break
		}

		v = valuesOf(v, 2)[0]
	}

	return v
}

// sameDecls is whether two files declare the same, their uses in any order.
func sameDecls(a, b machine.Value) bool {
	split := func(v machine.Value) (uses []string, others []machine.Value) {
		for _, d := range listOf(v) {
			if tag, _ := tagOf(d); tag == declUse {
				values := valuesOf(d, useValues)
				uses = append(uses, textOf(values[0])+" "+textOf(values[1]))
			} else {
				others = append(others, d)
			}
		}

		slices.Sort(uses)

		return uses, others
	}
	usesA, othersA := split(a)
	usesB, othersB := split(b)

	return slices.Equal(usesA, usesB) && slices.EqualFunc(othersA, othersB, func(x, y machine.Value) bool {
		return sameSyntax("Decl", x, y)
	})
}

// commentsOf are the texts of a source's comments, sorted, each without the space round its text.
func commentsOf(text string) (out []string) {
	for line := range strings.SplitSeq(text, "\n") {
		if said, ok := strings.CutPrefix(strings.TrimLeft(line, " \t\r"), ";"); ok {
			out = append(out, strings.Trim(said, " \t\r"))
		}
	}

	slices.Sort(out)

	return out
}

func declsOf(stages Stages, text string) (machine.Value, error) {
	b := &build{
		stages: func() (Stages, error) {
			return stages, nil
		},
	}
	v, _, err := b.parse(text)

	return v, err
}

// formatted is the source as the stages' formatter writes it, which parses to what the source does and has its comments.
func formatted(stages Stages, text string) (out string, err error) {
	defer recoverShape(&err)

	v, err := strOf(text)
	if err != nil {
		return "", err
	}

	if v, err = stageResult(stages, formatStage, v); err != nil {
		return "", err
	}

	// A source that is written as the formatter writes it, which is the usual one, says the same as itself: there is nothing to compare, and no need to parse it twice more.
	if out = textOf(v); out == text {
		return out, nil
	}

	was, err := declsOf(stages, text)
	if err != nil {
		return "", err
	}

	is, err := declsOf(stages, out)

	switch {
	case err != nil:
		return "", fmt.Errorf("the formatter is at fault: what it wrote does not parse: %w", err)
	case !sameDecls(was, is):
		return "", errors.New("the formatter is at fault: what it wrote means something else")
	case !slices.Equal(commentsOf(text), commentsOf(out)):
		return "", errors.New("the formatter is at fault: it did not keep the comments")
	}

	return out, nil
}

// Format gives a source of L3 written as the formatter writes it, or why it cannot be.
func Format(text string) (string, error) {
	stages, err := SeedStages()
	if err != nil {
		return "", err
	}

	return formatted(stages, text)
}
