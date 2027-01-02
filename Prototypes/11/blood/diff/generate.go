package main

// Random programs that mostly run: forms are made for a kind of value, with now and then a form of another kind, so that every error is met too. Definition i calls only definitions after it, and itself on a smaller first argument, so most programs end.

import (
	"math/big"
	"math/rand/v2"

	"proto11/fast/machine"
)

type kind int

const (
	kInt kind = iota
	kBytes
	kList
	kPair // a block of an integer and any value
	kMap  // from integers to integers
	kFn   // a function of one integer to an integer
	kAny
	kinds
)

type sig struct {
	params []kind
	result kind
}

type gen struct {
	r    *rand.Rand
	defs []*machine.Def
	sigs []sig
	// me is the definition being made, and budget how many more forms it may have.
	me, budget int
	env        []kind
	fall       bool
}

func node(op machine.Op, kids ...*machine.Node) *machine.Node {
	return &machine.Node{Op: op, Kids: kids}
}

func lit(v machine.Value) *machine.Node {
	return &machine.Node{Op: machine.OpLit, Lit: v}
}

func prim(p int, kids ...*machine.Node) *machine.Node {
	return &machine.Node{Op: machine.OpPrim, Prim: p, Kids: kids}
}

func local(i int) *machine.Node {
	return &machine.Node{Op: machine.OpLocal, Index: i}
}

const (
	add, sub, mul, div, mod, lt, eq, empty, put, entries, length, at, slice, join, pack, remove = 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15
)

func (g *gen) integer() *machine.Node {
	r := g.r
	switch r.IntN(8) {
	case 0:
		x := new(big.Int).Lsh(big.NewInt(int64(r.IntN(7)-3)), uint(60+r.IntN(80)))
		return lit(machine.Integer(x.Add(x, big.NewInt(int64(r.IntN(5)-2)))))
	case 1:
		return lit(machine.Small([]int64{-9223372036854775808, 9223372036854775807, -1, 4294967296, 3037000500}[r.IntN(5)]))
	default:
		return lit(machine.Small(r.IntN(12) - 3))
	}
}

func (g *gen) bytes() *machine.Node {
	b := make([]byte, g.r.IntN(5))
	for i := range b {
		b[i] = byte(g.r.IntN(4) * 85)
	}
	return lit(machine.Bytes(b))
}

// leaf is a form of the kind with no parts, or few.
func (g *gen) leaf(k kind) *machine.Node {
	var slots []int
	for i, t := range g.env {
		if t == k || k == kAny {
			slots = append(slots, i)
		}
	}
	if len(slots) > 0 && g.r.IntN(4) > 0 {
		return local(slots[g.r.IntN(len(slots))])
	}
	switch k {
	case kInt:
		return g.integer()
	case kBytes:
		return g.bytes()
	case kList:
		return node(machine.OpMake)
	case kPair:
		return node(machine.OpMake, g.integer(), g.integer())
	case kMap:
		return prim(empty)
	case kFn:
		for i := len(g.defs) - 1; i > g.me; i-- {
			s := g.sigs[i]
			if s.result == kInt && len(s.params) == 1 && s.params[0] == kInt {
				return &machine.Node{Op: machine.OpGlobal, Def: g.defs[i]}
			}
		}
		// The last definition is always one.
		return &machine.Node{Op: machine.OpGlobal, Def: g.defs[len(g.defs)-1]}
	}
	return g.leaf(kind(g.r.IntN(int(kAny))))
}

func (g *gen) with(k kind, f func() *machine.Node) *machine.Node {
	g.env = append(g.env, k)
	n := f()
	g.env = g.env[:len(g.env)-1]
	return n
}

