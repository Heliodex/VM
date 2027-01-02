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

// primitive is the number of arguments of a primitive, and what it does with them: it gives the result, or the message when it is an error, and no message when it is not. The arguments past its arity are nil.
type primitive struct {
	arity int
	apply func(a, b, c Value) (Value, string)
}

// maxArity is the most arguments of any.
const maxArity = 3

var primitives = [...]primitive{
	primAdd: {2, arithmetic(primAdd)},
	primSub: {2, arithmetic(primSub)},
	primMul: {2, arithmetic(primMul)},
	primDiv: {2, arithmetic(primDiv)},
	primMod: {2, arithmetic(primMod)},
	primLt: {2, less},
	primEq: {2, same},
	primEmpty: {0, empty},
	primPut: {3, put},
	primEntries: {1, entries},
	primLength: {1, length},
	primAt: {2, at},
	primSlice: {3, slice},
	primJoin: {1, join},
	primPack: {1, pack},
	primRemove: {2, remove},
}

// arity is the number of arguments of a primitive, or -1 when there is none of this number.
func arity(n int) int {
	if n < 0 || n >= len(primitives) {
		return -1
	}

	return primitives[n].arity
}

func less(a, b, _ Value) (Value, string) {
	c, ok := order(a, b)
	if !ok {
		return nil, "< of a function or a map"
	}

	return Bool(c < 0), ""
}

func same(a, b, _ Value) (Value, string) {
	eq, msg := equal(a, b)
	if msg != "" {
		return nil, msg
	}

	return Bool(eq), ""
}

const notAMap = "a map operation on a value that is not a map"

const badKey = "a map key with a function or a map in it"

func empty(_, _, _ Value) (Value, string) {
	return (*Map)(nil), ""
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

func entries(m, _, _ Value) (Value, string) {
	table, ok := m.(*Map)
	if !ok {
		return nil, notAMap
	}

	return table.entries(Nil), ""
}

const notBytes = "an operation on bytes of a value that is not bytes"

const notAPosition = "a position in bytes that is not an integer"

func length(v, _, _ Value) (Value, string) {
	s, ok := v.(Bytes)
	if !ok {
		return nil, notBytes
	}

	return Small(len(s)), ""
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

// arithmetic is add to mod of any two integers.
func arithmetic(op int) func(a, b, _ Value) (Value, string) {
	return func(a, b, _ Value) (Value, string) {
		if !isInt(a) || !isInt(b) {
			return nil, fmt.Sprintf("the integer operation %d needs integers", op)
		}

		return calculate(op, a, b)
	}
}
