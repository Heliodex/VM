package fast

import "strings"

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
		case *Block:
			todo = append(todo, x.Fields[1:]...)
			v = x.Fields[0]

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

// order is -1, 0 or 1 as a comes before, is the same as or comes after b (SPEC.md section 5.1). Integers come first, then bytes, which go byte by byte, then blocks, which go item by item, a shorter beginning first. So a list, such as a string, is ordered item by item. It is false when the comparison reaches a function or a map, which have no order; no key holds one.
func order(a, b Value) (int, bool) {
	var room [8]valuePair

	todo := room[:0]

	for {
		if x, ok := a.(Small); ok {
			if y, ok := b.(Small); ok {
				if x != y {
					return compare(x, y), true
				}

				if len(todo) == 0 {
					return 0, true
				}

				a, b = todo[len(todo)-1].a, todo[len(todo)-1].b
				todo = todo[:len(todo)-1]

				continue
			}
		}

		ka, kb := KindOf(a), KindOf(b)

		switch {
		case ka >= kindFn || kb >= kindFn:
			return 0, false
		case ka < kb:
			return -1, true
		case ka > kb:
			return 1, true
		}

		switch x := a.(type) {
		case *Cell:
			if y, ok := b.(*Cell); ok {
				todo = append(todo, {x.Tail, y.Tail})
				a, b = x.Head, y.Head

				continue
			}

			todo, a, b = pushItems(todo, a, b)

			continue
		case *Block:
			todo, a, b = pushItems(todo, a, b)

			continue
		case NilT:
			if _, ok := b.(NilT); !ok {
				return -1, true
			}
		case Bytes:
			if c := strings.Compare(string(x), string(b.(Bytes))); c != 0 {
				return c, true
			}
		default:
			if c := compare(a, b); c != 0 {
				return c, true
			}
		}

		if len(todo) == 0 {
			return 0, true
		}

		a, b = todo[len(todo)-1].a, todo[len(todo)-1].b
		todo = todo[:len(todo)-1]
	}
}

// pushItems gives the first pair of items of two blocks to compare, with the others to follow it in order, and after them their widths: a shorter beginning comes first.
func pushItems(todo []valuePair, a, b Value) ([]valuePair, Value, Value) {
	m, _ := width(a)
	n, _ := width(b)
	todo = append(todo, {Small(m), Small(n)})

	for i := min(m, n) - 1; i >= 0; i-- {
		x, _ := item(a, i)
		y, _ := item(b, i)
		todo = append(todo, {x, y})
	}

	next := todo[len(todo)-1]

	return todo[:len(todo)-1], next.a, next.b
}

// before is whether the key a comes before the key b.
func before(a, b Value) bool {
	c, _ := order(a, b)

	return c < 0
}
