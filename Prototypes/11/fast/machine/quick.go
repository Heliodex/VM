package machine

import (
	"fmt"
	"slices"
)

// What the forms do: the parts that run (eval.go) shares, and the simple nodes, each made once, when the program is loaded, into a Go function that evaluates it. Their recursion is Go's, which is faster than the machine's own stack, and is bounded by the node's height.
//
// A few shapes that are common in any program have functions of their own: an argument read from a slot or written as a constant, the first two items of a block of two, integers that stay in an int64, and a comparison that is only tested.

type (
	// thunk gives the value of a simple node in a frame.
	thunk func(s *runState, env []Value) Value

	// predicate is a thunk of a condition, which makes no value.
	predicate func(s *runState, env []Value) bool
)

// compile is the function of a simple node, whose parts have theirs already.
func compile(n *Node) thunk {
	switch n.Op {
	case OpLit:
		return constantly(n.Lit)
	case OpLocal:
		return local(n.Index)
	case OpGlobal:
		// Only a function is simple: there is nothing to compute.
		return constantly(n.Def.fn)
	case OpMake:
		return compileMake(n)
	case OpField:
		return compileField(n)
	case OpPrim:
		return compilePrim(n)
	case OpIf:
		cond, then, other := condition(n.Kids[0]), n.Kids[1].eval, n.Kids[2].eval

		return func(s *runState, env []Value) Value {
			if cond(s, env) {
				return then(s, env)
			}

			return other(s, env)
		}
	case OpSwitch:
		subject := n.Kids[0].eval

		return func(s *runState, env []Value) Value {
			return s.choose(n, subject(s, env)).eval(s, env)
		}
	case OpLet:
		bound, body := n.Kids[0].eval, n.Kids[1].eval

		return func(s *runState, env []Value) Value {
			v := bound(s, env)

			return body(s, append(env, v))
		}
	case OpLookup:
		table, key, found, missing := n.Kids[0].eval, n.Kids[1].eval, n.Kids[2].eval, n.Kids[3].eval

		return func(s *runState, env []Value) Value {
			m := table(s, env)

			if v, ok := s.lookup(m, key(s, env)); ok {
				return found(s, append(env, v))
			}

			return missing(s, env)
		}
	}

	panic("machine: a form that is not simple")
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

func compileMake(n *Node) thunk {
	if n.Lit != nil {
		return constantly(n.Lit)
	}

	if len(n.Kids) == 2 {
		first, second := n.Kids[0].eval, n.Kids[1].eval

		return func(s *runState, env []Value) Value {
			a := first(s, env)

			return &Pair{a, second(s, env)}
		}
	}

	parts := make([]thunk, len(n.Kids))

	for i, kid := range n.Kids {
		parts[i] = kid.eval
	}

	return func(s *runState, env []Value) Value {
		b := newBlock(len(parts))

		for i, part := range parts {
			b.Items[i] = part(s, env)
		}

		return b
	}
}

func compileField(n *Node) thunk {
	i, of := n.Index, n.Kids[0]

	// Most fields are the head or the tail of a list, or the parts of a pair, read from a slot.
	if of.Op == OpLocal && i < 2 {
		slot := of.Index

		return func(s *runState, env []Value) Value {
			v := env[slot]

			if p, ok := v.(*Pair); ok {
				return p[i&1]
			}

			return s.field(v, i)
		}
	}

	from := of.eval

	return func(s *runState, env []Value) Value {
		return s.field(from(s, env), i)
	}
}

func compilePrim(n *Node) thunk {
	op := n.Prim

	switch len(n.Kids) {
	case 0:
		return func(s *runState, env []Value) Value {
			return s.apply(op, nil)
		}
	case 1:
		first := n.Kids[0].eval

		return func(s *runState, env []Value) Value {
			// A primitive does not keep the slice of its arguments, so they are held on Go's stack.
			vals := [1]Value{first(s, env)}

			return s.apply(op, vals[:])
		}
	case 2:
		switch op {
		case primEq, primLt:
			holds := comparison(n)

			return func(s *runState, env []Value) Value {
				return Bool(holds(s, env))
			}
		case primAdd, primSub:
			return compileSum(n)
		}

		first, second := n.Kids[0].eval, n.Kids[1].eval

		return func(s *runState, env []Value) Value {
			a := first(s, env)
			vals := [2]Value{a, second(s, env)}

			return s.apply(op, vals[:])
		}
	}

	if op == primSlice && endsAtItsLength(n) {
		return compileRest(n)
	}

	first, second, third := n.Kids[0].eval, n.Kids[1].eval, n.Kids[2].eval

	return func(s *runState, env []Value) Value {
		a := first(s, env)
		b := second(s, env)
		vals := [3]Value{a, b, third(s, env)}

		return s.apply(op, vals[:])
	}
}

// compileSum is add or sub, which are done here while the integers and the result fit in an int64.
func compileSum(n *Node) thunk {
	op := n.Prim
	first, second := n.Kids[0].eval, n.Kids[1].eval

	return func(s *runState, env []Value) Value {
		a := first(s, env)
		b := second(s, env)

		if x, ok := a.(Small); ok {
			if y, ok := b.(Small); ok {
				if op == primAdd {
					if r := x + y; y >= 0 && r >= x || y < 0 && r < x {
						return r
					}
				} else if r := x - y; y >= 0 && r <= x || y < 0 && r > x {
					return r
				}
			}
		}

		vals := [2]Value{a, b}

		return s.apply(op, vals[:])
	}
}

// endsAtItsLength is whether a slice is of the bytes in a slot, up to their own length.
func endsAtItsLength(n *Node) bool {
	of, end := n.Kids[0], n.Kids[2]

	return of.Op == OpLocal && end.Op == OpPrim && end.Prim == primLength && end.Kids[0].Op == OpLocal && end.Kids[0].Index == of.Index
}

// compileRest is the slice of all the bytes from a position on. The length is not made into a value on the way, which would take an allocation for each.
func compileRest(n *Node) thunk {
	slot, from := n.Kids[0].Index, n.Kids[1].eval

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
		vals := [3]Value{of, i, s.apply(primLength, length[:])}

		return s.apply(primSlice, vals[:])
	}
}

