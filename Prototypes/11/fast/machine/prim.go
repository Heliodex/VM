package machine

import (
	"fmt"
	"strings"
)

// primitive is the number of arguments of a primitive, and what it does with them: it gives the result, or the message when it is an error, and no message when it is not. The arguments past its arity are nil.
type primitive struct {
	arity int
	apply func(a, b, c Value) (Value, string)
}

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

const (
	badKey = "a map key with a function or a map in it"
	// maxArity is the most arguments of any.
	maxArity = 3
	notAMap = "a map operation on a value that is not a map"
	notAPosition = "a position in bytes that is not an integer"
	notBytes = "an operation on bytes of a value that is not bytes"
)

var primitives = [16]primitive{
	primAdd: {
		arity: 2,
		apply: arithmetic(primAdd),
	},
	primSub: {
		arity: 2,
		apply: arithmetic(primSub),
	},
	primMul: {
		arity: 2,
		apply: arithmetic(primMul),
	},
	primDiv: {
		arity: 2,
		apply: arithmetic(primDiv),
	},
	primMod: {
		arity: 2,
		apply: arithmetic(primMod),
	},
	primLt: {
		arity: 2,
		apply: less,
	},
	primEq: {
		arity: 2,
		apply: same,
	},
	primEmpty: {
		arity: 0,
		apply: empty,
	},
	primPut: {
		arity: 3,
		apply: put,
	},
	primEntries: {
		arity: 1,
		apply: entries,
	},
	primLength: {
		arity: 1,
		apply: length,
	},
	primAt: {
		arity: 2,
		apply: at,
	},
	primSlice: {
		arity: 3,
		apply: slice,
	},
	primJoin: {
		arity: 1,
		apply: join,
	},
	primPack: {
		arity: 1,
		apply: pack,
	},
	primRemove: {
		arity: 2,
		apply: remove,
	},
}

// arithmetic is add to mod of any two integers.
func arithmetic(op int) func(a, b, _ Value) (Value, string) {
	return func(a, b, _ Value) (Value, string) {
		if !isInt(a) || !isInt(b) {
			return nil, fmt.Sprintf("the integer operation %d needs integers", op)
		}

		return calculate(op, a, b)
	}
}

// arity is the number of arguments of a primitive, or -1 when there is none of this number.
func arity(n int) int {
	if n < 0 || n >= len(primitives) {
		return -1
	}

	return primitives[n].arity
}

func empty(_, _, _ Value) (Value, string) {
	return (*Map)(nil), ""
}

func entries(m, _, _ Value) (Value, string) {
	table, ok := m.(*Map)
	if !ok {
		return nil, notAMap
	}

	return table.entries(Nil), ""
}

// join is the bytes of a list of runs, one after another.
func join(list, _, _ Value) (Value, string) {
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

func length(v, _, _ Value) (Value, string) {
	s, ok := v.(Bytes)
	if !ok {
		return nil, notBytes
	}

	return Small(len(s)), ""
}

func less(a, b, _ Value) (Value, string) {
	c, ok := order(a, b)
	if !ok {
		return nil, "< of a function or a map"
	}

	return Bool(c < 0), ""
}

// pack is the bytes with the numbers of a list.
func pack(list, _, _ Value) (Value, string) {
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

// position is v as a position in s, or past its end: an integer that is no Small is out of range as surely as -1 is.
func position(v Value, s Bytes) int {
	if i, ok := v.(Small); ok && i >= 0 && i <= Small(len(s)) {
		return int(i)
	}

	return -1
}

func at(v, index, _ Value) (Value, string) {
	s, ok := v.(Bytes)

	switch {
	case !ok:
		return nil, notBytes
	case !isInt(index):
		return nil, notAPosition
	}

	i := position(index, s)
	if i < 0 || i == len(s) {
		return nil, "a byte that the bytes do not have"
	}

	return Small(s[i]), ""
}

func put(m, key, val Value) (Value, string) {
	table, ok := m.(*Map)

	switch {
	case !ok:
		return nil, notAMap
	case !isKey(key):
		return nil, badKey
	}

	return table.Put(key, val), ""
}

func remove(m, key, _ Value) (Value, string) {
	table, ok := m.(*Map)

	switch {
	case !ok:
		return nil, notAMap
	case !isKey(key):
		return nil, badKey
	}

	return table.remove(key), ""
}

func same(a, b, _ Value) (Value, string) {
	eq, msg := equal(a, b)
	if msg != "" {
		return nil, msg
	}

	return Bool(eq), ""
}

func slice(v, from, to Value) (Value, string) {
	s, ok := v.(Bytes)

	switch {
	case !ok:
		return nil, notBytes
	case !isInt(from) || !isInt(to):
		return nil, notAPosition
	}

	i, j := position(from, s), position(to, s)
	if i < 0 || j < i {
		return nil, "a slice that the bytes do not have"
	}

	return s[i:j], ""
}
