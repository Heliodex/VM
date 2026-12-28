// Package fast is the machine of Prototype 9 (../SPEC.md): a program is a table of definitions, run on Go.
//
// Integers are Small (any integer that fits in int64) or *big.Int (any other integer). The two never overlap: a result that fits in int64 is always a Small, so equal integers have one representation.
package fast

import "math/big"

type (
	// Def is a definition of a program's table. One with arity 1 or more is a function; one with arity 0 is a top-level value.
	Def struct {
		Index, Arity int
		// Line and File are where the function was written, for reporting where a run stopped. Line is 0 when it is not known.
		Line int
		File string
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

	// NilT is the nil value, the empty list. There is one.
	NilT struct{}

	// Small is an integer that fits in an int64.
	Small int64

	// Value is one of: Small, *big.Int, NilT, *Cell, *Con, *Fn or *Map.
	Value any

	// Cell is a pair (Head . Tail).
	Cell struct {
		Head, Tail Value
	}

	// Con is a constructor: a tag and a payload.
	Con struct {
		Tag int
		Payload Value
	}
)

// NIL is the nil value.
var NIL Value = NilT{}

// KindOf is the kind number of a value (SPEC.md section 1).
func KindOf(v Value) int {
	switch v.(type) {
	case *Cell:
		return 2
	case *Con:
		return 5
	case *Fn:
		return 3
	case *Map:
		return 7
	case *big.Int, Small:
		return 0
	case NilT:
		return 1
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