// comparison is the function of an eq or an lt as a condition.
func comparison(n *Node) predicate {
	op := n.Prim
	first, other := n.Kids[0].eval, n.Kids[1]
	second := other.eval

	// rest is every case that is not one of the short ones.
	rest := func(s *runState, a, b Value) bool {
		vals := [2]Value{a, b}

		return s.apply(op, vals[:]) != Small(0)
	}

	// Most comparisons are of two integers, such as a character against a literal.
	if x, ok := other.Lit.(Small); ok && other.Op == OpLit {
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
	if op == primEq && other.Lit == Nil {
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
func condition(n *Node) predicate {
	if n.Op == OpPrim && (n.Prim == primEq || n.Prim == primLt) {
		return comparison(n)
	}

	value := n.eval

	return func(s *runState, env []Value) bool {
		return s.test(value(s, env))
	}
}

// apply applies a primitive, and ends the run when it is an error.
func (s *runState) apply(op int, vals []Value) Value {
	res, msg := prim(op, vals)
	if msg != "" {
		s.fail(msg)
	}

	return res
}

// test is whether the condition of an if holds.
func (s *runState) test(v Value) bool {
	if x, ok := v.(Small); ok {
		return x != 0
	}

	if !isInt(v) {
		s.fail("if needs an integer condition")
	}

	return sign(v) != 0
}

// choose is the case of a switch for the subject's value, or its default.
func (s *runState) choose(node *Node, v Value) *Node {
	other := node.Kids[len(node.Kids)-1]
	x, ok := v.(Small)

	if !ok {
		if !isInt(v) {
			s.fail("switch needs an integer")
		}

		return other
	}

	if node.table != nil {
		if x >= 0 && x < Small(len(node.table)) && node.table[x] != nil {
			return node.table[x]
		}
	} else if i, found := slices.BinarySearch(node.Labels, int(x)); found {
		return node.Kids[i+1]
	}

	return other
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
