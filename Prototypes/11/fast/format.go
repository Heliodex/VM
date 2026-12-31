package fast

import (
	"errors"
	"fmt"
	"math/big"
	"slices"
)

type (
	// ---- reading
	reader struct {
		s []byte
		p int
		// nodePool and kidPool are the pools the forms are read into, so a program's nodes are a few large arrays, not many small objects: the collector scans every object it finds, and a program is scanned each cycle.
		nodePool []Node
		kidPool  []*Node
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
	valueHeader   = 1
	// The tags of a value.
	vNil   = 0
	vCell  = 1
	vPos   = 2
	vNeg   = 3
	vBlock = 5
	vBytes = 6
	vMap   = 8
	// The tags of a form.
	fLit    = 0x00
	fArg    = 0x01
	fGlobal = 0x02
	fCall   = 0x03
	fIf     = 0x04
	fLet    = 0x05
	fPrim   = 0x06
	fMake   = 0x07
	fField  = 0x08
	fSwitch = 0x09
	fFall   = 0x0a
	fLookup = 0x0b
	// The tags of a form's constant.
	cPos   = 0x00
	cNeg   = 0x01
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

// pos writes a position, which is a count, an index, a tag or an arity.
func (w *writer) pos(n int) error {
	if n < 0 {
		return errors.New("binary: a position must be a whole number from 0 up")
	}

	w.mag(uint64(n))

	return nil
}

func (w *writer) value(v Value) error {
	switch x := v.(type) {
	case *Cell:
		w.buf = append(w.buf, vCell)

		if err := w.value(x.Head); err != nil {
			return err
		}

		return w.value(x.Tail)
	case *Block:
		w.buf = append(w.buf, vBlock)

		w.mag(uint64(len(x.Fields)))

		for _, f := range x.Fields {
			if err := w.value(f); err != nil {
				return err
			}
		}
	case Bytes:
		w.buf = append(w.buf, vBytes)

		w.mag(uint64(len(x)))

		w.buf = append(w.buf, x...)
	case *Fn:
		return errors.New("binary: a function has no binary form")
	case *Map:
		w.buf = append(w.buf, vMap)

		w.mag(uint64(x.Len()))

		var err error

		x.Each(func(key, val Value) bool {
			if err = w.value(key); err == nil {
				err = w.value(val)
			}

			return err == nil
		})

		return err
	case *big.Int, Small:
		w.integer(v, vPos, vNeg)
	case NilT:
		w.buf = append(w.buf, vNil)
	}

	return nil
}

func (r *reader) value() (Value, error) {
	t, err := r.byteOf("a value")
	if err != nil {
		return nil, err
	}

	switch t {
	case vNil:
		return NIL, nil
	case vCell:
		h, err := r.value()
		if err != nil {
			return nil, err
		}

		tl, err := r.value()
		if err != nil {
			return nil, err
		}

		return &Cell{
			Head: h,
			Tail: tl,
		}, nil
	case vBlock:
		n, err := r.pos("a count")
		if err != nil {
			return nil, err
		}

		var items []Value

		for range n {
			v, err := r.value()
			if err != nil {
				return nil, err
			}

			items = append(items, v)
		}

		return block(items), nil
	case vBytes:
		return r.bytes()
	case vPos:
		return r.integer(false)
	case vNeg:
		return r.integer(true)
	case vMap:
		n, err := r.pos("a count")
		if err != nil {
			return nil, err
		}

		var (
			m    *Map
			last Value
		)

		for range n {
			key, err := r.value()
			if err != nil {
				return nil, err
			}

			if !isKey(key) {
				return nil, errors.New("binary: a map key has no function or map in it")
			}

			if last != nil && !before(last, key) {
				return nil, errors.New("binary: the keys of a map are in increasing order")
			}

			val, err := r.value()
			if err != nil {
				return nil, err
			}

			m, last = m.Put(key, val), key
		}

		return m, nil
	}

	return nil, fmt.Errorf("binary: tag %d is not a value", t)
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

func (w *writer) form(n *Node) error {
	switch n.Op {
	case OpLit:
		w.buf = append(w.buf, fLit)

		return w.constant(n.Lit)
	case OpArg:
		w.buf = append(w.buf, fArg)

		return w.pos(n.Index)
	case OpGlobal:
		w.buf = append(w.buf, fGlobal)

		return w.pos(n.Def.Index)
	case OpCall:
		w.buf = append(w.buf, fCall)

		if err := w.pos(len(n.Kids) - 1); err != nil {
			return err
		}

		for _, k := range n.Kids {
			if err := w.form(k); err != nil {
				return err
			}
		}

		return nil
	case OpMake:
		w.buf = append(w.buf, fMake)

		w.mag(uint64(len(n.Kids)))

		for _, k := range n.Kids {
			if err := w.form(k); err != nil {
				return err
			}
		}

		return nil
	case OpSwitch:
		w.buf = append(w.buf, fSwitch)

		if err := w.form(n.Kids[0]); err != nil {
			return err
		}

		w.mag(uint64(len(n.Labels)))

		for i, label := range n.Labels {
			if err := w.pos(label); err != nil {
				return err
			}

			if err := w.form(n.Kids[i+1]); err != nil {
				return err
			}
		}

		return w.form(n.Kids[len(n.Kids)-1])
	case OpFall:
		w.buf = append(w.buf, fFall)

		return nil
	case OpLookup:
		w.buf = append(w.buf, fLookup)

		for _, k := range n.Kids {
			if err := w.form(k); err != nil {
				return err
			}
		}

		return nil
	case OpField:
		w.buf = append(w.buf, fField)

		if err := w.pos(n.Index); err != nil {
			return err
		}

		return w.form(n.Kids[0])
	case OpIf:
		w.buf = append(w.buf, fIf)

		for _, k := range n.Kids {
			if err := w.form(k); err != nil {
				return err
			}
		}

		return nil
	case OpLet:
		w.buf = append(w.buf, fLet)

		for _, k := range n.Kids {
			if err := w.form(k); err != nil {
				return err
			}
		}

		return nil
	case OpPrim:
		if arity(n.Tag) < 0 {
			return fmt.Errorf("binary: primitive %d does not exist", n.Tag)
		}

		if len(n.Kids) != primArity[n.Tag] {
			return fmt.Errorf("binary: primitive %d takes %d arguments, but is given %d", n.Tag, primArity[n.Tag], len(n.Kids))
		}

		w.buf = append(w.buf, fPrim)

		if err := w.pos(n.Tag); err != nil {
			return err
		}

		for _, k := range n.Kids {
			if err := w.form(k); err != nil {
				return err
			}
		}

		return nil
	}

	return errors.New("binary: a form of no kind")
}

func (r *reader) form() (*Node, error) {
	t, err := r.byteOf("a form")
	if err != nil {
		return nil, err
	}

	switch t {
	case fLit:
		v, err := r.constant()
		if err != nil {
			return nil, err
		}

		return r.node({
			Op:  OpLit,
			Lit: v,
		}), nil
	case fArg:
		i, err := r.pos("an index")
		if err != nil {
			return nil, err
		}

		return r.node({
			Op:    OpArg,
			Index: i,
		}), nil
	case fCall:
		n, err := r.pos("a count")
		if err != nil {
			return nil, err
		}

		// The parts are appended as they are read, so a count larger than the bytes cannot allocate what it claims.
		var kids []*Node

		for i := 0; i <= n; i++ {
			k, err := r.form()
			if err != nil {
				return nil, err
			}

			kids = append(kids, k)
		}

		return r.node({
			Op:   OpCall,
			Kids: kids,
		}), nil
	case fGlobal:
		i, err := r.pos("a definition")
		if err != nil {
			return nil, err
		}

		if i >= len(r.defs) {
			return nil, fmt.Errorf("binary: definition %d does not exist", i)
		}

		return r.node({
			Op:  OpGlobal,
			Def: r.defs[i],
		}), nil
	case fMake:
		n, err := r.pos("a count")
		if err != nil {
			return nil, err
		}

		var kids []*Node

		for range n {
			k, err := r.form()
			if err != nil {
				return nil, err
			}

			kids = append(kids, k)
		}

		return r.node({
			Op:   OpMake,
			Kids: kids,
		}), nil
	case fSwitch:
		subject, err := r.form()
		if err != nil {
			return nil, err
		}

		n, err := r.pos("a count")
		if err != nil {
			return nil, err
		}

		kids := []*Node{subject}

		var labels []int

		for range n {
			label, err := r.pos("a label")
			if err != nil {
				return nil, err
			}

			if len(labels) > 0 && label <= labels[len(labels)-1] {
				return nil, errors.New("binary: a switch's labels are in increasing order")
			}

			body, err := r.form()
			if err != nil {
				return nil, err
			}

			labels, kids = append(labels, label), append(kids, body)
		}

		other, err := r.form()
		if err != nil {
			return nil, err
		}

		return r.node({
			Op:     OpSwitch,
			Labels: labels,
			Kids:   append(kids, other),
		}), nil
	case fFall:
		return r.node({
			Op: OpFall,
		}), nil
	case fLookup:
		kids := r.kids(4)

		for i := range kids {
			if kids[i], err = r.form(); err != nil {
				return nil, err
			}
		}

		return r.node({
			Op:   OpLookup,
			Kids: kids,
		}), nil
	case fField:
		i, err := r.pos("an item")
		if err != nil {
			return nil, err
		}

		e, err := r.form()
		if err != nil {
			return nil, err
		}

		return r.node({
			Op:    OpField,
			Index: i,
			Kids:  {e},
		}), nil
	case fIf:
		kids := r.kids(3)

		for i := range kids {
			if kids[i], err = r.form(); err != nil {
				return nil, err
			}
		}

		return r.node({
			Op:   OpIf,
			Kids: kids,
		}), nil
	case fLet:
		e, err := r.form()
		if err != nil {
			return nil, err
		}

		b, err := r.form()
		if err != nil {
			return nil, err
		}

		return r.node({
			Op:   OpLet,
			Kids: {e, b},
		}), nil
	case fPrim:
		op, err := r.pos("a primitive")
		if err != nil {
			return nil, err
		}

		if arity(op) < 0 {
			return nil, fmt.Errorf("binary: primitive %d does not exist", op)
		}

		kids := r.kids(primArity[op])

		for i := range kids {
			if kids[i], err = r.form(); err != nil {
				return nil, err
			}
		}

		return r.node({
			Op:   OpPrim,
			Tag:  op,
			Kids: kids,
		}), nil
	}

	return nil, fmt.Errorf("binary: tag %d is not a form", t)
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
		Defs:  r.defs,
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
