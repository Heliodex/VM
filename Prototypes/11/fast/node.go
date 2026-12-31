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
	//	if:      Kids = c, t, e
	//	let:     Kids = e, b
	//	prim:    Tag, Kids = the arguments
	//	make:    Kids = the items, and Lit the block when it is a constant (mark)
	//	field:   Index, Kids = e
	//	switch:  Kids = e, b1 … bn, d, with Labels = the labels of b1 … bn (switch.go)
	//	fall:    Fall = what is evaluated instead, Index = the slots there are there
	//	lookup:  Kids = m, k, found, missing
	Node struct {
		Op         Op
		Lit        Value
		Def        *Def
		Index, Tag int
		Kids       []*Node
		// Labels and Table are a switch's, and Fall a fall's.
		Labels []int
		Table  []*Node
		Fall   *Node
		// simple is set on a node that eval.go may evaluate by Go's recursion (mark).
		simple bool
	}
)

const (
	OpLit Op = iota
	OpArg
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

const (
	// The primitives that are not an integer operation.
	primLess    = 5
	primEq      = 6
	primGet     = 14
	primPut     = 15
	primEntries = 16
	primEmpty   = 13
	// Those on bytes.
	primLength = 7
	primAt     = 8
	primSlice  = 9
	primJoin   = 10
	primPack   = 12
)

// primArity is the number of arguments of each primitive, by its number, and -1 for a number that is none's (SPEC.md section 5 numbers them anew).
var primArity = []int{2, 2, 2, 2, 2, 2, 2, 1, 2, 3, 1, -1, 1, 0, 3, 3, 1}

// arity is the number of arguments of a primitive, or -1 when there is none of this number.
func arity(op int) int {
	if op < 0 || op >= len(primArity) {
		return -1
	}

	return primArity[op]
}
