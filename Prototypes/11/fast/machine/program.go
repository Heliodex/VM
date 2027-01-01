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
		// body is given by SetBody, which makes the rest from it: code is the Go function that evaluates it (compile.go), slots how long its frame grows (its arguments and the lets and lookups inside one another), and deep and reach how much of the run's stack it may take (form.bytes).
		body *Node
		code thunk
		slots int
		deep, reach int64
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
		// Lit is the constant of a lit.
		Lit Value
		Def *Def
		Index, Prim int
		Kids []*Node
		Labels []int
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
