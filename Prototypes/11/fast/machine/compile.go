package machine

import (
	"fmt"
	"slices"
)

// Each form is made, once, when the program is loaded, into a Go function that evaluates it in a frame. The parts of a form are evaluated in the order written (../../SPEC.md section 3.2). Errors, running out of time and running out of stack end the run by a panic, which Apply recovers.
//
// A few shapes that are common in any program have functions of their own: an argument read from a slot or written as a constant, the first two items of a block of two, integers that stay in an int64, a comparison that is only tested, and a call of a named function with all its arguments.

type (
	// thunk gives the value of a form in a frame. That of a form in tail position may give tail instead, for the call it has left to be made (run.go).
	thunk func(s *runState, env []Value) Value

	// predicate is a thunk of a condition, which makes no value.
	predicate func(s *runState, env []Value) bool
)

const (
	// A switch is looked up in a table when its largest label is below maxTable, and below tableSpread for each case, so that the table is not far larger than the switch.
	maxTable = 1_024
	tableSpread = 8

	// The most arguments a tail call holds on Go's stack while it has them.
	maxHeld = 8
)

// compile makes the function of a form, whose parts have theirs already.
func (f *form) compile() {
	n := f.n

	switch n.Op {
	case OpLit:
		f.lit = n.Lit
	case OpMake:
		f.lit = constant(f.parts)
	}

	if f.lit != nil {
		f.run = constantly(f.lit)

		return
	}

	switch n.Op {
	case OpLocal:
		f.run = local(n.Index)
	case OpGlobal:
		f.run = global(n.Def)
	case OpCall:
		f.run = compileCall(f)
	case OpMake:
		f.run = compileMake(f)
	case OpField:
		f.run = compileField(f)
	case OpPrim:
		f.run = compilePrim(f)
	case OpIf:
		cond, then, other := condition(f.parts[0]), f.parts[1].run, f.parts[2].run
		f.run = func(s *runState, env []Value) Value {
			if cond(s, env) {
				return then(s, env)
			}

			return other(s, env)
		}
	case OpLet:
		f.run = compileLet(f)
	case OpSwitch:
		f.run = compileSwitch(f)
	case OpFall:
		// Nothing of the case it gives up is left to do: a fall is the last thing its case does.
		other, at := f.fall.run, f.fallSlots
		f.run = func(s *runState, env []Value) Value {
			return other(s, env[:at])
		}
	case OpLookup:
		table, key, found, missing := f.parts[0].run, f.parts[1].run, f.parts[2].run, f.parts[3].run
		f.run = func(s *runState, env []Value) Value {
			m := table(s, env)

			if v, ok := s.lookup(m, key(s, env)); ok {
				return found(s, append(env, v))
			}

			return missing(s, env)
		}
	}
}

// constant is the block that a make of these parts always gives, or nil when the parts are not all constants.
func constant(parts []*form) Value {
	items := make([]Value, len(parts))

	for i, p := range parts {
		if p.lit == nil {
			return nil
		}

		items[i] = p.lit
	}

	return BlockOf(items...)
}

func constantly(v Value) thunk {
	return func(*runState, []Value) Value {
		return v
	}
}

func local(i int) thunk {
	return func(_ *runState, env []Value) Value {
		return env[i]
	}
}

func global(def *Def) thunk {
	if def.Arity > 0 {
		return constantly(def.fn)
	}

	return func(s *runState, _ []Value) Value {
		if v := s.values[def.Index]; v != nil {
			return v
		}

		return s.compute(def)
	}
}

