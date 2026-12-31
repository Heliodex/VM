package fast

import (
	"errors"
	"fmt"
	"slices"
)

// resolveWork is a node to be resolved: where it is, and the default a fall there would take.
type resolveWork struct {
	n, fall *Node
	slots, fallSlots int
}

// switch and fall (SPEC.md section 3.3). A switch's parts are its subject, its cases' bodies and its default, in Kids. Where a fall leads is known from the program, so it is found once, when a definition gets its body: the default of the switch it is in, or of one further out when that default falls too, and the number of slots there are there.

// maxTable is the largest label of a switch that is looked up in a table; past it, the labels are searched.
const maxTable = 1_024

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

// resolve checks the switches and falls under n and finds where each fall leads. slots is how many there are where n is. What is left to check is kept in a slice, not on Go's stack, so a form of any depth can be checked.
func resolve(root *Node, slots int) error {
	var room [32]resolveWork

	todo := append(room[:0], {
		n: root,
		slots: slots,
	})

	for len(todo) > 0 {
		w := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		n, slots, fall, fallSlots := w.n, w.slots, w.fall, w.fallSlots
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
				fall: fall,
				fallSlots: fallSlots,
			})
		}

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

			// The cases fall to the default, or when that falls, to where it does.
			other := n.Kids[len(n.Kids)-1]
			target, at := other, slots

			if other.Op == OpFall {
				target, at = fall, fallSlots
			}

			for _, body := range slices.Backward(n.Kids[1 : len(n.Kids)-1]) {
				todo = append(todo, {
					n: body,
					slots: slots,
					fall: target,
					fallSlots: at,
				})
			}
			// The default first: when it may not fall, that is the mistake to report.
			last(other, slots)
			push(n.Kids[0], slots)
		case OpIf:
			last(n.Kids[2], slots)
			last(n.Kids[1], slots)
			push(n.Kids[0], slots)
		case OpLet:
			last(n.Kids[1], slots+1)
			push(n.Kids[0], slots)
		case OpLookup:
			last(n.Kids[3], slots)
			last(n.Kids[2], slots+1)
			push(n.Kids[1], slots)
			push(n.Kids[0], slots)
		default:
			for _, k := range slices.Backward(n.Kids) {
				push(k, slots)
			}
		}
	}

	return nil
}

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
		Op: OpSwitch,
		Kids: {subject},
	}

	for _, i := range order {
		n.Labels = append(n.Labels, labels[i])
		n.Kids = append(n.Kids, bodies[i])
	}

	n.Kids = append(n.Kids, other)

	return n
}
