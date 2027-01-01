package machine

type (
	// Program is a table of definitions and the number of the one to run, which has arity 1.
	Program struct {
		Defs []*Def
		Entry int
	}

	// Def is a definition of a program's table. One with arity 1 or more is a function; one with arity 0 is a top-level value.
	Def struct {
		Index, Arity int
		// body is given by SetBody, and slots is how long a frame of it grows: its arguments and the lets and lookups inside one another. It only sizes frames, so that a let does not copy its frame.
		body *Node
		slots int
		// fn is the function with no arguments yet, made once so that `global` allocates nothing.
		fn *Fn
	}

	// Op is the kind of a form (../../SPEC.md section 3). Its number is its tag in the binary format.
	Op uint8

	// Node is a form, with its parts resolved, so the machine reads it without looking anything up. Its parts are in Kids, in the order of SPEC.md section 3:
	//
	//	lit:     Lit
	//	local:   Index
	//	global:  Def
	//	call:    Kids = f, e1 … en
	//	if:      Kids = c, t, e
	//	let:     Kids = e, b
	//	prim:    Prim, Kids = the arguments
	//	make:    Kids = the items
	//	field:   Index, Kids = e
	//	switch:  Kids = e, b1 … bn, d, with Labels = the labels of b1 … bn
	//	fall:
	//	lookup:  Kids = m, k, found, missing
	Node struct {
		Op Op
		// height is how tall the form is, or past maxHeight when Go's recursion may not evaluate it (check.go).
		height uint8
		// Lit is the constant of a lit, and of a make whose parts are all constants, the block it gives, which is made once.
		Lit Value
		Def *Def
		Index, Prim int
		Kids []*Node
		Labels []int
		// table is a switch's cases by their labels, when those are small and close. fall is what a fall evaluates instead, and fallSlots the slots there are there.
		table []*Node
		fall *Node
		fallSlots int
		// eval evaluates a simple node (quick.go).
		eval thunk
	}
)

const (
	OpLit Op = iota
	OpLocal
	OpGlobal
	OpCall
	OpIf
	OpLet
	OpPrim
	OpMake
	OpField
	OpSwitch
	OpFall
	OpLookup
)

// NewDef is a definition, whose body SetBody gives it afterwards, so that bodies can name definitions that come later.
func NewDef(index, arity int) *Def {
	d := &Def{
		Index: index,
		Arity: arity,
	}
	d.fn = &Fn{
		Def: d,
	}

	return d
}
