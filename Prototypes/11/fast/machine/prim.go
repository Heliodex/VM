package machine

import (
	"fmt"
	"strings"
)

// The primitives (../../SPEC.md section 5), by their numbers.
const (
	primAdd = iota
	primSub
	primMul
	primDiv
	primMod
	primLt
	primEq
	primEmpty
	primPut
	primEntries
	primLength
	primAt
	primSlice
	primJoin
	primPack
	primRemove
)

// primArity is the number of arguments of each primitive.
var primArity = [...]int{
	primAdd: 2,
	primSub: 2,
	primMul: 2,
	primDiv: 2,
	primMod: 2,
	primLt: 2,
	primEq: 2,
	primEmpty: 0,
	primPut: 3,
	primEntries: 1,
	primLength: 1,
	primAt: 2,
	primSlice: 3,
	primJoin: 1,
	primPack: 1,
	primRemove: 2,
}

// maxArity is the most of them.
const maxArity = 3

// arity is the number of arguments of a primitive, or -1 when there is none of this number.
func arity(n int) int {
	if n < 0 || n >= len(primArity) {
		return -1
	}

	return primArity[n]
}

// join is the bytes of a list of runs, one after another.
func join(list Value) (Value, string) {
	var n int

	for v := list; v != Nil; {
		c, ok := v.(*Pair)
		if !ok {
			return nil, "join of a value that is not a list"
		}

		s, ok := c[0].(Bytes)
		if !ok {
			return nil, "join of an item that is not bytes"
		}

		n += len(s)
		v = c[1]
	}

	var b strings.Builder

	b.Grow(n)

	for v := list; v != Nil; v = v.(*Pair)[1] {
		b.WriteString(string(v.(*Pair)[0].(Bytes)))
	}

	return Bytes(b.String()), ""
}

// pack is the bytes with the numbers of a list.
func pack(list Value) (Value, string) {
	var n int

	for v := list; v != Nil; n++ {
		c, ok := v.(*Pair)
		if !ok {
			return nil, "pack of a value that is not a list"
		}

		if x, ok := c[0].(Small); !ok || x < 0 || x > 255 {
			return nil, "pack of an item that is no byte"
		}

		v = c[1]
	}

	var b strings.Builder

	b.Grow(n)

	for v := list; v != Nil; v = v.(*Pair)[1] {
		b.WriteByte(byte(v.(*Pair)[0].(Small)))
	}

	return Bytes(b.String()), ""
}

// onBytes is length, at or slice.
func onBytes(n int, vals []Value) (Value, string) {
	s, ok := vals[0].(Bytes)
	if !ok {
		return nil, "an operation on bytes of a value that is not bytes"
	}

	if n == primLength {
		return Small(len(s)), ""
	}

	// An index that is no Small is out of range as surely as -1 is.
	position := func(v Value) int {
		if i, ok := v.(Small); ok && i >= 0 && i <= Small(len(s)) {
			return int(i)
		}

		return -1
	}

	if !isInt(vals[1]) || n == primSlice && !isInt(vals[2]) {
		return nil, "a position in bytes that is not an integer"
	}

	i := position(vals[1])

	if n == primAt {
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

// prim applies primitive n to vals, as many as its arity. It gives the result, or a message when the primitive is an error. The message is empty when there is none.
func prim(n int, vals []Value) (Value, string) {
	// add to mod are on integers.
	if n <= primMod && (!isInt(vals[0]) || !isInt(vals[1])) {
		return nil, fmt.Sprintf("the integer operation %d needs integers", n)
	}

	switch n {
	case primAdd:
		return add(vals[0], vals[1]), ""
	case primSub:
		return sub(vals[0], vals[1]), ""
	case primMul:
		return mul(vals[0], vals[1]), ""
	case primDiv:
		if sign(vals[1]) == 0 {
			return nil, "division by zero"
		}

		q, _ := floorDivMod(vals[0], vals[1])

		return q, ""
	case primMod:
		if sign(vals[1]) == 0 {
			return nil, "modulus by zero"
		}

		_, r := floorDivMod(vals[0], vals[1])

		return r, ""
	case primLt:
		if x, ok := vals[0].(Small); ok {
			if y, ok := vals[1].(Small); ok {
				return Bool(x < y), ""
			}
		}

		c, ok := order(vals[0], vals[1])
		if !ok {
			return nil, "< of a function or a map"
		}

		return Bool(c < 0), ""
	case primEq:
		// Most comparisons are of two integers, such as a character against a literal.
		if x, ok := vals[0].(Small); ok {
			if y, ok := vals[1].(Small); ok {
				return Bool(x == y), ""
			}
		}

		same, msg := equal(vals[0], vals[1])
		if msg != "" {
			return nil, msg
		}

		return Bool(same), ""
	case primEmpty:
		return (*Map)(nil), ""
	case primPut, primEntries, primRemove:
		m, ok := vals[0].(*Map)
		if !ok {
			return nil, "a map operation on a value that is not a map"
		}

		if n == primEntries {
			return m.entries(Nil), ""
		}

		if !isKey(vals[1]) {
			return nil, "a map key with a function or a map in it"
		}

		if n == primRemove {
			return m.Remove(vals[1]), ""
		}

		return m.Put(vals[1], vals[2]), ""
	case primLength, primAt, primSlice:
		return onBytes(n, vals)
	case primJoin:
		return join(vals[0])
	case primPack:
		return pack(vals[0])
	}

	panic("machine: a primitive that does not exist")
}