func compileCall(f *form) thunk {
	callee := f.parts[0]
	args := make([]thunk, len(f.parts)-1)

	for i, p := range f.parts[1:] {
		args[i] = p.run
	}

	// A function that is named is known now, and so is whether it is given all it takes, or too little for a call, which is how a lambda is made.
	if def := callee.n.Def; callee.n.Op == OpGlobal && def.Arity > 0 {
		switch {
		case len(args) > 0 && len(args) < def.Arity:
			return compilePartial(def, args)
		case len(args) == def.Arity && !f.tail:
			return compileDirect(def, args)
		}
	}

	if f.tail {
		return compileTailCall(callee, args)
	}

	of := callee.run

	return func(s *runState, env []Value) Value {
		fv := of(s, env)

		// When the arguments are all it takes, they are written straight into its frame, which is above whatever their own calls use.
		if fn, ok := fv.(*Fn); ok && len(fn.Args)+len(args) == fn.Def.Arity {
			frame := s.frame(fn.Def)
			copy(frame, fn.Args)

			for i, arg := range args {
				frame[len(fn.Args)+i] = arg(s, env)
			}

			return s.invoke(fn.Def, frame)
		}

		base := s.push(env, args)
		v := s.apply(fv, s.args[base:])

		s.popArgs(base)

		return v
	}
}

// push evaluates the arguments, and gives where in args they are from.
func (s *runState) push(env []Value, args []thunk) int {
	base := len(s.args)

	for _, arg := range args {
		v := arg(s, env)
		s.args = append(s.args, v)
	}

	return base
}

// popArgs takes the arguments from base on off args, which keeps no value alive.
func (s *runState) popArgs(base int) {
	clear(s.args[base:])

	s.args = s.args[:base]
}

// compilePartial is a call of def with fewer arguments than it takes, which gives a function holding them.
func compilePartial(def *Def, args []thunk) thunk {
	return func(s *runState, env []Value) Value {
		f := newFn(def, len(args))

		for i, arg := range args {
			f.Args[i] = arg(s, env)
		}

		return f
	}
}

// compileDirect is a call, not in tail position, of def with all its arguments.
func compileDirect(def *Def, args []thunk) thunk {
	switch len(args) {
	case 1:
		first := args[0]

		return func(s *runState, env []Value) Value {
			a := first(s, env)
			frame := s.frame(def)
			frame[0] = a

			return s.invoke(def, frame)
		}
	case 2:
		first, second := args[0], args[1]

		return func(s *runState, env []Value) Value {
			a := first(s, env)
			b := second(s, env)
			frame := s.frame(def)
			frame[0], frame[1] = a, b

			return s.invoke(def, frame)
		}
	}

	return func(s *runState, env []Value) Value {
		frame := s.frame(def)

		for i, arg := range args {
			frame[i] = arg(s, env)
		}

		return s.invoke(def, frame)
	}
}

// compileTailCall is a call in tail position. Its arguments read the frame that the call is to take over, so they all have their values before it does.
func compileTailCall(callee *form, args []thunk) thunk {
	if def := callee.n.Def; callee.n.Op == OpGlobal && def.Arity == len(args) {
		switch len(args) {
		case 1:
			first := args[0]

			return func(s *runState, env []Value) Value {
				a := first(s, env)
				frame := s.replace(env, def)
				frame[0] = a

				return tail
			}
		case 2:
			first, second := args[0], args[1]

			return func(s *runState, env []Value) Value {
				a := first(s, env)
				b := second(s, env)
				frame := s.replace(env, def)
				frame[0], frame[1] = a, b

				return tail
			}
		case 3:
			first, second, third := args[0], args[1], args[2]

			return func(s *runState, env []Value) Value {
				a := first(s, env)
				b := second(s, env)
				c := third(s, env)
				frame := s.replace(env, def)
				frame[0], frame[1], frame[2] = a, b, c

				return tail
			}
		}

		if len(args) > 3 && len(args) <= maxHeld {
			return func(s *runState, env []Value) Value {
				var held [maxHeld]Value

				for i, arg := range args {
					held[i] = arg(s, env)
				}

				copy(s.replace(env, def), held[:len(args)])

				return tail
			}
		}
	}

	of := callee.run

	return func(s *runState, env []Value) Value {
		fv := of(s, env)

		base := s.push(env, args)
		v := s.tailApply(env, fv, s.args[base:])

		s.popArgs(base)

		return v
	}
}

