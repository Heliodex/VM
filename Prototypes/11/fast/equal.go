package fast

// deepEqual compares two values, and gives whether they are the same, or an error message when the comparison reaches a value it cannot compare. It visits the heads and the tails in order, and stops at the first difference, so a value after the difference is not reached.
//
// Two values are the same when they have the same kind and the same contents: integers by value, nil, cells by head and tail, constructors by tag and payload, maps by their keys and values. A function is an error when the walk reaches it: it has no a comparison that is well defined on the values it stands for.
//
// The walk is a loop over tails, so a long list uses no more Go stack than a short one.
func deepEqual(a, b Value) (bool, string) {
	for {
		if KindOf(a) == 3 {
			return false, "equal of a function"
		}

		if KindOf(b) == 3 {
			return false, "equal of a function"
		}

		ka, kb := KindOf(a), KindOf(b)
		if ka != kb {
			return false, ""
		}

		switch ka {
		case 0:
			return compare(a, b) == 0, ""
		case 1:
			return true, ""
		case 2:
			ca, cb := a.(*Cell), b.(*Cell)

			if same, msg := deepEqual(ca.Head, cb.Head); msg != "" || !same {
				return false, msg
			}

			a, b = ca.Tail, cb.Tail
		case 5:
			ca, cb := a.(*Con), b.(*Con)
			if ca.Tag != cb.Tag {
				return false, ""
			}

			a, b = ca.Payload, cb.Payload
		case 7:
			return equalMaps(a.(*Map), b.(*Map))
		default:
			panic("fast: a value of no kind")
		}
	}
}

// equalMaps compares two maps in increasing order of their keys, whatever the shapes of their trees.
func equalMaps(a, b *Map) (same bool, msg string) {
	if a.Len() != b.Len() {
		return false, ""
	}

	same = a.Each(func(key, val Value) bool {
		other, ok := b.Get(key)
		if !ok {
			return false
		}

		ok, msg = deepEqual(val, other)

		return ok
	})

	return same, msg
}
