package fast

import (
	"errors"
	"fmt"
	"math/big"
	"slices"
)

type (
	// valueWork is something left to read of a value: a slot, or what follows the key or the value of a map's entry.
	valueWork struct {
		dst *Value
		m *mapRead
		hasKey bool
	}

	// mapRead is a map whose entries are being read, left of them still to go.
	mapRead struct {
		dst *Value
		m *Map
		key, val, last Value
		left int
	}

	// formWork is a form whose parts are being read. A switch has its count of cases still to come when cases is below 0.
	formWork struct {
		op Op
		index, tag int
		kids []*Node
		labels []int
		count, cases int
	}

	// writeWork is something left to write of a form: a form, or a number that stands between forms.
	writeWork struct {
		n *Node
		num int
	}

	// ---- reading
	reader struct {
		s []byte
		p int
		// nodePool and kidPool are the pools the forms are read into, so a program's nodes are a few large arrays, not many small objects: the collector scans every object it finds, and a program is scanned each cycle.
		nodePool []Node
		kidPool []*Node
		// defs is the table being read, which `global` names.
		defs []*Def
	}

	// ---- writing
	writer struct {
		buf []byte
	}
)

// The binary format of programs (../SPEC.md section 8), and that of values, which the tools keep things in and the specification leaves out.
const (
	// The first byte of a program, and of a value.
	programHeader = 0
	valueHeader = 1
	// The tags of a value.
	vNil = 0
	vCell = 1
	vPos = 2
	vNeg = 3
	vBlock = 5
	vBytes = 6
	vMap = 8
	// The tags of a form.
	fLit = 0x00
	fArg = 0x01
	fGlobal = 0x02
	fCall = 0x03
	fIf = 0x04
	fLet = 0x05
	fPrim = 0x06
	fMake = 0x07
	fField = 0x08
	fSwitch = 0x09
	fFall = 0x0a
	fLookup = 0x0b
	// The tags of a form's constant.
	cPos = 0x00
	cNeg = 0x01
	cBytes = 0x02
	// maxPos is 2^53 - 1: the largest position a reader accepts.
	maxPos = 1<<53 - 1
)

// bigOf is the value of 7-bit groups.
func bigOf(groups []byte) *big.Int {
	v := &big.Int{}

	for _, group := range slices.Backward(groups) {
		v.Lsh(v, 7)
		v.Or(v, big.NewInt(int64(group)))
	}

	return v
}

func (r *reader) byteOf(what string) (byte, error) {
	if r.p >= len(r.s) {
		return 0, fmt.Errorf("binary: the bytes end before %s is complete", what)
	}

	b := r.s[r.p]
	r.p++

	return b, nil
}

