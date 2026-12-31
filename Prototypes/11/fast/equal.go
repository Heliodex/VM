package fast

import "slices"

// valuePair is two values that are still to be compared.
type valuePair struct {
	a, b Value
}

// deepEqual compares two values, and gives whether they are the same, or an error message when the comparison reaches a value it cannot compare. It visits the items of blocks in order, and stops at the first difference, so a value after the difference is not reached.
//
// Two values are the same when they have the same kind and the same contents: integers by value, bytes byte by byte, blocks by their widths and then item by item, maps by their keys and values. A function is an error when the walk reaches it: it has no a comparison that is well defined on the values it stands for.
//
// What is still to be compared is kept in a slice, not on Go's stack, so values of any depth can be compared.
func deepEqual(a, b Value) (bool, string) {
	// Most comparisons need no more room than this.
	var room [8]valuePair

	todo := room[:0]

	for {
		ka, kb := KindOf(a), KindOf(b)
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
			switch x := a.(type) {
			case *Block:
				y, ok := b.(*Block)
				if !ok || len(x.Fields) != len(y.Fields) {
					return false, ""
				}

				for i := len(x.Fields) - 1; i > 0; i-- {
					todo = append(todo, {
						a: x.Fields[i],
						b: y.Fields[i],
					})
				}

				a, b = x.Fields[0], y.Fields[0]

				continue
			case *Cell:
				y, ok := b.(*Cell)
				if !ok {
					return false, ""
				}

				todo = append(todo, {
					a: x.Tail,
					b: y.Tail,
				})
				a, b = x.Head, y.Head

				continue
			case NilT:
				if _, ok := b.(NilT); !ok {
					return false, ""
				}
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

				todo = append(todo, {
					a: val,
					b: other,
				})

				return true
			})
			slices.Reverse(todo[from:])
		default:
			panic("fast: a value of no kind")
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
