package fast

// Map keys (../../10/SPEC.md section 4): any data with no function and no map in it, ordered by kind, then by contents.

// isKey is whether a value can be a key. It walks the whole value, looping over tails.
func isKey(v Value) bool {
	for {
		switch x := v.(type) {
		case *Cell:
			if !isKey(x.Head) {
				return false
			}

			v = x.Tail
		case *Con:
			v = x.Payload
		case *Fn, *Map:
			return false
		default:
			return true
		}
	}
}

// order is -1, 0 or 1 as the key a comes before, is the same as or comes after the key b. Integers come first, then nil, cells (by head, then tail) and constructors (by tag, then payload). A list, such as a string, is so ordered item by item.
func order(a, b Value) int {
	for {
		if x, ok := a.(Small); ok {
			if y, ok := b.(Small); ok {
				return compare(x, y)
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

			if c := order(x.Head, y.Head); c != 0 {
				return c
			}

			a, b = x.Tail, y.Tail
		case *Con:
			y := b.(*Con)

			switch {
			case x.Tag < y.Tag:
				return -1
			case x.Tag > y.Tag:
				return 1
			}

			a, b = x.Payload, y.Payload
		case NilT:
			return 0
		default:
			return compare(a, b)
		}
	}
}
