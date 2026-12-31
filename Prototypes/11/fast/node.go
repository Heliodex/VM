package fast

type (
	// Op is the kind of a form (../../10/SPEC.md section 3).
	Op uint8

	// Node is a form, with its parts resolved, so the machine reads it without looking anything up. Its children are in Kids, in the order of SPEC.md section 6:
	//
	//	lit:     Lit
	//	arg:     Index
	//	global:  Def
	//	call:    Kids = f, e1 … en
	//	con:     Tag, Kids = e
	//	if:      Kids = c, t, e
	//	let:     Kids = e, b
	//	prim:    Tag, Kids = the arguments
	Node struct {
		Op         Op
		Lit        Value
		Def        *Def
		Index, Tag int
		Kids       []*Node
		// simple is set on a node that eval.go may evaluate by Go's recursion (mark).
		simple bool
	}
)

const (
	OpLit Op = iota
	OpArg
	OpGlobal
	OpCall
	OpCon
	OpIf
	OpLet
	OpPrim
)

const (
	primCons  = 12
	primEmpty = 13
	// The primitives that are not an integer operation or a read of one value.
	primLess    = 5
	primEq      = 6
	primTagof   = 10
	primPayload = 11
	primGet     = 14
	primPut     = 15
	primEntries = 16
)

// primArity is the number of arguments of each primitive (../../10/SPEC.md section 4), by tag.
var primArity = []int{2, 2, 2, 2, 2, 2, 2, 1, 1, 1, 1, 1, 2, 0, 3, 3, 1}
