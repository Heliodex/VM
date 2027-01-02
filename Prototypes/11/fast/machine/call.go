package machine

// Calls (../../SPEC.md section 4). What a call of a named function does is known when the program is loaded, and the commonest have functions of their own: with all its arguments, of which the first few are written without a loop, and with too few, which is how a lambda is made.

// The most arguments a tail call holds on Go's stack while it has them.
const maxHeld = 8

func compileCall(f *form) thunk {
	callee := f.parts[0]
	args := make([]thunk, len(f.parts)-1)

	for i, p := range f.parts[1:] {
		args[i] = p.run
	}

	// A function that is named is known now, and so is whether it is given all it takes, or too little for a call, which is how a lambda is made.
	if def := callee.n.Def; callee.n.Op == OpGlobal && def.Arity > 0 {
		switch {
		case len(args) < def.Arity:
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
		have := make([]Value, len(args))

		for i, arg := range args {
			have[i] = arg(s, env)
		}

		return &Fn{
			Def: def,
			Args: have,
		}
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

		if len(args) <= maxHeld {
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

