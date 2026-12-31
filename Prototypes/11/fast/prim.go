package fast

import "fmt"

// bit is the integer 1 for true, and 0 for false.
func bit(b bool) Value {
	if b {
		return Small(1)
	}

	return Small(0)
}

// less is < on anything but two Smalls, by the order of keys (key.go). A function or a map that the comparison reaches is an error.
func less(a, b Value) (Value, string) {
	c, ok := order(a, b)
	if !ok {
		return nil, "< of a function or a map"
	}

	return bit(c < 0), ""
}

// prim applies primitive tag to vals (../../10/SPEC.md section 4). It gives the result, or a message when the primitive is an error. The message is empty when there is none.
func prim(tag int, vals []Value) (Value, string) {
	if tag >= 0 && tag <= 4 && (!isInt(vals[0]) || !isInt(vals[1])) {
		// Tags 0 to 4 are the integer operations; < (5) and = (6) are below.
		return nil, fmt.Sprintf("the integer operation %d needs integers", tag)
	}

	switch tag {
	case 0:
		return add(vals[0], vals[1]), ""
	case 1:
		return sub(vals[0], vals[1]), ""
	case 2:
		return mul(vals[0], vals[1]), ""
	case 3:
		if sign(vals[1]) == 0 {
			return nil, "division by zero"
		}

		return divFloor(vals[0], vals[1]), ""
	case 4:
		if sign(vals[1]) == 0 {
			return nil, "modulus by zero"
		}

		return modFloor(vals[0], vals[1]), ""
	case primLess:
		if x, ok := vals[0].(Small); ok {
			if y, ok := vals[1].(Small); ok {
				return bit(x < y), ""
			}
		}

		return less(vals[0], vals[1])
	case primEq:
		// Most comparisons are of two integers, such as a character against a literal.
		if x, ok := vals[0].(Small); ok {
			if y, ok := vals[1].(Small); ok {
				return bit(x == y), ""
			}
		}

		same, msg := deepEqual(vals[0], vals[1])
		if msg != "" {
			return nil, msg
		}

		return bit(same), ""
	case primEmpty:
		return (*Map)(nil), ""
	case primEntries:
		m, ok := vals[0].(*Map)
		if !ok {
			return nil, "a map operation on a value that is not a map"
		}

		return m.entries(NIL), ""
	case primGet, primPut:
		m, ok := vals[0].(*Map)
		if !ok {
			return nil, "a map operation on a value that is not a map"
		}

		if !isKey(vals[1]) {
			return nil, "a map key with a function or a map in it"
		}

		if tag == primPut {
			return m.Put(vals[1], vals[2]), ""
		}

		if v, ok := m.Get(vals[1]); ok {
			return v, ""
		}

		return vals[2], ""
	}

	return nil, fmt.Sprintf("primitive %d does not exist", tag)
}
