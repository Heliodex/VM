package fast

import (
	"fmt"
	"strings"
)

// FormatValue is a value as text: an integer, ~ for the block of none, [a b] for a list, a Str in quotes, ⟨a b⟩ for any other block, {key: value} for a map and <fn> for a function. It goes by the value alone, so a constructor or a tuple that looks like a Str or a list is written as one.
func FormatValue(v Value) string {
	all := func(values []Value) string {
		out := make([]string, len(values))

		for i, v := range values {
			out[i] = FormatValue(v)
		}

		return strings.Join(out, " ")
	}

	switch x := v.(type) {
	case *Cell:
		if s, ok := quoted(x); ok {
			return s
		}

		var items []Value

		cur := Value(x)

		for {
			c, ok := cur.(*Cell)
			// A Str is a block of two as a list is, and is not the rest of one.
			if !ok || c.Head == Small(strTag) {
				break
			}

			items = append(items, c.Head)
			cur = c.Tail
		}

		if cur == NIL {
			return "[" + all(items) + "]"
		}

		return "⟨" + all([]Value{x.Head, x.Tail}) + "⟩"
	case *Block:
		return "⟨" + all(x.Fields) + "⟩"
	case Bytes:
		return fmt.Sprintf("<% x>", string(x))
	case *Fn:
		return "<fn>"
	case *Map:
		var items []string

		x.Each(func(key, val Value) bool {
			items = append(items, FormatValue(key)+": "+FormatValue(val))

			return true
		})

		return "{" + strings.Join(items, ", ") + "}"
	case NilT:
		return "~"
	}

	return fmt.Sprint(v)
}
