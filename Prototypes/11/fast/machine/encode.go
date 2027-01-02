package machine

import (
	"encoding/binary"
	"slices"
)

// The binary format of programs (../../SPEC.md section 8), written. A position's magnitude is what binary.AppendUvarint writes.

const (
	// The first byte of a program.
	programHeader = 0
	// The tags of a form's constant.
	constPos = 0x00
	constNeg = 0x01
	constBytes = 0x02
)

func appendConstant(out []byte, v Value) []byte {
	if b, ok := v.(Bytes); ok {
		out = binary.AppendUvarint(append(out, constBytes), uint64(len(b)))

		return append(out, b...)
	}

	tag := byte(constPos)

	if asBig(v).Sign() < 0 {
		tag = constNeg
	}

	return appendMagnitude(append(out, tag), asBig(v))
}

// appendForm writes a form. What is still to be written is kept in a slice, not on Go's stack, so a form of any depth can be written.
func appendForm(out []byte, root *Node) []byte {
	for todo := []*Node{root}; len(todo) > 0; {
		n := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		out = append(out, byte(n.Op))

		switch n.Op {
		case OpLit:
			out = appendConstant(out, n.Lit)
		case OpLocal, OpField:
			out = binary.AppendUvarint(out, uint64(n.Index))
		case OpGlobal:
			out = binary.AppendUvarint(out, uint64(n.Def.Index))
		case OpCall:
			out = binary.AppendUvarint(out, uint64(len(n.Kids)-1))
		case OpMake:
			out = binary.AppendUvarint(out, uint64(len(n.Kids)))
		case OpPrim:
			out = binary.AppendUvarint(out, uint64(n.Prim))
		case OpSwitch:
			out = binary.AppendUvarint(out, uint64(len(n.Labels)))

			for _, label := range n.Labels {
				out = binary.AppendUvarint(out, uint64(label))
			}
		}

		for _, k := range slices.Backward(n.Kids) {
			todo = append(todo, k)
		}
	}

	return out
}

// EncodeProgram writes a program. Every definition has its body.
func EncodeProgram(p *Program) []byte {
	out := binary.AppendUvarint({programHeader}, uint64(len(p.Defs)))

	for _, d := range p.Defs {
		out = appendForm(binary.AppendUvarint(out, uint64(d.Arity)), d.body)
	}

	return binary.AppendUvarint(out, uint64(p.Entry))
}