func compileMake(f *form) thunk {
	if len(f.parts) == 2 {
		first, second := f.parts[0].run, f.parts[1].run

		return func(s *runState, env []Value) Value {
			a := first(s, env)

			return &Pair{a, second(s, env)}
		}
	}

	parts := make([]thunk, len(f.parts))

	for i, p := range f.parts {
		parts[i] = p.run
	}

	return func(s *runState, env []Value) Value {
		b := newBlock(len(parts))

		for i, part := range parts {
			b.Items[i] = part(s, env)
		}

		return b
	}
}

// fieldOfSlot is whether a form is an item of a block in a slot.
func fieldOfSlot(n *Node) bool {
	return n.Op == OpField && n.Kids[0].Op == OpLocal
}

// compileLet is a let. The commonest are those that take a block apart, and most of those a list into its head and its tail, which is done at once.
func compileLet(f *form) thunk {
	bound, body := f.parts[0].run, f.parts[1].run
	n := f.n.Kids[0]

	if !fieldOfSlot(n) {
		return func(s *runState, env []Value) Value {
			v := bound(s, env)

			return body(s, append(env, v))
		}
	}

	slot, i := n.Kids[0].Index, n.Index

	if next := f.n.Kids[1]; i == 0 && next.Op == OpLet && fieldOfSlot(next.Kids[0]) && next.Kids[0].Index == 1 && next.Kids[0].Kids[0].Index == slot {
		second, body := f.parts[1].parts[0].run, f.parts[1].parts[1].run

		return func(s *runState, env []Value) Value {
			if p, ok := env[slot].(*Pair); ok {
				return body(s, append(env, p[0], p[1]))
			}

			env = append(env, bound(s, env))

			return body(s, append(env, second(s, env)))
		}
	}

	return func(s *runState, env []Value) Value {
		if p, ok := env[slot].(*Pair); ok && i < 2 {
			return body(s, append(env, p[i&1]))
		}

		return body(s, append(env, bound(s, env)))
	}
}

func compileSwitch(f *form) thunk {
	subject := f.parts[0].run
	other := f.parts[len(f.parts)-1].run
	labels := slices.Clone(f.n.Labels)
	cases := make([]thunk, len(labels))

	for i := range cases {
		cases[i] = f.parts[i+1].run
	}

	if last := len(labels) - 1; last >= 0 && labels[last] < min(maxTable, tableSpread*len(labels)) {
		table := make([]thunk, labels[last]+1)

		for i := range table {
			table[i] = other
		}

		for i, label := range labels {
			table[label] = cases[i]
		}

		return func(s *runState, env []Value) Value {
			v := subject(s, env)
			if x, ok := v.(Small); ok && uint64(x) < uint64(len(table)) {
				return table[x](s, env)
			}

			s.switched(v)

			return other(s, env)
		}
	}

	return func(s *runState, env []Value) Value {
		v := subject(s, env)
		if x, ok := v.(Small); ok {
			if i, found := slices.BinarySearch(labels, int(x)); found {
				return cases[i](s, env)
			}
		}

		s.switched(v)

		return other(s, env)
	}
}

func compileField(f *form) thunk {
	i, of := f.n.Index, f.parts[0]

	// Most fields are the head or the tail of a list, or the parts of a pair, read from a slot.
	if of.n.Op == OpLocal && i < 2 {
		slot := of.n.Index

		return func(s *runState, env []Value) Value {
			v := env[slot]

			if p, ok := v.(*Pair); ok {
				return p[i&1]
			}

			return s.field(v, i)
		}
	}

	from := of.run

	return func(s *runState, env []Value) Value {
		return s.field(from(s, env), i)
	}
}

