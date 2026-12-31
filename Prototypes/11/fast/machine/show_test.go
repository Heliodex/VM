package machine

import "fmt"

// show writes a value for comparison, a function by its definition's number.
func show(v Value) string {
	switch x := v.(type) {
	case *Block, *Pair, NilT:
		items, _ := Items(x)
		out := "block"

		for _, f := range items {
			out += " " + show(f)
		}

		return "(" + out + ")"
	case *Fn:
		s := fmt.Sprintf("fn %d", x.Def.Index)

		for _, a := range x.Args {
			s += " " + show(a)
		}

		return "(" + s + ")"
	}

	if m, ok := v.(*Map); ok {
		out := "map"

		m.Each(func(key, val Value) bool {
			out += " " + show(key) + ": " + show(val)

			return true
		})

		return "(" + out + ")"
	}

	return fmt.Sprintf("%T %v", v, v)
}
