package fast

import (
	"errors"
	"fmt"
	"slices"
)

// switch and fall (SPEC.md section 3.3). A switch's parts are its subject, its cases' bodies and its default, in Kids. Where a fall leads is known from the program, so it is found once, when a definition gets its body: the default of the switch it is in, or of one further out when that default falls too, and the number of slots there are there.

// maxTable is the largest label of a switch that is looked up in a table; past it, the labels are searched.
const maxTable = 1024

// switchOn is a switch of a subject on cases, whose labels are all different, with a default.
func switchOn(subject *Node, labels []int, bodies []*Node, other *Node) *Node {
	// The cases are kept in the order of their labels.
	order := make([]int, len(labels))

	for i := range order {
		order[i] = i
	}

	slices.SortFunc(order, func(a, b int) int {
		return labels[a] - labels[b]
	})

	n := &Node{
		Op:   OpSwitch,
		Kids: {subject},
	}

	for _, i := range order {
		n.Labels = append(n.Labels, labels[i])
		n.Kids = append(n.Kids, bodies[i])
	}

	n.Kids = append(n.Kids, other)

	return n
}

// prepare makes a switch's table, and is false when two cases have the same label.
func prepare(n *Node) bool {
	for i := 1; i < len(n.Labels); i++ {
		if n.Labels[i] <= n.Labels[i-1] {
			return false
		}
	}

	if last := len(n.Labels) - 1; last >= 0 && n.Labels[last] < maxTable {
		n.Table = make([]*Node, n.Labels[last]+1)

		for i, label := range n.Labels {
			n.Table[label] = n.Kids[i+1]
		}
	}

	return true
}

// resolve checks the switches and falls under n and finds where each fall leads. slots is how many there are where n is, and fall the default that a fall at n would take, with its slots, when n is at a fall point, else nil.
func resolve(n *Node, slots int, fall *Node, fallSlots int) error {
	switch n.Op {
	case OpArg:
		if n.Index < 0 || n.Index >= slots {
			return fmt.Errorf("no slot %d where there are %d", n.Index, slots)
		}
	case OpFall:
		if fall == nil {
			return errors.New("a fall that is not at a fall point")
		}

		n.Fall, n.Index = fall, fallSlots
	case OpSwitch:
		if !prepare(n) {
			return errors.New("the labels of a switch are all different")
		}

		if err := resolve(n.Kids[0], slots, nil, 0); err != nil {
			return err
		}

		// The default first: when it falls, the cases fall to where it does.
		other := n.Kids[len(n.Kids)-1]
		if err := resolve(other, slots, fall, fallSlots); err != nil {
			return err
		}

		target, at := other, slots
		if other.Op == OpFall {
			target, at = other.Fall, other.Index
		}

		for _, body := range n.Kids[1 : len(n.Kids)-1] {
			if err := resolve(body, slots, target, at); err != nil {
				return err
			}
		}
	case OpIf:
		if err := resolve(n.Kids[0], slots, nil, 0); err != nil {
			return err
		}

		if err := resolve(n.Kids[1], slots, fall, fallSlots); err != nil {
			return err
		}

		return resolve(n.Kids[2], slots, fall, fallSlots)
	case OpLet:
		if err := resolve(n.Kids[0], slots, nil, 0); err != nil {
			return err
		}

		return resolve(n.Kids[1], slots+1, fall, fallSlots)
	case OpLookup:
		for _, k := range n.Kids[:2] {
			if err := resolve(k, slots, nil, 0); err != nil {
				return err
			}
		}

		if err := resolve(n.Kids[2], slots+1, fall, fallSlots); err != nil {
			return err
		}

		return resolve(n.Kids[3], slots, fall, fallSlots)
	default:
		for _, k := range n.Kids {
			if err := resolve(k, slots, nil, 0); err != nil {
				return err
			}
		}
	}

	return nil
}
