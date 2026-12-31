package fast

import "slices"

// valuePair is two values that are still to be compared.
type valuePair struct {
	a, b Value
}

// deepEqual compares two values, and gives whether they are the same, or an error message when the comparison reaches a value it cannot compare. It visits the heads and the tails in order, and stops at the first difference, so a value after the difference is not reached.
//
// Two values are the same when they have the same kind and the same contents: integers by value, nil, cells by head and tail, constructors by tag and payload, maps by their keys and values. A function is an error when the walk reaches it: it has no a comparison that is well defined on the values it stands for.
//
// What is still to be compared is kept in a slice, not on Go's stack, so values of any depth can be compared.
func deepEqual(a, b Value) (bool, string) {
	// Most comparisons need no more room than this.
	var room [8]valuePair

	todo := room[:0]

	for {
		ka, kb := KindOf(a), KindOf(b)

		if ka == 3 || kb == 3 {
			return false, "equal of a function"
		}

		if ka != kb {
			return false, ""
		}

		switch ka {
		case 0:
			if compare(a, b) != 0 {
				return false, ""
			}
		case 1:
		case 2:
			ca, cb := a.(*Cell), b.(*Cell)
			todo = append(todo, {ca.Tail, cb.Tail})
			a, b = ca.Head, cb.Head

			continue
		case 5:
			ca, cb := a.(*Con), b.(*Con)
			if ca.Tag != cb.Tag {
				return false, ""
			}

			a, b = ca.Payload, cb.Payload

			continue
		case 7:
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