// form is a form that mostly gives a value of kind k. fall is whether it is at a fall point.
func (g *gen) form(k kind, depth int, fall bool) *machine.Node {
	r := g.r
	g.budget--
	if r.IntN(150) == 0 {
		k = kind(r.IntN(int(kinds)))
	}
	if fall && r.IntN(5) == 0 {
		return node(machine.OpFall)
	}
	if depth > 5 || g.budget < 0 {
		return g.leaf(k)
	}
	part := func(k kind) *machine.Node { return g.form(k, depth+1, false) }
	// The forms that give any kind.
	switch r.IntN(12) {
	case 0:
		return node(machine.OpIf, g.cond(depth+1), g.form(k, depth+1, fall), g.form(k, depth+1, fall))
	case 1:
		t := kind(r.IntN(int(kinds)))
		v := part(t)
		return node(machine.OpLet, v, g.with(t, func() *machine.Node { return g.form(k, depth+1, fall) }))
	case 2:
		return g.selection(k, depth, fall)
	case 3:
		m, key := part(kMap), part(kInt)
		found := g.with(kInt, func() *machine.Node { return g.form(k, depth+1, fall) })
		return node(machine.OpLookup, m, key, found, g.form(k, depth+1, fall))
	case 4, 5:
		if n := g.call(k, depth); n != nil {
			return n
		}
	case 6:
		if k == kInt || k == kAny {
			p := part(kPair)
			return &machine.Node{Op: machine.OpField, Index: r.IntN(2) * r.IntN(2), Kids: []*machine.Node{p}}
		}
	}
	switch k {
	case kInt:
		switch r.IntN(9) {
		case 0:
			return prim(length, part(kBytes))
		case 1:
			return prim(at, part(kBytes), lit(machine.Small(r.IntN(3))))
		case 2:
			t := kind(r.IntN(int(kFn)))
			return prim([]int{eq, lt}[r.IntN(2)], part(t), part(t))
		case 3:
			return node(machine.OpCall, part(kFn), part(kInt))
		case 4:
			return g.leaf(k)
		default:
			op := []int{add, sub, mul, div, mod}[r.IntN(5)]
			second := part(kInt)
			if r.IntN(2) == 0 {
				second = g.integer()
			}
			return prim(op, part(kInt), second)
		}
	case kBytes:
		switch r.IntN(4) {
		case 0:
			return prim(slice, part(kBytes), lit(machine.Small(r.IntN(3))), lit(machine.Small(r.IntN(3)+1)))
		case 1:
			return prim(join, node(machine.OpMake, part(kBytes), node(machine.OpMake, part(kBytes), node(machine.OpMake))))
		case 2:
			return prim(pack, node(machine.OpMake, part(kInt), node(machine.OpMake)))
		default:
			return g.leaf(k)
		}
	case kList:
		switch r.IntN(4) {
		case 0:
			return prim(entries, part(kMap))
		case 1, 2:
			return node(machine.OpMake, part(kAny), part(kList))
		default:
			return g.leaf(k)
		}
	case kPair:
		if r.IntN(6) == 0 {
			return node(machine.OpMake, g.integer(), g.constant(1))
		}
		return node(machine.OpMake, part(kInt), part(kAny))
	case kMap:
		switch r.IntN(6) {
		case 0:
			return prim(remove, part(kMap), part(kInt))
		case 1:
			return g.leaf(k)
		default:
			return prim(put, part(kMap), part(kInt), part(kInt))
		}
	case kFn:
		// A function of two with one of them, or one of one.
		for i := len(g.defs) - 1; i > g.me; i-- {
			s := g.sigs[i]
			if s.result == kInt && len(s.params) == 2 && s.params[1] == kInt && r.IntN(2) == 0 {
				return node(machine.OpCall, &machine.Node{Op: machine.OpGlobal, Def: g.defs[i]}, part(s.params[0]))
			}
		}
		return g.leaf(k)
	}
	switch r.IntN(3) {
	case 0:
		n := r.IntN(5)
		var items []*machine.Node
		for range n {
			items = append(items, part(kAny))
		}
		return node(machine.OpMake, items...)
	default:
		return g.form(kind(r.IntN(int(kAny))), depth+1, fall)
	}
}

// constant is a value written with constants only, as data in a program is.
func (g *gen) constant(depth int) *machine.Node {
	if depth > 2 || g.r.IntN(3) == 0 {
		switch g.r.IntN(3) {
		case 0:
			return g.bytes()
		case 1:
			return node(machine.OpMake)
		default:
			return g.integer()
		}
	}
	n := 1 + g.r.IntN(2)
	var items []*machine.Node
	for range n {
		items = append(items, g.constant(depth+1))
	}
	return node(machine.OpMake, items...)
}

func (g *gen) field(depth int) *machine.Node {
	k := []kind{kPair, kList, kAny}[g.r.IntN(3)]
	return &machine.Node{Op: machine.OpField, Index: g.r.IntN(2), Kids: []*machine.Node{g.form(k, depth+1, false)}}
}

func (g *gen) cond(depth int) *machine.Node {
	if g.r.IntN(3) == 0 {
		return g.form(kInt, depth, false)
	}
	if depth < 7 && g.budget > 0 {
		g.budget--
		switch g.r.IntN(8) {
		case 0:
			// As `and` and `or` are written.
			other := lit(machine.Small(g.r.IntN(2)))
			if g.r.IntN(2) == 0 {
				return node(machine.OpIf, g.cond(depth+1), g.cond(depth+1), other)
			}
			return node(machine.OpIf, g.cond(depth+1), other, g.cond(depth+1))
		case 1:
			v, c := g.form(kAny, depth+1, false), g.constant(0)
			if g.r.IntN(2) == 0 {
				c = node(machine.OpMake)
			}
			return prim(eq, v, c)
		case 2:
			return prim(eq, g.field(depth), g.constant(1))
		}
	}
	t := kind(g.r.IntN(int(kFn)))
	if g.r.IntN(3) > 0 {
		t = kInt
	}
	return prim([]int{eq, lt}[g.r.IntN(2)], g.form(t, depth, false), g.form(t, depth, false))
}

