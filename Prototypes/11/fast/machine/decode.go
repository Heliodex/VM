package machine

import (
	"errors"
	"fmt"
)

// The binary format of programs, read, refusing what SPEC.md section 8.3 does.

// maxPos is 2^53 - 1: the largest position a reader accepts.
const maxPos = 1<<53 - 1

type (
	decoder struct {
		s []byte
		p int
		defs []*Def
		// todo is what is still to be read of a form, the next last, and wanted how many forms it holds. Each takes a byte at least, so no count makes room for more than the bytes can hold.
		todo []readWork
		wanted int
	}

	// readWork is something left to read: a form, to go in dst, or, of the switch sw, its count of cases, or the label of its case i.
	readWork struct {
		dst **Node
		sw *Node
		label bool
		i int
	}
)

var errShort = errors.New("binary: the bytes end before the program is complete")

func (d *decoder) byte() (byte, error) {
	if d.p >= len(d.s) {
		return 0, errShort
	}

	b := d.s[d.p]
	d.p++

	return b, nil
}

// magnitude reads one magnitude, and gives its 7-bit groups, least significant first. It refuses one that is not in its shortest form.
func (d *decoder) magnitude() ([]byte, error) {
	var out []byte

	for {
		b, err := d.byte()
		if err != nil {
			return nil, err
		}

		out = append(out, b&127)

		if b < 128 {
			if b == 0 && len(out) > 1 {
				return nil, errors.New("binary: a number is not in its shortest form")
			}

			return out, nil
		}
	}
}

// position reads a magnitude that is at most 2^53 - 1.
func (d *decoder) position() (int, error) {
	var n uint64

	for shift := 0; ; shift += 7 {
		b, err := d.byte()
		if err != nil {
			return 0, err
		}

		if b == 0 && shift > 0 {
			return 0, errors.New("binary: a number is not in its shortest form")
		}

		// Nine groups are more than 2^53 takes.
		if shift > 56 {
			break
		}

		n |= uint64(b&127) << shift

		if b < 128 {
			if n > maxPos {
				break
			}

			return int(n), nil
		}
	}

	return 0, errors.New("binary: a position is past 2^53 - 1, the largest")
}

// count reads a position that says how many things follow, each of at least size bytes.
func (d *decoder) count(size int) (int, error) {
	n, err := d.position()
	if err != nil {
		return 0, err
	}

	if n > (len(d.s)-d.p-d.wanted)/size {
		return 0, errShort
	}

	return n, nil
}

func (d *decoder) constant() (Value, error) {
	tag, err := d.byte()
	if err != nil {
		return nil, err
	}

	switch tag {
	case constPos, constNeg:
		groups, err := d.magnitude()
		if err != nil {
			return nil, err
		}

		x := bigOf(groups)

		if tag == constNeg {
			if x.Sign() == 0 {
				return nil, errors.New("binary: negative zero is not a value")
			}

			x.Neg(x)
		}

		return Integer(x), nil
	case constBytes:
		n, err := d.count(1)
		if err != nil {
			return nil, err
		}

		d.p += n

		return Bytes(d.s[d.p-n : d.p]), nil
	}

	return nil, fmt.Errorf("binary: tag %d is not a constant", tag)
}

// parts makes room for n parts of a form, to be read after what is read now.
func (d *decoder) parts(node *Node, n int) {
	node.Kids = make([]*Node, n)

	for i := n - 1; i >= 0; i-- {
		d.todo = append(d.todo, {
			dst: &node.Kids[i],
		})
	}

	d.wanted += n
}

