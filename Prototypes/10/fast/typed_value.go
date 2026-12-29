package fast

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Printing a value by its type: the checker gives the type of the program, and the declarations give the constructors' names. Where the type says nothing, a value is printed as FormatValue prints it. A Str is known by its tag, so it needs no type, and a list of integers is always printed as numbers.

type (
	// valueType is a type: a variable, or a name applied to arguments. The checker's names include "->", "pair", "list", "Map" and "Result".
	valueType struct {
		name string // empty for a variable
		args []*valueType
		variable int // the number of a variable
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

// StringValue is UTF-8 text as a Str of L2.
func StringValue(text []byte) (Value, error) {
	if !utf8.Valid(text) {
		return nil, errors.New("the text is not valid UTF-8")
	}

	v := NIL

	for len(text) > 0 {
		r, size := utf8.DecodeLastRune(text)
		text = text[:len(text)-size]
		v = &Cell{
			Head: Small(r),
			Tail: v,
		}
	}

	return strOf(v), nil
}

// codepoints gives a list of code points as text.
func codepoints(v Value) (string, bool) {
	var b strings.Builder

	for v != NIL {
		c, ok := v.(*Cell)
		if !ok {
			return "", false
		}

		n, ok := c.Head.(Small)
		if !ok || n < 0 || n > unicode.MaxRune || !utf8.ValidRune(rune(n)) {
			return "", false
		}

		b.WriteRune(rune(n))

		v = c.Tail
	}

	return b.String(), true
}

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
	if !ok {
		return unknownType
	}

	if con.Tag != 1 {
		n, _ := con.Payload.(Small)

		return {
			variable: int(n),
		}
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

// programTypes are the input and result types in the scheme of a program's type.
func programTypes(scheme Value) (in, out *valueType) {
	con, ok := scheme.(*Con)
	if !ok {
		return unknownType, unknownType
	}

	t := readType(con.Payload.(*Cell).Tail)
	if t.name != "->" || len(t.args) != 2 {
		return unknownType, unknownType
	}

	return t.args[0], t.args[1]
}

// TakesStr is whether the program's input is a Str, so that a Str built by the host needs no input check.
func (c *Compiled) TakesStr() bool {
	return c.input.name == "Str"
}

// Text gives a result of the program that is a Str as the text itself. A Result gives the Str of its Ok, or failed and the Str of its Err. isText is false for any other result, and for a Str that holds a number that is no code point.
func (c *Compiled) Text(v Value) (s string, isText, failed bool) {
	if t := c.output; t.name == "Result" {
		con, ok := v.(*Con)
		if !ok {
			return
		}

		v, failed = con.Payload, con.Tag == 1
	}

	if codes, ok := codesOf(v); ok {
		s, isText = codepoints(codes)
	}

	return s, isText, failed && isText
}

// quoted gives a Str as quoted text, a literal that reads back as it: ", \\, newline, tab, carriage return and NUL are escaped, and every other character is written as it is. It is false for a value that is not a Str, and for one that holds a number that is no code point.
func quoted(v Value) (string, bool) {
	codes, ok := codesOf(v)
	if !ok {
		return "", false
	}

	s, ok := codepoints(codes)
	if !ok {
		return "", false
	}

	var b strings.Builder

	b.WriteByte('"')

	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == 0:
			b.WriteString(`\0`)
		default:
			b.WriteRune(r)
		}
	}

	b.WriteByte('"')

	return b.String(), true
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
			var items []string

			for _, item := range listItems(x) {
				items = append(items, p.print(item, t.args[0], true))
			}

			return "[" + strings.Join(items, " ") + "]"
		}
	case *Con:
		if x.Tag == strTag {
			break
		}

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
