package fast

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"proto11/fast/machine"
)

// writer writes values with their types, of no more parts than room, and no deeper than depth: what is left out is written …
type writer struct {
	p *property
	room, depth int
}

// write writes all of a value as L3 would.
func (p *property) write(v machine.Value, t *genType, atom bool) string {
	w := &writer{
		p: p,
		room: math.MaxInt,
		depth: math.MaxInt,
	}

	return w.write(v, t, atom)
}

// write writes a value as L3 would. atom asks for brackets round what could not be an argument as it is.
func (w *writer) write(v machine.Value, t *genType, atom bool) string {
	// "?" is a type that nothing gives, or one too large to be read.
	if w.room <= 0 || w.depth <= 0 || t.name == "?" {
		return "…"
	}

	w.room--
	w.depth--

	defer func() {
		w.depth++
	}()

	p := w.p
	wrap := func(s string) string {
		if atom {
			return "(" + s + ")"
		}

		return s
	}
	each := func(items []machine.Value, types func(int) *genType) string {
		out := make([]string, len(items))

		for i, item := range items {
			if w.room <= 0 {
				return strings.Join(append(out[:i], "…"), ", ")
			}

			out[i] = w.write(item, types(i), false)
		}

		return strings.Join(out, ", ")
	}

	switch t.name {
	case "Int", "Natural", "NonZero", "Positive":
		if n, ok := v.(machine.Small); ok {
			return strconv.FormatInt(int64(n), 10)
		}

		return bigOf(v).String()
	case "~":
		return "~"
	case "Bool":
		if v == machine.Small(1) {
			return "True"
		}

		return "False"
	case "Str":
		text := textOf(v)
		if len(text) <= w.room {
			w.room -= len(text)

			return quoted(text)
		}

		// Cut between code points.
		end := w.room

		for end > 0 && !utf8.RuneStart(text[end]) {
			end--
		}

		w.room = 0

		return quoted(text[:end]) + "…"
	case "list":
		return "[" + each(listOf(v), func(int) *genType {
			return t.args[0]
		}) + "]"
	case "tup":
		return "(" + each(fieldsOf(v, len(t.args)), func(i int) *genType {
			return t.args[i]
		}) + ")"
	case "Map":
		// L3 writes no map, so this is only to be read.
		keys, vals := mapParts(v)
		out := make([]string, len(keys))

		for i := range keys {
			out[i] = w.write(keys[i], t.args[0], false) + ": " + w.write(vals[i], t.args[1], false)
		}

		return "{" + strings.Join(out, ", ") + "}"
	}

	_, c, parts := p.open(v, t)

	if p.def(t).record {
		out := make([]string, len(parts))

		for i, part := range parts {
			out[i] = c.names[i] + " = " + w.write(part, c.fields[i], false)
		}

		return wrap(c.name + " { " + strings.Join(out, ", ") + " }")
	}

	if len(parts) == 0 {
		return c.name
	}

	out := []string{c.name}

	for i, part := range parts {
		out = append(out, w.write(part, c.fields[i], true))
	}

	return wrap(strings.Join(out, " "))
}
