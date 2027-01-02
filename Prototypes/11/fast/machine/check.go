package machine

import (
	"errors"
	"fmt"
	"slices"
)

// What is found out about a body before it runs, and what makes it no program. The walk keeps what is left in a slice, not on Go's stack, so a body of any depth can be checked.

// form is a node at one place in a body.
type form struct {
	n *Node
	parts []*form
	// fall is the default that a fall here would take, and fallSlots the slots there are there.
	fall *form
	slots, fallSlots int
	// tail is whether the form is in tail position (../../SPEC.md section 4.2).
	tail bool
	// lit is the value of a form that is a constant, or nil.
	lit Value
	// run is the Go function of the form (compile.go).
	run thunk
	// height is how far Go's recursion goes to evaluate the form, and toCall how far of that to the furthest call that waits in it, or 0 when none does.
	height, toCall int
}

// measure finds how far Go's recursion goes in a form. A call in tail position returns before the function it calls runs (run.go), so it does not wait.
func (f *form) measure() {
	var height, toCall int

	for _, p := range f.parts {
		height, toCall = max(height, p.height), max(toCall, p.toCall)
	}

	if f.n.Op == OpFall {
		height, toCall = f.fall.height, f.fall.toCall
	}

	f.height = height + 1

	if toCall > 0 || f.n.Op == OpCall && !f.tail || f.n.Op == OpGlobal && f.n.Def.Arity == 0 {
		f.toCall = toCall + 1
	}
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
	case OpFall, OpLocal:
		return 0, nil
	case OpGlobal:
		if n.Def == nil {
			return 0, errors.New("a global names no definition")
		}

		return 0, nil
	case OpCall:
		if len(n.Kids) < 2 {
			return 0, errors.New("a call with no arguments")
		}

		return -1, nil
	case OpIf:
		return 3, nil
	case OpLet:
		return 2, nil
	case OpPrim:
		if arity(n.Prim) < 0 {
			return 0, fmt.Errorf("primitive %d does not exist", n.Prim)
		}

		return arity(n.Prim), nil
	case OpMake:
		return -1, nil
	case OpField:
		if n.Index < 0 {
			return 0, errors.New("an item number below 0")
		}

		return 1, nil
	case OpSwitch:
		for i, label := range n.Labels {
			if label < 0 || i > 0 && label <= n.Labels[i-1] {
				return 0, errors.New("a switch's labels are whole numbers from 0 up, in increasing order")
			}
		}

		return len(n.Labels) + 2, nil
	case OpLookup:
		return 4, nil
	}

	return 0, fmt.Errorf("form %d does not exist", n.Op)
}

// check checks the body of a definition, which has arity slots at its start. It gives its forms, each before its parts and before the default it may fall to, and the most slots there are anywhere in it.
func check(body *Node, arity int) (order []*form, slots int, err error) {
	root := &form{
		n: body,
		slots: arity,
		tail: true,
	}
	todo := []*form{root}
	slots = arity

	for len(todo) > 0 {
		f := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		n := f.n
		order = append(order, f)
		slots = max(slots, f.slots)

		parts, err := shape(n)
		if err != nil {
			return nil, 0, err
		}

		if parts >= 0 && len(n.Kids) != parts {
			return nil, 0, fmt.Errorf("form %d has %d parts, not %d", n.Op, len(n.Kids), parts)
		}

		f.parts = make([]*form, len(n.Kids))

		for i, k := range n.Kids {
			f.parts[i] = &form{
				n: k,
				slots: f.slots,
			}
		}

		// last is a part that is at the same fall point and in the same position as f.
		last := func(i int) *form {
			p := f.parts[i]
			p.fall, p.fallSlots, p.tail = f.fall, f.fallSlots, f.tail

			return p
		}

		switch n.Op {
		case OpLocal:
			if n.Index < 0 || n.Index >= f.slots {
				return nil, 0, fmt.Errorf("no slot %d where there are %d", n.Index, f.slots)
			}
		case OpIf:
			last(1)
			last(2)
		case OpLet:
			last(1).slots++
		case OpSwitch:
			// The cases fall to the default, or when that falls, to where it does.
			other := last(len(n.Kids) - 1)
			target, at := other, f.slots

			if other.n.Op == OpFall {
				target, at = f.fall, f.fallSlots
			}

			for _, p := range f.parts[1 : len(n.Kids)-1] {
				p.fall, p.fallSlots, p.tail = target, at, f.tail
			}

			// The default is taken first, so that it comes after the cases that fall to it.
			todo = append(todo, other)

			for _, p := range slices.Backward(f.parts[:len(n.Kids)-1]) {
				todo = append(todo, p)
			}

			continue
		case OpFall:
			if f.fall == nil {
				return nil, 0, errors.New("a fall that is not at a fall point")
			}
		case OpLookup:
			last(2).slots++

			last(3)
		}

		for _, p := range slices.Backward(f.parts) {
			todo = append(todo, p)
		}
	}

	return order, slots, nil
}

// SetBody checks a body and gives it to the definition: each node has the parts its form has, each slot is one that is there (SPEC.md section 3.1), and each fall is at a fall point (3.3). It then makes the Go function that evaluates it.
//
// The definitions that the body names must have their arities by now.
func (d *Def) SetBody(body *Node) error {
	order, slots, err := check(body, d.Arity)
	if err != nil {
		return err
	}

	// The forms are given each before its parts, and taken from the last, so that a form's parts, and the default it may fall to, are done before it is.
	for _, f := range slices.Backward(order) {
		f.measure()
		f.compile()
	}

	root := order[0]
	d.body, d.code, d.slots = body, root.run, slots
	d.deep = callBytes + int64(root.toCall)*levelBytes + int64(slots)*valueBytes
	d.reach = int64(root.height) * levelBytes

	return nil
}
