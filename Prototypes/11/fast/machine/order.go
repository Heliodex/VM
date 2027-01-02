package machine

import (
	"slices"
	"strings"
)

// Keys, order and equality (../../SPEC.md sections 5.1 to 5.3). Each walk keeps what is left of a value in a slice, not on Go's stack, so values of any depth can be compared.

// valuePair is two values that are still to be compared.
type valuePair struct {
	a, b Value
}

// isKey is whether a value can be a key: one with no function and no map anywhere in it.
func isKey(v Value) bool {
	var room [8]Value

	for todo := room[:0]; ; {
		switch v.(type) {
		case *Fn, *Map:
			return false
		}

		if items, _ := Items(v); len(items) > 0 {
			todo = append(todo, items[1:]...)
			v = items[0]

			continue
		}

		if len(todo) == 0 {
			return true
		}

		v = todo[len(todo)-1]
		todo = todo[:len(todo)-1]
	}
}

// order is -1, 0 or 1 as a comes before, is the same as or comes after b (SPEC.md section 5.1). It is false when the comparison reaches a function or a map, which have no order; no key holds one.
func order(a, b Value) (int, bool) {
	// Most keys are bytes or integers, which need none of what follows.
	if x, ok := a.(Bytes); ok {
		if y, ok := b.(Bytes); ok {
			return strings.Compare(string(x), string(y)), true
		}
	}

	if x, ok := a.(Small); ok {
		if y, ok := b.(Small); ok {
			return compare(x, y), true
		}
	}

	return orderWalked(a, b)
}

// orderWalked is order of any two values.
func orderWalked(a, b Value) (int, bool) {
	var room [8]valuePair

	for todo := room[:0]; ; {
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

		switch ka, kb := kindOf(a), kindOf(b); {
		case ka >= kindFn || kb >= kindFn:
			return 0, false
		case ka < kb:
			return -1, true
		case ka > kb:
			return 1, true
		case ka == kindBlock:
			x, _ := Items(a)
			y, _ := Items(b)

			// The items in turn, and when those there are in both are the same, the shorter comes first.
			if len(x) != len(y) {
				todo = append(todo, {Small(len(x)), Small(len(y))})
			}

			if n := min(len(x), len(y)); n > 0 {
				for i := n - 1; i > 0; i-- {
					todo = append(todo, {x[i], y[i]})
				}

				a, b = x[0], y[0]

				continue
			}
		case ka == kindBytes:
			if c := strings.Compare(string(a.(Bytes)), string(b.(Bytes))); c != 0 {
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

// equal compares two values, and gives whether they are equal, or an error message when the comparison reaches a function (SPEC.md section 5.2). It visits the items of blocks in order, and stops at the first difference, so a value after the difference is not reached.
func equal(a, b Value) (bool, string) {
	// Bytes are compared by name and by key, and need none of what follows.
	if x, ok := a.(Bytes); ok {
		if y, ok := b.(Bytes); ok {
			return x == y, ""
		}
	}

	return equalWalked(a, b)
}

// equalWalked is equal of any two values.
func equalWalked(a, b Value) (bool, string) {
	// Most comparisons need no more room than this.
	var room [8]valuePair

	todo := room[:0]

	for {
		ka, kb := kindOf(a), kindOf(b)
		if ka == kindFn || kb == kindFn {
			return false, "equal of a function"
		}

		if ka != kb {
			return false, ""
		}

		switch ka {
		case kindInt:
			if compare(a, b) != 0 {
				return false, ""
			}
		case kindBytes:
			if a.(Bytes) != b.(Bytes) {
				return false, ""
			}
		case kindBlock:
			x, _ := Items(a)
			y, _ := Items(b)

			if len(x) != len(y) {
				return false, ""
			}

			if len(x) > 0 {
				for i := len(x) - 1; i > 0; i-- {
					todo = append(todo, {x[i], y[i]})
				}

				a, b = x[0], y[0]

				continue
			}
		case kindMap:
			ma, mb := a.(*Map), b.(*Map)
			if ma.Len() != mb.Len() {
				return false, ""
			}

			// The values are put on the slice so that they come off it in increasing order of their keys, whatever the shapes of the trees. A key that b lacks is a pair of no values, which ends the walk when it is reached.
			from := len(todo)

			ma.Each(func(key, val Value) bool {
				other, ok := mb.Get(key)
				if !ok {
					todo = append(todo, {})

					return false
				}

				todo = append(todo, {val, other})

				return true
			})
			slices.Reverse(todo[from:])
		}

		if len(todo) == 0 {
			return true, ""
		}

		next := todo[len(todo)-1]
		todo = todo[:len(todo)-1]

		if next.a == nil {
			return false, ""
		}

		a, b = next.a, next.b
	}
}
