// Package fast is the machine of Prototype 11 (../../10/SPEC.md): a program is a table of definitions, run on Go.
//
// Integers are Small (any integer that fits in int64) or *big.Int (any other integer). The two never overlap: a result that fits in int64 is always a Small, so equal integers have one representation.
package fast

import (
	"math/big"
	"slices"
)

type (
	// Def is a definition of a program's table. One with arity 1 or more is a function; one with arity 0 is a top-level value.
	Def struct {
		Index, Arity int
		// Line is where the function was written, for reporting where a run stopped, with its file's number (l3.go, Place). It is 0 when that is not known.
		Line int
		// Slots is how long a frame of the body grows: its arguments and the lets inside one another. It only sizes frames, so that a let does not copy its frame.
		Slots int
		Body *Node
		// fn is the function with no arguments yet, made once so that `global` allocates nothing.
		fn *Fn
	}

	// Program is a table of definitions and the number of the one to run, which has arity 1.
	Program struct {
		Defs []*Def
		Entry int
	}

	// Fn is a function value: a definition and the arguments it has so far, which are fewer than its arity.
	Fn struct {
		Def *Def
		Args []Value
	}

	// NilT is the block of none, the empty list. There is one.
	NilT struct{}

	// Small is an integer that fits in an int64.
	Small int64

	// Bytes is a row of bytes (../SPEC.md section 1). A slice of one shares it.
	Bytes string

	// Value is one of: Small, *big.Int, Bytes, NilT, *Cell, *Block, *Fn or *Map.
	Value any

	// Cell is the block of two, such as a list that is not empty: its head and its tail.
	Cell struct {
		Head, Tail Value
	}
)

// The kinds of values, in the order of keys.
const (
	kindInt = iota
	kindBytes
	kindBlock
	kindFn
	kindMap
)

// NIL is the nil value.
var NIL Value = NilT{}

// KindOf is the kind number of a value: integers, bytes, blocks, functions and maps, in this order.
func KindOf(v Value) int {
	switch v.(type) {
	case *Block, *Cell, NilT:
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

	panic("fast: a value of no kind")
}

// NewDef is a definition. Its body may be set afterwards, so that bodies can name definitions that come later.
func NewDef(index, arity int, body *Node) *Def {
	d := &Def{
		Index: index,
		Arity: arity,
		Body: body,
	}
	d.fn = &Fn{
		Def: d,
	}

	return d
}

// mark sets simple on the nodes that may be evaluated by Go's recursion: those that call nothing, compute no top-level value and are at most maxHeight tall. It gives the most lets of the body that are inside one another, lookups that find their key counted with them.
//
// The nodes are listed, each before its parts, and then taken from the last, so a form of any depth is walked without Go's recursion.
func mark(body *Node) int {
	// shape is a node's height, or more than maxHeight when it is not simple, and its lets.
	type shape struct {
		height, lets int
	}

	order := []*Node{body}

	for i := 0; i < len(order); i++ {
		order = append(order, order[i].Kids...)
	}

	// done holds the shapes of the nodes whose parent is still to come. The parts of the node at hand are the first of them that were put there and are still there, so it is a queue.
	done := make([]shape, len(order))

	var head, tail int

	for _, n := range slices.Backward(order) {
		height, lets := 1, 0

		// Its parts are next in the queue, the last of them first.
		for i := range slices.Backward(n.Kids) {
			k := done[head]
			head++
			height = max(height, k.height+1)

			if n.Op == OpLet && i == 1 || n.Op == OpLookup && i == 2 {
				k.lets++
			}

			lets = max(lets, k.lets)
		}

		// A fall goes to a part of the tree that is not under it, which quick does not follow.
		if n.Op == OpCall || n.Op == OpFall || n.Op == OpGlobal && n.Def.Arity == 0 {
			height = maxHeight + 1
		}

		// A constructor with no value is the same wherever it is made, so it is made once.
		if n.Op == OpMake && len(n.Kids) == 1 && n.Kids[0].Op == OpLit {
			n.Lit = block({n.Kids[0].Lit})
		}

		height = min(height, maxHeight+1)
		n.simple = height <= maxHeight
		done[tail] = {
			height: height,
			lets: lets,
		}
		tail++
	}

	return done[tail-1].lets
}

// setBody gives a definition its body.
func (d *Def) setBody(body *Node) error {
	if err := resolve(body, d.Arity); err != nil {
		return err
	}

	d.Body = body
	d.Slots = d.Arity + mark(body)

	return nil
}
