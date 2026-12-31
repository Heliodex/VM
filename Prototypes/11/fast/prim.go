package fast

import "fmt"

// bit is the integer 1 for true, and 0 for false.
func bit(b bool) Value {
	if b {
		return Small(1)
	}

	return Small(0)
}

// less is < on anything but two Smalls: two integers, or two Strs, which are ordered by their code points, a prefix first, as map keys are (key.go).
func less(a, b Value) (Value, string) {
	if isInt(a) && isInt(b) {
		return bit(compare(a, b) < 0), ""
	}

	if x, ok := codesOf(a); ok {
		if y, ok := codesOf(b); ok {
			return bit(order(x, y) < 0), ""
		}
	}

	return nil, "< needs two integers or two strings"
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
	case 7:
		return Small(KindOf(vals[0])), ""
	case 8:
		c, ok := vals[0].(*Cell)
		if !ok {
			return nil, "head of a value that is not a cell"
		}

		return c.Head, ""
	case 9:
		c, ok := vals[0].(*Cell)
		if !ok {
			return nil, "tail of a value that is not a cell"
		}

		return c.Tail, ""
	case 10:
		if c, ok := vals[0].(*Con); ok {
			return Small(c.Tag), ""
		}

		return Small(-1), ""
	case 11:
		c, ok := vals[0].(*Con)
		if !ok {
			return nil, "payload of a value that is not a constructor"
		}

		return c.Payload, ""
	case primCons:
		return &Cell{
			Head: vals[0],
			Tail: vals[1],
		}, ""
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
