package machine

import (
	"fmt"
	"slices"
)

// Each form is made, once, when the program is loaded, into a Go function that evaluates it in a frame. The parts of a form are evaluated in the order written (../../SPEC.md section 3.2). Errors, running out of time and running out of stack end the run by a panic, which Apply recovers. Calls are in call.go, and primitives in operator.go.
//
// Some forms have a second function, and some a third, for a part that is read from a slot or written as a constant, which is not a call then. Each is there because without it and its like some program of ../../l3/bench/ is clearly slower (../../REVIEW.md).

// thunk gives the value of a form in a frame. That of a form in tail position may give tail instead, for the call it has left to be made (run.go).
type thunk func(s *runState, env []Value) Value

// A switch is looked up in a table when its largest label is below maxTable, and below tableSpread for each case, so that the table is not far larger than the switch.
const (
	maxTable = 1_024
	tableSpread = 8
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

// compileLet is a let. Most take a block apart, and most of those a list into its head and its tail, which is done at once.
func compileLet(f *form) thunk {
	bound, body := f.parts[0].run, f.parts[1].run

	if of := f.n.Kids[0]; of.Op == OpField && of.Kids[0].Op == OpLocal && of.Index < 2 {
		slot, i := of.Kids[0].Index, of.Index

		return func(s *runState, env []Value) Value {
			if p, ok := env[slot].(*Pair); ok {
				return body(s, append(env, p[i&1]))
			}

			return body(s, append(env, bound(s, env)))
		}
	}

	return func(s *runState, env []Value) Value {
		v := bound(s, env)

		return body(s, append(env, v))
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

			if x, ok := v.(Small); ok {
				if uint64(x) < uint64(len(table)) {
					return table[x](s, env)
				}
			} else if !isInt(v) {
				s.fail("switch needs an integer")
			}

			return other(s, env)
		}
	}

	return func(s *runState, env []Value) Value {
		v := subject(s, env)

		if x, ok := v.(Small); ok {
			if i, found := slices.BinarySearch(labels, int(x)); found {
				return cases[i](s, env)
			}
		} else if !isInt(v) {
			s.fail("switch needs an integer")
		}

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
