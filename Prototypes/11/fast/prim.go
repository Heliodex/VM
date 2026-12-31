package fast

import (
	"fmt"
	"strings"
)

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
	case primLength, primAt, primSlice:
		return onBytes(tag, vals)
	case primJoin:
		return joinBytes(vals[0])
	case primPack:
		return packBytes(vals[0])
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

// onBytes is length, at or slice (../SPEC.md section 5).
func onBytes(tag int, vals []Value) (Value, string) {
	s, ok := vals[0].(Bytes)
	if !ok {
		return nil, "an operation on bytes of a value that is not bytes"
	}

	if tag == primLength {
		return Small(len(s)), ""
	}

	// An index that is no Small is out of range as surely as -1 is.
	position := func(v Value) int {
		if i, ok := v.(Small); ok && i >= 0 && i <= Small(len(s)) {
			return int(i)
		}

		return -1
	}

	if !isInt(vals[1]) || tag == primSlice && !isInt(vals[2]) {
		return nil, "a position in bytes that is not an integer"
	}

	i := position(vals[1])

	if tag == primAt {
		if i < 0 || i == len(s) {
			return nil, "a byte that the bytes do not have"
		}

		return Small(s[i]), ""
	}

	j := position(vals[2])
	if i < 0 || j < i {
		return nil, "a slice that the bytes do not have"
	}

	return s[i:j], ""
}

// joinBytes is the bytes of a list of runs, one after another.
func joinBytes(list Value) (Value, string) {
	var n int

	for v := list; v != NIL; {
		c, ok := v.(*Cell)
		if !ok {
			return nil, "join of a value that is not a list"
		}

		s, ok := c.Head.(Bytes)
		if !ok {
			return nil, "join of an item that is not bytes"
		}

		n += len(s)
		v = c.Tail
	}

	var b strings.Builder

	b.Grow(n)

	for v := list; v != NIL; v = v.(*Cell).Tail {
		b.WriteString(string(v.(*Cell).Head.(Bytes)))
	}

	return Bytes(b.String()), ""
}

// packBytes is the bytes with the numbers of a list.
func packBytes(list Value) (Value, string) {
	var n int

	for v := list; v != NIL; n++ {
		c, ok := v.(*Cell)
		if !ok {
			return nil, "pack of a value that is not a list"
		}

		if x, ok := c.Head.(Small); !ok || x < 0 || x > 255 {
			return nil, "pack of an item that is no byte"
		}

		v = c.Tail
	}

	var b strings.Builder

	b.Grow(n)

	for v := list; v != NIL; v = v.(*Cell).Tail {
		b.WriteByte(byte(v.(*Cell).Head.(Small)))
	}

	return Bytes(b.String()), ""
}
