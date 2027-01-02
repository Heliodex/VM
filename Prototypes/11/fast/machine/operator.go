package machine

// Primitives as forms. Any of them evaluates its parts and applies its function (prim.go). Arithmetic on integers that stay in an int64 is done in place, and so is an eq or an lt of two, which as the condition of an if makes no value. The rest of a run of bytes, as a walk along it takes at each step, has its own too.

// predicate is a thunk of a condition, which makes no value.
type predicate func(s *runState, env []Value) bool

// endsAtItsLength is whether a slice is of the bytes in a slot, up to their own length.
func endsAtItsLength(n *Node) bool {
	of, end := n.Kids[0], n.Kids[2]

	return of.Op == OpLocal && end.Op == OpPrim && end.Prim == primLength && end.Kids[0].Op == OpLocal && end.Kids[0].Index == of.Index
}

// prim applies a primitive, and ends the run when it is an error.
func (s *runState) prim(op int, a, b, c Value) Value {
	res, msg := primitives[op].apply(a, b, c)
	if msg != "" {
		s.fail(msg)
	}

	return res
}

// comparison is the function of an eq or an lt as a condition.
func comparison(f *form) predicate {
	first, other := f.parts[0].run, f.parts[1]
	op := f.n.Prim
	second := other.run
	// rest is every case that is not one of the short ones.
	rest := func(s *runState, a, b Value) bool {
		return s.prim(op, a, b, nil) != Small(0)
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

// compileArithmetic is add to mod, which are done here while the integers and the result fit in an int64. The commonest operands, a slot and a literal, are read without a call.
func compileArithmetic(f *form) thunk {
	first, second := f.parts[0].run, f.parts[1].run
	op := f.n.Prim

	if y, ok := f.parts[1].lit.(Small); ok && f.parts[0].n.Op == OpLocal {
		slot, second := f.parts[0].n.Index, f.parts[1].lit

		return func(s *runState, env []Value) Value {
			a := env[slot]

			if x, ok := a.(Small); ok {
				if r, ok := small(op, x, y); ok {
					return box(r)
				}
			}

			return s.prim(op, a, second, nil)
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

		return s.prim(op, a, b, nil)
	}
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

		// Everything else is an error, which the primitives word. The length comes first, as it did.
		return s.prim(primSlice, of, i, s.prim(primLength, of, nil, nil))
	}
}

func compilePrim(f *form) thunk {
	op := f.n.Prim

	switch {
	case op <= primMod:
		return compileArithmetic(f)
	case op == primEq || op == primLt:
		holds := comparison(f)

		return func(s *runState, env []Value) Value {
			return Bool(holds(s, env))
		}
	case op == primSlice && endsAtItsLength(f.n):
		return compileRest(f)
	}

	parts := make([]thunk, len(f.parts))

	for i, p := range f.parts {
		parts[i] = p.run
	}

	return func(s *runState, env []Value) Value {
		var vals [maxArity]Value

		for i, part := range parts {
			vals[i] = part(s, env)
		}

		return s.prim(op, vals[0], vals[1], vals[2])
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

		// An integer that is no Small is not 0.
		return true
	}
}
