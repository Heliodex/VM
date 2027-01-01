package machine

import (
	"errors"
	"fmt"
	"slices"
)

// What is found out about a form before it runs, and what makes it no program. Both walks keep what is left in a slice, not on Go's stack, so a form of any depth can be checked.

const (
	// maxHeight is the tallest node that is evaluated by Go's recursion.
	maxHeight = 16
	// A switch is looked up in a table when its largest label is below maxTable, and below tableSpread for each case, so that the table is not far larger than the switch.
	maxTable = 1_024
	tableSpread = 8
)

// checkWork is a node to be checked: where it is, and the default a fall there would take.
type checkWork struct {
	n, fall *Node
	slots, fallSlots int
}

// shape is how many parts a form has, or -1 for any number.
func shape(n *Node) (int, error) {
	switch n.Op {
	case OpLit:
		switch n.Lit.(type) {
		case Bytes, Small:
		default:
			if !isInt(n.Lit) {
				return 0, errors.New("a constant is an integer or bytes")
			}
		}

		return 0, nil
	case OpLocal, OpFall:
		return 0, nil
	case OpGlobal:
		if n.Def == nil {
			return 0, errors.New("a global names no definition")
		}

		return 0, nil
	case OpCall:
		if len(n.Kids) == 0 {
			return 0, errors.New("a call of nothing")
		}

		return -1, nil
	case OpMake:
		return -1, nil
	case OpPrim:
		if arity(n.Prim) < 0 {
			return 0, fmt.Errorf("primitive %d does not exist", n.Prim)
		}

		return arity(n.Prim), nil
	case OpField:
		if n.Index < 0 {
			return 0, errors.New("an item number below 0")
		}

		return 1, nil
	case OpIf:
		return 3, nil
	case OpLet:
		return 2, nil
	case OpLookup:
		return 4, nil
	case OpSwitch:
		return len(n.Labels) + 2, nil
	}

	return 0, fmt.Errorf("form %d does not exist", n.Op)
}

// prepare makes a switch's table.
func prepare(n *Node) error {
	for i, label := range n.Labels {
		if label < 0 || i > 0 && label <= n.Labels[i-1] {
			return errors.New("a switch's labels are whole numbers from 0 up, in increasing order")
		}
	}

	n.table = nil

	if last := len(n.Labels) - 1; last >= 0 && n.Labels[last] < min(maxTable, tableSpread*len(n.Labels)) {
		n.table = make([]*Node, n.Labels[last]+1)

		for i, label := range n.Labels {
			n.table[label] = n.Kids[i+1]
		}
	}

	return nil
}

// constant is the block that a make of these parts always gives, or nil when the parts are not all constants.
func constant(parts []*Node) Value {
	items := make([]Value, len(parts))

	for i, p := range parts {
		if p.Lit == nil {
			return nil
		}

		items[i] = p.Lit
	}

	return BlockOf(items...)
}

// SetBody checks a form and gives it to the definition: each node has the parts its form has, each slot is one that is there (SPEC.md section 3.1), and each fall is at a fall point (3.3). It finds where each fall leads, which is known from the program: the default of the switch it is in, or of one further out when that default falls too. It marks the forms that may be evaluated by Go's recursion, and makes the blocks that are constants.
//
// The definitions that the form names must have their arities by now.
func (d *Def) SetBody(body *Node) error {
	order, slots, err := check(body, d.Arity)
	if err != nil {
		return err
	}

	mark(order)

	d.body, d.slots = body, slots

	return nil
}

// check checks the form of a body that has arity slots at its start. It gives its nodes, each before its parts, and the most slots there are anywhere in it.
func check(body *Node, arity int) (order []*Node, slots int, err error) {
	var room [32]checkWork

	todo := append(room[:0], {
		n: body,
		slots: arity,
	})
	slots = arity

	for len(todo) > 0 {
		w := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		n := w.n
		order = append(order, n)
		slots = max(slots, w.slots)

		parts, err := shape(n)
		if err != nil {
			return nil, 0, err
		}

		if parts >= 0 && len(n.Kids) != parts {
			return nil, 0, fmt.Errorf("form %d has %d parts, not %d", n.Op, len(n.Kids), parts)
		}

		// Parts are pushed from the last, so that they are checked in order. push is a part that is not at a fall point, and last one that is at the same as n.
		push := func(k *Node, slots int) {
			todo = append(todo, {
				n: k,
				slots: slots,
			})
		}
		last := func(k *Node, slots int) {
			todo = append(todo, {
				n: k,
				slots: slots,
				fall: w.fall,
				fallSlots: w.fallSlots,
			})
		}

		switch n.Op {
		case OpLocal:
			if n.Index < 0 || n.Index >= w.slots {
				return nil, 0, fmt.Errorf("no slot %d where there are %d", n.Index, w.slots)
			}
		case OpFall:
			if w.fall == nil {
				return nil, 0, errors.New("a fall that is not at a fall point")
			}

			n.fall, n.fallSlots = w.fall, w.fallSlots
		case OpSwitch:
			if err := prepare(n); err != nil {
				return nil, 0, err
			}

			// The cases fall to the default, or when that falls, to where it does.
			other := n.Kids[len(n.Kids)-1]
			target, at := other, w.slots

			if other.Op == OpFall {
				target, at = w.fall, w.fallSlots
			}

			for _, body := range slices.Backward(n.Kids[1 : len(n.Kids)-1]) {
				todo = append(todo, {
					n: body,
					slots: w.slots,
					fall: target,
					fallSlots: at,
				})
			}
			// The default first: when it may not fall, that is the mistake to report.
			last(other, w.slots)
			push(n.Kids[0], w.slots)
		case OpIf:
			last(n.Kids[2], w.slots)
			last(n.Kids[1], w.slots)
			push(n.Kids[0], w.slots)
		case OpLet:
			last(n.Kids[1], w.slots+1)
			push(n.Kids[0], w.slots)
		case OpLookup:
			last(n.Kids[3], w.slots)
			last(n.Kids[2], w.slots+1)
			push(n.Kids[1], w.slots)
			push(n.Kids[0], w.slots)
		default:
			for _, k := range slices.Backward(n.Kids) {
				push(k, w.slots)
			}
		}
	}

	return order, slots, nil
}

// mark sets the height of each node, and makes the blocks that are constants. The nodes are given each before its parts, and taken from the last, so that a node's parts are done before it is.
func mark(order []*Node) {
	for _, n := range slices.Backward(order) {
		height := 1

		for _, k := range n.Kids {
			height = max(height, int(k.height)+1)
		}

		switch {
		// A fall goes to a part of the tree that is not under it, which Go's recursion does not follow.
		case n.Op == OpCall || n.Op == OpFall || n.Op == OpGlobal && n.Def.Arity == 0:
			height = maxHeight + 1
		case n.Op == OpMake:
			n.Lit = constant(n.Kids)
		}

		n.height = uint8(min(height, maxHeight+1))

		if n.simple() {
			n.eval = compile(n)
		}
	}
}

// simple is whether Go's recursion may evaluate the node: it calls nothing, computes no top-level value and is at most maxHeight tall.
func (n *Node) simple() bool {
	return n.height <= maxHeight
}
