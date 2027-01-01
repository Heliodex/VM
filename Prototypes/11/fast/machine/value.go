// Package machine is the machine of ../../SPEC.md: a program is a table of definitions, and a run applies its entry to a value. It knows nothing of the languages whose programs it runs, or of the tools that make them.
//
// Integers are Small (any integer that fits in int64) or *big.Int (any other integer). The two never overlap: a result that fits in int64 is always a Small, so equal integers have one representation.
//
// A block of none is Nil, a block of two is a *Pair, so that lists take no more memory than they need, and any other is a *Block. A program cannot tell. BlockOf makes each, and Items reads each.
package machine

import "math/big"

type (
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

// newBlock is a block of n items, for the caller to write. A small one is one allocation, its items beside it.
func newBlock(n int) *Block {
	switch n {
	case 1:
		b := &struct {
			Block

			a [1]Value
		}{}
		b.Items = b.a[:]

		return &b.Block
	case 3:
		b := &struct {
			Block

			a [3]Value
		}{}
		b.Items = b.a[:]

		return &b.Block
	case 4:
		b := &struct {
			Block

			a [4]Value
		}{}
		b.Items = b.a[:]

		return &b.Block
	}

	return {
		Items: make([]Value, n),
	}
}

// newFn is a function of def with n arguments, for the caller to write. Like a small block, it is one allocation with one or two.
func newFn(def *Def, n int) *Fn {
	switch n {
	case 1:
		f := &struct {
			Fn

			a [1]Value
		}{}
		f.Def, f.Args = def, f.a[:]

		return &f.Fn
	case 2:
		f := &struct {
			Fn

			a [2]Value
		}{}
		f.Def, f.Args = def, f.a[:]

		return &f.Fn
	}

	return {
		Def: def,
		Args: make([]Value, n),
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

// ListOf is the list of the items: [] or [head, tail].
func ListOf(items ...Value) Value {
	v := Nil

	for i := len(items) - 1; i >= 0; i-- {
		v = &Pair{items[i], v}
	}

	return v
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
