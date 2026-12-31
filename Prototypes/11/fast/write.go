package fast

import (
	"strconv"
	"strings"

	"proto11/fast/machine"
)

// write writes a value as L3 would. atom asks for brackets round what could not be an argument as it is.
func (p *property) write(v machine.Value, t *genType, atom bool) string {
	wrap := func(s string) string {
		if atom {
			return "(" + s + ")"
		}

		return s
	}
	each := func(items []machine.Value, types func(int) *genType) string {
		out := make([]string, len(items))

		for i, item := range items {
			out[i] = p.write(item, types(i), false)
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
		return quoted(textOf(v))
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
			out[i] = p.write(keys[i], t.args[0], false) + ": " + p.write(vals[i], t.args[1], false)
		}

		return "{" + strings.Join(out, ", ") + "}"
	}

	_, c, parts := p.open(v, t)

	if p.def(t).record {
		out := make([]string, len(parts))

		for i, part := range parts {
			out[i] = c.names[i] + " = " + p.write(part, c.fields[i], false)
		}

		return wrap(c.name + " { " + strings.Join(out, ", ") + " }")
	}

	if len(parts) == 0 {
		return c.name
	}

	out := []string{c.name}

	for i, part := range parts {
		out = append(out, p.write(part, c.fields[i], true))
	}

	return wrap(strings.Join(out, " "))
}
