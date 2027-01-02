// Package machine is the machine of ../../SPEC.md: a program is a table of definitions, and a run applies its entry to a value. It knows nothing of the languages whose programs it runs, or of the tools that make them.
//
// Integers are Small (any integer that fits in int64) or *big.Int (any other integer). The two never overlap: a result that fits in int64 is always a Small, so equal integers have one representation.
//
// A block of none is Nil, a block of two is a *Pair, so that lists take no more memory than they need, and any other is a *Block. A program cannot tell. BlockOf makes each, and Items reads each.
package machine

import "slices"
import "math/big"

type (
	// A block of few items is one allocation, the items beside it. The sizes are those of the commonest: a tag and no more than three fields.
	block1 struct {
		Block

		a [1]Value
	}

	block3 struct {
		Block

		a [3]Value
	}

	block4 struct {
		Block

		a [4]Value
	}

	// Value is one of: Small, *big.Int, Bytes, NilT, *Pair, *Block, *Fn or *Map.
	Value any

	// Small is an integer that fits in an int64.
	Small int64

	// Bytes is a row of bytes. A slice of one shares it.
	Bytes string

	// NilT is the block of none. There is one, Nil.
	NilT struct{}

	// Pair is the block of two items.
	Pair [2]Value

	// Block is a block of one item, or of three or more.
	Block struct {
		Items []Value
	}

	// Fn is a function value: a definition and the arguments it has so far, which are fewer than its arity.
	Fn struct {
		Def *Def
		Args []Value
	}
)

// The kinds of values, in the order of SPEC.md section 5.1.
const (
	kindInt = iota
	kindBytes
	kindBlock
	kindFn
	kindMap
)

// Nil is the block of none, the empty list.
var Nil Value = NilT{}

// Items are the items of a block, and false for a value that is no block. They are the block's own, and are not to be changed.
func Items(v Value) ([]Value, bool) {
	switch x := v.(type) {
	case *Block:
		return x.Items, true
	case *Pair:
		return x[:], true
	case NilT:
		return nil, true
	}

	return nil, false
}

// ListItems are the items of a list, and false for a value that is no list.
func ListItems(v Value) (items []Value, ok bool) {
	for v != Nil {
		p, ok := v.(*Pair)
		if !ok {
			return nil, false
		}

		items = append(items, p[0])
		v = p[1]
	}

	return items, true
}

// ListOf is the list of the items: [] or [head, tail].
func ListOf(items ...Value) Value {
	v := Nil

	for _, item := range slices.Backward(items) {
		v = &Pair{item, v}
	}

	return v
}

func kindOf(v Value) int {
	switch v.(type) {
	case *Block, *Pair, NilT:
		return kindBlock
	case *Fn:
		return kindFn
	case *Map:
		return kindMap
	case *big.Int, Small:
		return kindInt
	case Bytes:
		return kindBytes
	}

	panic("machine: a value of no kind")
}

// newBlock is a block of n items, for the caller to write.
func newBlock(n int) *Block {
	switch n {
	case 1:
		b := &block1{}
		b.Items = b.a[:]

		return &b.Block
	case 3:
		b := &block3{}
		b.Items = b.a[:]

		return &b.Block
	case 4:
		b := &block4{}
		b.Items = b.a[:]

		return &b.Block
	}

	return {
		Items: make([]Value, n),
	}
}

// BlockOf is the block of the items, which it does not keep.
func BlockOf(items ...Value) Value {
	switch len(items) {
	case 0:
		return Nil
	case 2:
		return &Pair{items[0], items[1]}
	}

	b := newBlock(len(items))

	copy(b.Items, items)

	return b
}