// node reads a form's tag and what comes before its first part, and puts its parts on what is to be read.
func (d *decoder) node() (*Node, error) {
	tag, err := d.byte()
	if err != nil {
		return nil, err
	}

	n := &Node{
		Op: Op(tag),
	}

	switch n.Op {
	case OpLit:
		n.Lit, err = d.constant()
	case OpLocal:
		n.Index, err = d.position()
	case OpGlobal:
		var i int
		if i, err = d.position(); err == nil && i >= len(d.defs) {
			err = fmt.Errorf("binary: definition %d does not exist", i)
		}

		if err == nil {
			n.Def = d.defs[i]
		}
	case OpCall:
		var args int
		if args, err = d.count(1); err == nil {
			d.parts(n, args+1)
		}
	case OpMake:
		var items int
		if items, err = d.count(1); err == nil {
			d.parts(n, items)
		}
	case OpPrim:
		if n.Prim, err = d.position(); err == nil && arity(n.Prim) < 0 {
			err = fmt.Errorf("binary: primitive %d does not exist", n.Prim)
		}

		if err == nil {
			d.parts(n, arity(n.Prim))
		}
	case OpField:
		if n.Index, err = d.position(); err == nil {
			d.parts(n, 1)
		}
	case OpIf:
		d.parts(n, 3)
	case OpLet:
		d.parts(n, 2)
	case OpLookup:
		d.parts(n, 4)
	case OpSwitch:
		// The subject comes first, and the count of cases after it.
		n.Kids = make([]*Node, 1)
		d.todo = append(d.todo, {
			sw: n,
		}, {
			dst: &n.Kids[0],
		})
		d.wanted++
	case OpFall:
	default:
		err = fmt.Errorf("binary: tag %d is not a form", tag)
	}

	return n, err
}

// cases reads the count of a switch's cases, and puts them and the default on what is to be read.
func (d *decoder) cases(sw *Node) error {
	// A case is a label and a form.
	n, err := d.count(2)
	if err != nil {
		return err
	}

	sw.Labels = make([]int, n)
	sw.Kids = append(sw.Kids, make([]*Node, n+1)...)
	d.todo = append(d.todo, {
		dst: &sw.Kids[n+1],
	})

	for i := n - 1; i >= 0; i-- {
		d.todo = append(d.todo, {
			dst: &sw.Kids[i+1],
		}, {
			sw: sw,
			label: true,
			i: i,
		})
	}

	d.wanted += n + 1

	return nil
}

// form reads a form. What is left to read is kept in a slice, not on Go's stack, so a form of any depth can be read.
func (d *decoder) form() (root *Node, err error) {
	d.todo = append(d.todo[:0], {
		dst: &root,
	})
	d.wanted = 1

	for len(d.todo) > 0 {
		w := d.todo[len(d.todo)-1]
		d.todo = d.todo[:len(d.todo)-1]

		switch {
		case w.dst != nil:
			d.wanted--
			*w.dst, err = d.node()
		case w.label:
			w.sw.Labels[w.i], err = d.position()
		default:
			err = d.cases(w.sw)
		}

		if err != nil {
			return nil, err
		}
	}

	return root, nil
}

// DecodeProgram reads bytes that must be exactly one program.
func DecodeProgram(s []byte) (*Program, error) {
	if len(s) < 1 || s[0] != programHeader {
		return nil, errors.New("binary: the bytes are not a program")
	}

	d := &decoder{
		s: s,
		p: 1,
	}

	// A definition takes at least three bytes.
	n, err := d.count(3)
	if err != nil {
		return nil, err
	}

	d.defs = make([]*Def, n)

	for i := range d.defs {
		d.defs[i] = NewDef(i, 0)
	}

	bodies := make([]*Node, n)

	for i, def := range d.defs {
		if def.Arity, err = d.position(); err != nil {
			return nil, err
		}

		if bodies[i], err = d.form(); err != nil {
			return nil, err
		}
	}

	entry, err := d.position()
	if err != nil {
		return nil, err
	}

	if d.p < len(s) {
		return nil, errors.New("binary: there are bytes after the program")
	}

	// The bodies are checked once every definition has its arity.
	for i, def := range d.defs {
		if err := def.SetBody(bodies[i]); err != nil {
			return nil, fmt.Errorf("binary: %w", err)
		}
	}

	if entry >= n || d.defs[entry].Arity != 1 {
		return nil, errors.New("binary: a program's entry is a definition of arity 1")
	}

	return {
		Defs: d.defs,
		Entry: entry,
	}, nil
}
