package fast

// Map keys (../../10/SPEC.md section 4): any data with no function and no map in it, ordered by kind, then by contents.

// isKey is whether a value can be a key. It walks the whole value, keeping what is left of it in a slice, so a key of any depth can be checked.
func isKey(v Value) bool {
	var room [8]Value

	todo := room[:0]

	for {
		switch x := v.(type) {
		case *Cell:
			todo = append(todo, x.Tail)
			v = x.Head

			continue
		case *Con:
			v = x.Payload
			continue
		case *Fn, *Map:
			return false
		}

		if len(todo) == 0 {
			return true
		}

		v = todo[len(todo)-1]
		todo = todo[:len(todo)-1]
	}
}

// order is -1, 0 or 1 as the key a comes before, is the same as or comes after the key b. Integers come first, then nil, cells (by head, then tail) and constructors (by tag, then payload). A list, such as a string, is so ordered item by item.
func order(a, b Value) int {
	var room [8]valuePair

	todo := room[:0]

	for {
		if x, ok := a.(Small); ok {
			if y, ok := b.(Small); ok {
				if x != y {
					return compare(x, y)
				}

				if len(todo) == 0 {
					return 0
				}

				a, b = todo[len(todo)-1].a, todo[len(todo)-1].b
				todo = todo[:len(todo)-1]

				continue
			}
		}

		if ka, kb := KindOf(a), KindOf(b); ka != kb {
			if ka < kb {
				return -1
			}

			return 1
		}

		switch x := a.(type) {
		case *Cell:
			y := b.(*Cell)
			todo = append(todo, {x.Tail, y.Tail})
			a, b = x.Head, y.Head

			continue
		case *Con:
			y := b.(*Con)

			switch {
			case x.Tag < y.Tag:
				return -1
			case x.Tag > y.Tag:
				return 1
			}

			a, b = x.Payload, y.Payload

			continue
		case NilT:
		default:
			if c := compare(a, b); c != 0 {
				return c
			}
		}

		if len(todo) == 0 {
			return 0
		}

		a, b = todo[len(todo)-1].a, todo[len(todo)-1].b
		todo = todo[:len(todo)-1]
	}
}
