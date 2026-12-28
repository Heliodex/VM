package fast

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Printing a value by its type: the checker gives the type of the program, and the declarations give the constructors' names. Where the type says nothing, a value is printed as FormatValue prints it.

type (
	// valueType is a type: a variable, or a name applied to arguments. The checker's names include "->", "pair", "list", "Map" and "Result".
	valueType struct {
		name string // empty for a variable
		args []*valueType
	}

	constructor struct {
		name string
		payload Value // the parser's type of the payload
	}

	sumType struct {
		params []string
		cons []constructor
	}

	typePrinter map[string]sumType
)

var unknownType = &valueType{}

func listItems(v Value) (items []Value) {
	for c, ok := v.(*Cell); ok; c, ok = c.Tail.(*Cell) {
		items = append(items, c.Head)
	}

	return
}

// declaredType is the type a declaration writes, with the sum's parameters replaced by vars.
func declaredType(v Value, vars map[string]*valueType) *valueType {
	con, ok := v.(*Con)
	if !ok {
		return unknownType
	}

	named := func(name string, args ...*valueType) *valueType {
		return {
			name: name,
			args: args,
		}
	}
	part := func(v Value) *valueType {
		return declaredType(v, vars)
	}
	pair, ok := con.Payload.(*Cell)

	if !ok {
		return unknownType
	}

	switch con.Tag {
	case 0: // TName
		name := pipeText(pair.Head)

		if t, ok := vars[name]; ok {
			return t
		}

		return named(name)
	case 1: // TApp
		var args []*valueType

		for _, a := range listItems(pair.Tail.(*Cell).Head) {
			args = append(args, part(a))
		}

		return named(pipeText(pair.Head), args...)
	case 2: // TPair
		return named("pair", part(pair.Head), part(pair.Tail.(*Cell).Head))
	case 3: // TList
		return named("list", part(pair.Head))
	}

	return unknownType
}

// readDecls reads the parser's declarations, each (name . (parameters . (constructors . position))).
func readDecls(decls Value) typePrinter {
	p := typePrinter{}

	for _, d := range listItems(decls) {
		decl := d.(*Cell)
		rest := decl.Tail.(*Cell)

		var sum sumType

		for _, param := range listItems(rest.Head) {
			sum.params = append(sum.params, pipeText(param))
		}

		for _, c := range listItems(rest.Tail.(*Cell).Head) {
			con := c.(*Cell)
			sum.cons = append(sum.cons, {
				name: pipeText(con.Head),
				payload: con.Tail.(*Cell).Head,
			})
		}

		p[pipeText(decl.Head)] = sum
	}

	return p
}

// readType reads the checker's type: TVar (tag 0), or TCon (tag 1) of (name . arguments).
func readType(v Value) *valueType {
	con, ok := v.(*Con)
	if !ok || con.Tag != 1 {
		return unknownType
	}

	pair := con.Payload.(*Cell)
	t := &valueType{
		name: pipeText(pair.Head),
	}

	for _, a := range listItems(pair.Tail) {
		t.args = append(t.args, readType(a))
	}

	return t
}

// outputType is the result type in the scheme of a program's type.
func outputType(scheme Value) *valueType {
	con, ok := scheme.(*Con)
	if !ok {
		return unknownType
	}

	t := readType(con.Payload.(*Cell).Tail)
	if t.name != "->" || len(t.args) != 2 {
		return unknownType
	}

	return t.args[1]
}

// text gives a list of codepoints as a quoted string, when it reads as text. The type of a string is that of a list of integers, so a list of integers that are all printable is taken for text.
func text(v Value) (string, bool) {
	var b strings.Builder

	b.WriteByte('"')

	for v != NIL {
		c, ok := v.(*Cell)
		if !ok {
			return "", false
		}

		n, ok := c.Head.(Small)
		if !ok || n < 0 || n > unicode.MaxRune || !utf8.ValidRune(rune(n)) {
			return "", false
		}

		switch r := rune(n); {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case unicode.IsPrint(r):
			b.WriteRune(r)
		default:
			return "", false
		}

		v = c.Tail
	}

	b.WriteByte('"')

	return b.String(), true
}

