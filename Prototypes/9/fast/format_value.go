package fast

import (
	"fmt"
	"strings"
)

// FormatValue is a value as text: a Str in quotes, an integer, ~ for nil, [a b] for a list, ⟨a b⟩ for a pair, K<tag>(payload) for a constructor, {key: value} for a map and <fn> for a function.
func FormatValue(v Value) string {
	switch x := v.(type) {
	case *Cell:
		var items []string

		cur := Value(x)

		for {
			c, ok := cur.(*Cell)
			if !ok {
				break
			}

			items = append(items, FormatValue(c.Head))
			cur = c.Tail
		}

		if cur == NIL {
			return "[" + strings.Join(items, " ") + "]"
		}

		return "⟨" + FormatValue(x.Head) + " " + FormatValue(x.Tail) + "⟩"
	case *Con:
		if s, ok := quoted(x); ok {
			return s
		}

		if codes, ok := codesOf(x); ok {
			return "(str " + FormatValue(codes) + ")"
		}

		return fmt.Sprintf("K%d(%s)", x.Tag, FormatValue(x.Payload))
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