func compilePrim(f *form) thunk {
	op := f.n.Prim

	switch len(f.parts) {
	case 0:
		return func(s *runState, env []Value) Value {
			return s.prim(op, nil)
		}
	case 1:
		first := f.parts[0].run

		return func(s *runState, env []Value) Value {
			// A primitive does not keep the slice of its arguments, so they are held on Go's stack.
			vals := [1]Value{first(s, env)}

			return s.prim(op, vals[:])
		}
	case 2:
		switch op {
		case primEq, primLt:
			holds := comparison(f)

			return func(s *runState, env []Value) Value {
				return Bool(holds(s, env))
			}
		case primAdd, primSub, primMul, primDiv, primMod:
			return compileArithmetic(f)
		}

		first, second := f.parts[0].run, f.parts[1].run

		return func(s *runState, env []Value) Value {
			a := first(s, env)
			vals := [2]Value{a, second(s, env)}

			return s.prim(op, vals[:])
		}
	}

	if op == primSlice && endsAtItsLength(f.n) {
		return compileRest(f)
	}

	first, second, third := f.parts[0].run, f.parts[1].run, f.parts[2].run

	return func(s *runState, env []Value) Value {
		a := first(s, env)
		b := second(s, env)
		vals := [3]Value{a, b, third(s, env)}

		return s.prim(op, vals[:])
	}
}

// compileArithmetic is add to mod, which are done here while the integers and the result fit in an int64. The commonest operands, a slot and a literal, are read without a call.
func compileArithmetic(f *form) thunk {
	op := f.n.Prim
	first, second := f.parts[0].run, f.parts[1].run

	// rest is every case that is not a short one: other values, which the primitive words, and results past an int64.
	rest := func(s *runState, a, b Value) Value {
		vals := [2]Value{a, b}

		return s.prim(op, vals[:])
	}

	if y, ok := f.parts[1].lit.(Small); ok && f.parts[0].n.Op == OpLocal {
		slot, second := f.parts[0].n.Index, f.parts[1].lit

		return func(s *runState, env []Value) Value {
			a := env[slot]
			if x, ok := a.(Small); ok {
				if r, ok := small(op, x, y); ok {
					return box(r)
				}
			}

			return rest(s, a, second)
		}
	}

	return func(s *runState, env []Value) Value {
		a := first(s, env)
		b := second(s, env)

		if x, ok := a.(Small); ok {
			if y, ok := b.(Small); ok {
				if r, ok := small(op, x, y); ok {
					return box(r)
				}
			}
		}

		return rest(s, a, b)
	}
}

// small is add to mod of two integers that fit in an int64, and false when the result does not, or there is none.
func small(op int, x, y Small) (Small, bool) {
	switch op {
	case primAdd:
		r := x + y

		return r, y >= 0 && r >= x || y < 0 && r < x
	case primSub:
		r := x - y

		return r, y >= 0 && r <= x || y < 0 && r > x
	case primMul:
		// Both fit in 32 bits, so the product fits in 64.
		return x * y, x >= -(1<<31) && x < 1<<31 && y >= -(1<<31) && y < 1<<31
	}

	// Division by zero is an error, and by -1 may not fit.
	if y == 0 || y == -1 {
		return 0, false
	}

	// The quotient is rounded down, and the remainder has the sign of the divisor.
	r := x % y
	less := r != 0 && r < 0 != (y < 0)

	if op == primMod {
		if less {
			r += y
		}

		return r, true
	}

	q := x / y
	if less {
		q--
	}

	return q, true
}

// endsAtItsLength is whether a slice is of the bytes in a slot, up to their own length.
func endsAtItsLength(n *Node) bool {
	of, end := n.Kids[0], n.Kids[2]

	return of.Op == OpLocal && end.Op == OpPrim && end.Prim == primLength && end.Kids[0].Op == OpLocal && end.Kids[0].Index == of.Index
}