// FormatText is a string value as quoted text, or as FormatValue writes it when it is not one.
func FormatText(v Value) string {
	if s, ok := text(v); ok {
		return s
	}

	return FormatValue(v)
}

// constructor is the constructor with a tag of a sum type: its name and the type of its payload, or for a record the names of its fields and their types.
func (p typePrinter) constructor(tag int, t *valueType) (name string, types []*valueType, fields []string, ok bool) {
	if t.name == "Result" && len(t.args) == 2 && tag >= 0 && tag < 2 {
		return [2]string{"Ok", "Err"}[tag], {t.args[tag]}, nil, true
	}

	sum, found := p[t.name]
	if !found || tag < 0 || tag >= len(sum.cons) {
		return
	}

	vars := map[string]*valueType{}

	for i, param := range sum.params {
		if i < len(t.args) {
			vars[param] = t.args[i]
		}
	}

	c := sum.cons[tag]

	if con, isCon := c.payload.(*Con); isCon && con.Tag == 6 { // TRec, a list of (name . (type . position))
		for _, f := range listItems(con.Payload) {
			field := f.(*Cell)
			fields = append(fields, pipeText(field.Head))
			types = append(types, declaredType(field.Tail.(*Cell).Head, vars))
		}

		return c.name, types, fields, true
	}

	return c.name, {declaredType(c.payload, vars)}, nil, true
}

// print writes a value of a type. atom asks for parentheses around anything that would not stand alone as a part of a larger value.
func (p typePrinter) print(v Value, t *valueType, atom bool) string {
	wrap := func(s string) string {
		if atom {
			return "(" + s + ")"
		}

		return s
	}

	switch x := v.(type) {
	case *Cell:
		if t.name == "pair" && len(t.args) == 2 {
			return "⟨" + p.print(x.Head, t.args[0], true) + " " + p.print(x.Tail, t.args[1], true) + "⟩"
		}

		if t.name == "list" && len(t.args) == 1 {
			if t.args[0].name == "Int" {
				if s, ok := text(x); ok {
					return s
				}
			}

			var items []string

			for _, item := range listItems(x) {
				items = append(items, p.print(item, t.args[0], true))
			}

			return "[" + strings.Join(items, " ") + "]"
		}
	case *Con:
		name, payload, record, ok := p.constructor(x.Tag, t)
		if !ok {
			break
		}

		if record != nil {
			return wrap(name + " " + p.record(x.Payload, record, payload))
		}

		if x.Payload == NIL {
			return name
		}

		return wrap(name + " " + p.print(x.Payload, payload[0], true))
	case *Map:
		if t.name == "Map" && len(t.args) == 2 {
			var items []string

			x.Each(func(key, val Value) bool {
				items = append(items, p.print(key, t.args[0], false)+": "+p.print(val, t.args[1], false))

				return true
			})

			return "{" + strings.Join(items, ", ") + "}"
		}
	}

	return FormatValue(v)
}

// record writes a record's fields, which are nested as pairs, the last one unwrapped.
func (p typePrinter) record(v Value, fields []string, types []*valueType) string {
	items := make([]string, len(fields))

	for i, field := range fields {
		val := v

		if c, ok := v.(*Cell); ok && i < len(fields)-1 {
			val, v = c.Head, c.Tail
		}

		items[i] = field + " = " + p.print(val, types[i], false)
	}

	return "{" + strings.Join(items, ", ") + "}"
}

// Format is a result of the program as text, by the program's type.
func (c *Compiled) Format(v Value) string {
	if n, ok := v.(Small); ok {
		return strconv.Itoa(int(n))
	}

	return c.types.print(v, c.output, false)
}