// groups reads one LEB128 magnitude, and gives its bytes as 7-bit groups, least significant first. It refuses a magnitude that is not in its shortest form.
func (r *reader) groups(what string) ([]byte, error) {
	var out []byte

	for {
		b, err := r.byteOf(what)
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

// integer reads the magnitude of an integer, after its sign tag. Negative zero is refused.
func (r *reader) integer(neg bool) (Value, error) {
	groups, err := r.groups("an integer")
	if err != nil {
		return nil, err
	}

	m := bigOf(groups)

	if neg {
		if m.Sign() == 0 {
			return nil, errors.New("binary: negative zero is not a value")
		}

		m.Neg(m)
	}

	return norm(m), nil
}

// kids is a slice of n children, from the reader's pool.
func (r *reader) kids(n int) []*Node {
	if len(r.kidPool) < n {
		r.kidPool = make([]*Node, max(n, 1_024))
	}

	s := r.kidPool[:n:n]
	r.kidPool = r.kidPool[n:]

	return s
}

// node is a new node, from the reader's pool.
func (r *reader) node(n Node) *Node {
	if len(r.nodePool) == 0 {
		r.nodePool = make([]Node, 256)
	}

	p := &r.nodePool[0]
	r.nodePool = r.nodePool[1:]
	*p = n

	return p
}

// pos reads a position: a magnitude that is at most 2^53 - 1.
func (r *reader) pos(what string) (int, error) {
	groups, err := r.groups(what)
	if err != nil {
		return 0, err
	}

	// Past nine groups a number is past any position, and working it out would cost time that grows with its square.
	if len(groups) > 9 {
		return 0, fmt.Errorf("binary: %s is past 2^53 - 1, the largest position", what)
	}

	v := bigOf(groups)
	if !v.IsInt64() || v.Int64() > maxPos {
		return 0, fmt.Errorf("binary: %s is past 2^53 - 1, the largest position", what)
	}

	return int(v.Int64()), nil
}

// mag writes a non-negative magnitude as LEB128 (../../10/SPEC.md section 12.2).
func (w *writer) mag(n uint64) {
	for {
		b := byte(n & 127)
		n >>= 7

		if n == 0 {
			w.buf = append(w.buf, b)

			return
		}

		w.buf = append(w.buf, b|128)
	}
}

// magBig writes the magnitude of an integer of any size.
func (w *writer) magBig(x *big.Int) {
	m := (&big.Int{}).Abs(x)
	if m.IsUint64() {
		w.mag(m.Uint64())
		return
	}

	for mask := big.NewInt(127); m.Sign() > 0; {
		g := (&big.Int{}).And(m, mask).Uint64()

		m.Rsh(m, 7)

		if m.Sign() > 0 {
			g |= 128
		}

		w.buf = append(w.buf, byte(g))
	}
}

// integer writes a tag for an integer's sign, and its magnitude.
func (w *writer) integer(v Value, pos, neg byte) {
	if sign(v) < 0 {
		w.buf = append(w.buf, neg)
	} else {
		w.buf = append(w.buf, pos)
	}

	switch x := v.(type) {
	case *big.Int:
		w.magBig(x)
	case Small:
		if x < 0 {
			w.mag(uint64(-(int64(x) + 1)) + 1)
		} else {
			w.mag(uint64(x))
		}
	}
}

// constant writes a form's constant, an integer or bytes.
func (w *writer) constant(v Value) error {
	switch x := v.(type) {
	case *big.Int, Small:
		w.integer(v, cPos, cNeg)
	case Bytes:
		w.buf = append(w.buf, cBytes)

		w.mag(uint64(len(x)))

		w.buf = append(w.buf, x...)
	default:
		return errors.New("binary: a constant is an integer or bytes")
	}

	return nil
}

// pos writes a position, which is a count, an index, a tag or an arity.
func (w *writer) pos(n int) error {
	if n < 0 {
		return errors.New("binary: a position must be a whole number from 0 up")
	}

	w.mag(uint64(n))

	return nil
}

// bytes reads a count and then that many bytes.
func (r *reader) bytes() (Value, error) {
	n, err := r.pos("a count")
	if err != nil {
		return nil, err
	}

	if n > len(r.s)-r.p {
		return nil, errors.New("binary: the bytes end before a value is complete")
	}

	r.p += n

	return Bytes(r.s[r.p-n : r.p]), nil
}

func (r *reader) constant() (Value, error) {
	t, err := r.byteOf("a constant")
	if err != nil {
		return nil, err
	}

	switch t {
	case cPos:
		return r.integer(false)
	case cNeg:
		return r.integer(true)
	case cBytes:
		return r.bytes()
	}

	return nil, fmt.Errorf("binary: tag %d is not a constant", t)
}

// head reads a form's tag and what comes before its first part. It gives the form when it has no parts, and otherwise nil and the work of reading them.
func (r *reader) head() (*Node, formWork, error) {
	var f formWork

	t, err := r.byteOf("a form")
	if err != nil {
		return nil, f, err
	}

	switch t {
	case fLit:
		v, err := r.constant()
		if err != nil {
			return nil, f, err
		}

		return r.node({
			Op: OpLit,
			Lit: v,
		}), f, nil
	case fArg:
		i, err := r.pos("an index")
		if err != nil {
			return nil, f, err
		}

		return r.node({
			Op: OpArg,
			Index: i,
		}), f, nil
	case fGlobal:
		i, err := r.pos("a definition")
		if err != nil {
			return nil, f, err
		}

		if i >= len(r.defs) {
			return nil, f, fmt.Errorf("binary: definition %d does not exist", i)
		}

		return r.node({
			Op: OpGlobal,
			Def: r.defs[i],
		}), f, nil
	case fFall:
		return r.node({
			Op: OpFall,
		}), f, nil
	case fCall:
		n, err := r.pos("a count")
		if err != nil {
			return nil, f, err
		}

		// The parts are appended as they are read, so a count larger than the bytes cannot allocate what it claims.
		f.op, f.count = OpCall, n+1
	case fMake:
		n, err := r.pos("a count")
		if err != nil {
			return nil, f, err
		}

		if n == 0 {
			return r.node({
				Op: OpMake,
			}), f, nil
		}

		f.op, f.count = OpMake, n
	case fSwitch:
		// The subject comes first, and the count of cases after it.
		f.op, f.cases = OpSwitch, -1
	case fLookup:
		f.op, f.count, f.kids = OpLookup, 4, r.kids(4)[:0]
	case fField:
		i, err := r.pos("an item")
		if err != nil {
			return nil, f, err
		}

		f.op, f.index, f.count, f.kids = OpField, i, 1, r.kids(1)[:0]
	case fIf:
		f.op, f.count, f.kids = OpIf, 3, r.kids(3)[:0]
	case fLet:
		f.op, f.count, f.kids = OpLet, 2, r.kids(2)[:0]
	case fPrim:
		op, err := r.pos("a primitive")
		if err != nil {
			return nil, f, err
		}

		if arity(op) < 0 {
			return nil, f, fmt.Errorf("binary: primitive %d does not exist", op)
		}

		if primArity[op] == 0 {
			return r.node({
				Op: OpPrim,
				Tag: op,
				Kids: r.kids(0),
			}), f, nil
		}

		f.op, f.tag, f.count, f.kids = OpPrim, op, primArity[op], r.kids(primArity[op])[:0]
	default:
		return nil, f, fmt.Errorf("binary: tag %d is not a form", t)
	}

	return nil, f, nil
}

// label reads the label of a switch's next case.
func (r *reader) label(f *formWork) error {
	label, err := r.pos("a label")
	if err != nil {
		return err
	}

	if len(f.labels) > 0 && label <= f.labels[len(f.labels)-1] {
		return errors.New("binary: a switch's labels are in increasing order")
	}

	f.labels = append(f.labels, label)

	return nil
}

// part gives a form its next part, and is true when it has them all.
func (r *reader) part(f *formWork, n *Node) (bool, error) {
	f.kids = append(f.kids, n)

	if f.op != OpSwitch {
		return len(f.kids) == f.count, nil
	}

	if f.cases < 0 {
		cases, err := r.pos("a count")
		if err != nil {
			return false, err
		}

		f.cases = cases
	}

	switch have := len(f.kids) - 1; {
	case have < f.cases:
		return false, r.label(f)
	default:
		// The default comes after the cases.
		return have > f.cases, nil
	}
}

// form reads a form. The forms whose parts are being read are kept in a slice, not on Go's stack, so a form of any depth can be read.
func (r *reader) form() (*Node, error) {
	var open []formWork

	for {
		n, f, err := r.head()
		if err != nil {
			return nil, err
		}

		if n == nil {
			open = append(open, f)
			continue
		}

		// A form that is complete is a part of the one around it, which may complete that.
		for {
			if len(open) == 0 {
				return n, nil
			}

			top := &open[len(open)-1]

			done, err := r.part(top, n)
			if err != nil {
				return nil, err
			}

			if !done {
				break
			}

			n = r.node({
				Op: top.op,
				Index: top.index,
				Tag: top.tag,
				Kids: top.kids,
				Labels: top.labels,
			})
			open = open[:len(open)-1]
		}
	}
}

// value reads a value. What is still to be read is kept in a slice, not on Go's stack, so a value of any depth can be read.
func (r *reader) value() (Value, error) {
	var out Value

	todo := []valueWork{
		{
			dst: &out,
		},
	}
	// wanted is how many values are still to be read into a slot. Each takes a byte at least, so no count makes room for more than the bytes can hold.
	wanted := 1

	// room is n more slots to be read, unless the bytes cannot hold them.
	for room := func(n int) error {
		if n > len(r.s)-r.p-wanted {
			return errors.New("binary: the bytes end before a value is complete")
		}

		wanted += n

		return nil
	}; len(todo) > 0; {
		work := todo[len(todo)-1]
		todo = todo[:len(todo)-1]

		if m := work.m; m != nil {
			if !work.hasKey {
				if !isKey(m.key) {
					return nil, errors.New("binary: a map key has no function or map in it")
				}

				if m.last != nil && !before(m.last, m.key) {
					return nil, errors.New("binary: the keys of a map are in increasing order")
				}

				todo = append(todo, {
					m: m,
					hasKey: true,
				}, {
					dst: &m.val,
				})

				continue
			}

			m.m, m.last = m.m.Put(m.key, m.val), m.key

			if m.left--; m.left > 0 {
				todo = append(todo, {
					m: m,
				}, {
					dst: &m.key,
				})
			} else {
				*m.dst = m.m
			}

			continue
		}

		t, err := r.byteOf("a value")
		if err != nil {
			return nil, err
		}

		wanted--
		dst := work.dst

		switch t {
		case vNil:
			*dst = NIL
		case vCell:
			if err := room(2); err != nil {
				return nil, err
			}

			c := &Cell{}
			*dst = c
			todo = append(todo, {
				dst: &c.Tail,
			}, {
				dst: &c.Head,
			})
		case vPos:
			*dst, err = r.integer(false)
		case vNeg:
			*dst, err = r.integer(true)
		case vBlock:
			n, err := r.pos("a count")
			if err != nil {
				return nil, err
			}

			if err := room(n); err != nil {
				return nil, err
			}

			switch n {
			case 0:
				*dst = NIL
			case 2:
				c := &Cell{}
				*dst = c
				todo = append(todo, {
					dst: &c.Tail,
				}, {
					dst: &c.Head,
				})
			default:
				b := newBlock(n)
				*dst = b

				for i := n - 1; i >= 0; i-- {
					todo = append(todo, {
						dst: &b.Fields[i],
					})
				}
			}
		case vBytes:
			*dst, err = r.bytes()
		case vMap:
			n, err := r.pos("a count")
			if err != nil {
				return nil, err
			}

			if n == 0 {
				*dst = (*Map)(nil)
				continue
			}

			if err := room(2 * n); err != nil {
				return nil, err
			}

			m := &mapRead{
				dst: dst,
				left: n,
			}
			todo = append(todo, {
				m: m,
			}, {
				dst: &m.key,
			})
		default:
			return nil, fmt.Errorf("binary: tag %d is not a value", t)
		}

		if err != nil {
			return nil, err
		}
	}

	return out, nil
}

// form writes a form. What is still to be written is kept in a slice, not on Go's stack, so a form of any depth can be written.
func (w *writer) form(root *Node) error {
	todo := []writeWork{
		{
			n: root,
		},
	}
	// kids puts forms on the slice, so that they come off it in order.
	kids := func(forms []*Node) {
		for _, k := range slices.Backward(forms) {
			todo = append(todo, writeWork{
				n: k,
			})
		}
	}

	for len(todo) > 0 {
		next := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		n := next.n

		if n == nil {
			if err := w.pos(next.num); err != nil {
				return err
			}

			continue
		}

		var err error

		switch n.Op {
		case OpLit:
			w.buf = append(w.buf, fLit)
			err = w.constant(n.Lit)
		case OpArg:
			w.buf = append(w.buf, fArg)
			err = w.pos(n.Index)
		case OpGlobal:
			w.buf = append(w.buf, fGlobal)
			err = w.pos(n.Def.Index)
		case OpCall:
			w.buf = append(w.buf, fCall)
			err = w.pos(len(n.Kids) - 1)

			kids(n.Kids)
		case OpMake:
			w.buf = append(w.buf, fMake)

			w.mag(uint64(len(n.Kids)))
			kids(n.Kids)
		case OpSwitch:
			w.buf = append(w.buf, fSwitch)
			// Pushed from the last: the subject, the count, each label and its body, and the default.
			todo = append(todo, writeWork{
				n: n.Kids[len(n.Kids)-1],
			})

			for i, v := range slices.Backward(n.Labels) {
				todo = append(todo, writeWork{
					n: n.Kids[i+1],
				}, writeWork{
					num: v,
				})
			}

			todo = append(todo, writeWork{
				num: len(n.Labels),
			}, writeWork{
				n: n.Kids[0],
			})
		case OpFall:
			w.buf = append(w.buf, fFall)
		case OpLookup:
			w.buf = append(w.buf, fLookup)

			kids(n.Kids)
		case OpField:
			w.buf = append(w.buf, fField)
			err = w.pos(n.Index)

			kids(n.Kids)
		case OpIf:
			w.buf = append(w.buf, fIf)

			kids(n.Kids)
		case OpLet:
			w.buf = append(w.buf, fLet)

			kids(n.Kids)
		case OpPrim:
			if arity(n.Tag) < 0 {
				return fmt.Errorf("binary: primitive %d does not exist", n.Tag)
			}

			if len(n.Kids) != primArity[n.Tag] {
				return fmt.Errorf("binary: primitive %d takes %d arguments, but is given %d", n.Tag, primArity[n.Tag], len(n.Kids))
			}

			w.buf = append(w.buf, fPrim)
			err = w.pos(n.Tag)

			kids(n.Kids)
		default:
			return errors.New("binary: a form of no kind")
		}

		if err != nil {
			return err
		}
	}

	return nil
}

// DecodeProgram reads bytes that must be exactly one program.
func DecodeProgram(s []byte) (*Program, error) {
	if len(s) < 1 || s[0] != programHeader {
		return nil, errors.New("binary: the bytes are not a program")
	}

	r := &reader{
		s: s,
		p: 1,
	}

	n, err := r.pos("a count")
	if err != nil {
		return nil, err
	}

	// A definition takes at least three bytes, so a count larger than the bytes allocates nothing.
	if n > len(s)/3 {
		return nil, errors.New("binary: the bytes end before the table is complete")
	}

	r.defs = make([]*Def, n)

	for i := range r.defs {
		r.defs[i] = NewDef(i, 0, nil)
	}

	for _, d := range r.defs {
		if d.Arity, err = r.pos("an arity"); err != nil {
			return nil, err
		}

		body, err := r.form()
		if err != nil {
			return nil, err
		}

		if err := d.setBody(body); err != nil {
			return nil, fmt.Errorf("binary: %w", err)
		}
	}

	entry, err := r.pos("a definition")
	if err != nil {
		return nil, err
	}

	if entry >= n || r.defs[entry].Arity != 1 {
		return nil, errors.New("binary: a program's entry is a definition of arity 1")
	}

	if r.p < len(s) {
		return nil, errors.New("binary: there are bytes after the program")
	}

	return {
		Defs: r.defs,
		Entry: entry,
	}, nil
}

// EncodeProgram writes a program, with the program header.
func EncodeProgram(p *Program) ([]byte, error) {
	w := &writer{
		buf: {programHeader},
	}

	w.mag(uint64(len(p.Defs)))

	for _, d := range p.Defs {
		w.mag(uint64(d.Arity))

		if err := w.form(d.Body); err != nil {
			return nil, err
		}
	}

	w.mag(uint64(p.Entry))

	return w.buf, nil
}

// value writes a value. What is still to be written is kept in a slice, not on Go's stack, so a value of any depth can be written.
func (w *writer) value(v Value) error {
	todo := []Value{v}

	for len(todo) > 0 {
		v, todo = todo[len(todo)-1], todo[:len(todo)-1]

		switch x := v.(type) {
		case *Block:
			w.buf = append(w.buf, vBlock)

			w.mag(uint64(len(x.Fields)))

			for _, f := range slices.Backward(x.Fields) {
				todo = append(todo, f)
			}
		case *Cell:
			w.buf = append(w.buf, vCell)
			todo = append(todo, x.Tail, x.Head)
		case *Fn:
			return errors.New("binary: a function has no binary form")
		case *Map:
			w.buf = append(w.buf, vMap)

			w.mag(uint64(x.Len()))

			from := len(todo)

			x.Each(func(key, val Value) bool {
				todo = append(todo, key, val)

				return true
			})
			slices.Reverse(todo[from:])
		case *big.Int, Small:
			w.integer(v, vPos, vNeg)
		case Bytes:
			w.buf = append(w.buf, vBytes)

			w.mag(uint64(len(x)))

			w.buf = append(w.buf, x...)
		case NilT:
			w.buf = append(w.buf, vNil)
		}
	}

	return nil
}

// DecodeValue reads bytes that must be exactly one value.
func DecodeValue(s []byte) (Value, error) {
	if len(s) < 1 || s[0] != valueHeader {
		return nil, errors.New("binary: the bytes are not a value")
	}

	r := &reader{
		s: s,
		p: 1,
	}

	v, err := r.value()
	if err != nil {
		return nil, err
	}

	if r.p < len(s) {
		return nil, errors.New("binary: there are bytes after the value")
	}

	return v, nil
}

// EncodeValue writes a value, with the value header (../../10/SPEC.md section 12.1).
func EncodeValue(v Value) ([]byte, error) {
	w := &writer{
		buf: {valueHeader},
	}

	if err := w.value(v); err != nil {
		return nil, err
	}

	return w.buf, nil
}