// compileRest is the slice of all the bytes from a position on. The length is not made into a value on the way, which would take an allocation for each.
func compileRest(f *form) thunk {
	slot, from := f.n.Kids[0].Index, f.parts[1].run

	return func(s *runState, env []Value) Value {
		of := env[slot]
		i := from(s, env)

		if b, ok := of.(Bytes); ok {
			if x, ok := i.(Small); ok && x >= 0 && x <= Small(len(b)) {
				return b[x:]
			}
		}

		// Everything else is an error, which the primitive words. The length comes first, as it did.
		length := [1]Value{of}
		vals := [3]Value{of, i, s.prim(primLength, length[:])}

		return s.prim(primSlice, vals[:])
	}
}

// comparison is the function of an eq or an lt as a condition.
func comparison(f *form) predicate {
	op := f.n.Prim
	first, other := f.parts[0].run, f.parts[1]
	second := other.run

	// rest is every case that is not one of the short ones.
	rest := func(s *runState, a, b Value) bool {
		vals := [2]Value{a, b}

		return s.prim(op, vals[:]) != Small(0)
	}

	// Most comparisons are of two integers, such as a character against a literal.
	if x, ok := other.lit.(Small); ok && f.parts[0].n.Op == OpLocal {
		slot := f.parts[0].n.Index

		if op == primEq {
			return func(s *runState, env []Value) bool {
				a := env[slot]
				if y, ok := a.(Small); ok {
					return y == x
				}

				return rest(s, a, x)
			}
		}

		return func(s *runState, env []Value) bool {
			a := env[slot]
			if y, ok := a.(Small); ok {
				return y < x
			}

			return rest(s, a, x)
		}
	}

	if x, ok := other.lit.(Small); ok {
		if op == primEq {
			return func(s *runState, env []Value) bool {
				a := first(s, env)
				if y, ok := a.(Small); ok {
					return y == x
				}

				return rest(s, a, x)
			}
		}

		return func(s *runState, env []Value) bool {
			a := first(s, env)
			if y, ok := a.(Small); ok {
				return y < x
			}

			return rest(s, a, x)
		}
	}

	// Whether a list is empty.
	if op == primEq && other.lit == Nil {
		return func(s *runState, env []Value) bool {
			a := first(s, env)

			switch a.(type) {
			case *Pair:
				return false
			case NilT:
				return true
			}

			return rest(s, a, Nil)
		}
	}

	return func(s *runState, env []Value) bool {
		a := first(s, env)
		b := second(s, env)

		if x, ok := a.(Small); ok {
			if y, ok := b.(Small); ok {
				if op == primEq {
					return x == y
				}

				return x < y
			}
		}

		return rest(s, a, b)
	}
}

// condition is the function of the condition of an if.
func condition(f *form) predicate {
	if f.n.Op == OpPrim && (f.n.Prim == primEq || f.n.Prim == primLt) {
		return comparison(f)
	}

	value := f.run

	return func(s *runState, env []Value) bool {
		v := value(s, env)
		if x, ok := v.(Small); ok {
			return x != 0
		}

		if !isInt(v) {
			s.fail("if needs an integer condition")
		}

		return sign(v) != 0
	}
}

// prim applies a primitive, and ends the run when it is an error.
func (s *runState) prim(op int, vals []Value) Value {
	res, msg := prim(op, vals)
	if msg != "" {
		s.fail(msg)
	}

	return res
}

// switched ends the run if the subject of a switch that took its default is no integer.
func (s *runState) switched(v Value) {
	if !isInt(v) {
		s.fail("switch needs an integer")
	}
}

// field is item i of a block.
func (s *runState) field(v Value, i int) Value {
	items, _ := Items(v)
	if i >= len(items) {
		s.fail(fmt.Sprintf("field %d of a value that has no such field", i))
	}

	return items[i]
}

// lookup is the value of a key in a map, and whether it has one (../../SPEC.md section 3.4).
func (s *runState) lookup(m, key Value) (Value, bool) {
	table, ok := m.(*Map)
	if !ok {
		s.fail("a map operation on a value that is not a map")
	}

	if !isKey(key) {
		s.fail("a map key with a function or a map in it")
	}

	return table.Get(key)
}