func (g *gen) selection(k kind, depth int, fall bool) *machine.Node {
	r := g.r
	subject := g.form(kInt, depth+1, false)
	if r.IntN(4) == 0 {
		subject = g.field(depth)
	} else if r.IntN(2) == 0 {
		subject = prim(mod, subject, lit(machine.Small(5)))
	}
	n := &machine.Node{Op: machine.OpSwitch, Kids: []*machine.Node{subject}}
	label := 0
	for range r.IntN(4) {
		label += r.IntN(3)
		if r.IntN(20) == 0 {
			label += 100_000
		}
		n.Labels = append(n.Labels, label)
		n.Kids = append(n.Kids, g.form(k, depth+1, true))
		label++
	}
	n.Kids = append(n.Kids, g.form(k, depth+1, fall))
	return n
}

// call is a call of a later definition that gives the kind, or nil.
func (g *gen) call(k kind, depth int) *machine.Node {
	r := g.r
	var fit []int
	for i := g.me + 1; i < len(g.defs); i++ {
		if g.sigs[i].result == k || k == kAny {
			fit = append(fit, i)
		}
	}
	if len(fit) == 0 {
		return nil
	}
	i := fit[r.IntN(len(fit))]
	d, s := g.defs[i], g.sigs[i]
	f := &machine.Node{Op: machine.OpGlobal, Def: d}
	if d.Arity == 0 {
		return f
	}
	var args []*machine.Node
	for _, p := range s.params {
		args = append(args, g.form(p, depth+1, false))
	}
	// Now and then in two calls.
	if len(args) > 1 && r.IntN(4) == 0 {
		cut := 1 + r.IntN(len(args)-1)
		first := node(machine.OpCall, append([]*machine.Node{f}, args[:cut]...)...)
		return node(machine.OpCall, append([]*machine.Node{first}, args[cut:]...)...)
	}
	return node(machine.OpCall, append([]*machine.Node{f}, args...)...)
}

func generate(r *rand.Rand) (*machine.Program, string) {
	n := 2 + r.IntN(6)
	g := &gen{r: r}
	for i := range n {
		s := sig{result: kind(r.IntN(int(kinds)))}
		for range r.IntN(4) {
			s.params = append(s.params, kind(r.IntN(int(kAny))))
		}
		if i == 0 {
			s = sig{params: []kind{kAny}, result: kAny}
		}
		if i == n-1 {
			s = sig{params: []kind{kInt}, result: kInt}
		}
		g.sigs = append(g.sigs, s)
		g.defs = append(g.defs, machine.NewDef(i, len(s.params)))
	}
	bodies := make([]*machine.Node, n)
	for i := n - 1; i >= 0; i-- {
		s := g.sigs[i]
		g.me, g.budget, g.env = i, 40, append([]kind(nil), s.params...)
		body := g.form(s.result, 0, false)
		// A loop on the first argument, sometimes in tail position and sometimes not.
		if i > 0 && len(s.params) > 0 && s.params[0] == kInt && r.IntN(3) == 0 {
			args := []*machine.Node{prim(sub, local(0), lit(machine.Small(1)))}
			for _, p := range s.params[1:] {
				args = append(args, g.form(p, 3, false))
			}
			again := node(machine.OpCall, append([]*machine.Node{{Op: machine.OpGlobal, Def: g.defs[i]}}, args...)...)
			if s.result == kInt && r.IntN(2) == 0 {
				again = prim(add, body, again)
			} else if s.result == kList && r.IntN(2) == 0 {
				again = node(machine.OpMake, local(0), again)
			}
			body = node(machine.OpIf, prim(lt, local(0), lit(machine.Small(1+r.IntN(40)))), body, again)
		}
		bodies[i] = body
	}
	for i, d := range g.defs {
		check(d.SetBody(bodies[i]))
	}
	inputs := []string{"0", "7", "[-1, <>]", "[3, [1, [2, []]]]", "<00 61 ff>", "[5, 6]", "18446744073709551616", "[]"}
	return &machine.Program{Defs: g.defs, Entry: 0}, inputs[r.IntN(len(inputs))]
}
