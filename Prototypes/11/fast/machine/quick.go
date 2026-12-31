package machine

import (
	"fmt"
	"slices"
)

// What the forms do: the parts that run (eval.go) shares, and quick, which evaluates a simple node by Go's recursion. That is faster, and is bounded by the node's height.

// quick gives the value of a simple node.
func (s *runState) quick(node *Node, env []Value) Value {
	switch node.Op {
	case OpLit:
		return node.Lit
	case OpLocal:
		return env[node.Index]
	case OpGlobal:
		// Only a function is simple: there is nothing to compute.
		return node.Def.fn
	case OpPrim:
		return s.primOn(node, env)
	case OpMake:
		if node.Lit != nil {
			return node.Lit
		}

		switch len(node.Kids) {
		case 2:
			return &Pair{s.quick(node.Kids[0], env), s.quick(node.Kids[1], env)}
		}

		b := newBlock(len(node.Kids))

		for i, kid := range node.Kids {
			b.Items[i] = s.quick(kid, env)
		}

		return b
	case OpField:
		// Most fields are read from a slot.
		var of Value

		if kid := node.Kids[0]; kid.Op == OpLocal {
			of = env[kid.Index]
		} else {
			of = s.quick(kid, env)
		}

		return s.field(of, node.Index)
	case OpIf:
		if s.test(s.quick(node.Kids[0], env)) {
			return s.quick(node.Kids[1], env)
		}

		return s.quick(node.Kids[2], env)
	case OpSwitch:
		return s.quick(s.choose(node, s.quick(node.Kids[0], env)), env)
	case OpLet:
		v := s.quick(node.Kids[0], env)

		return s.quick(node.Kids[1], append(env, v))
	case OpLookup:
		m := s.quick(node.Kids[0], env)

		if v, ok := s.lookup(m, s.quick(node.Kids[1], env)); ok {
			return s.quick(node.Kids[2], append(env, v))
		}

		return s.quick(node.Kids[3], env)
	}

	panic("machine: a form that is not simple")
}

// primOn evaluates a simple primitive.
func (s *runState) primOn(node *Node, env []Value) Value {
	// A primitive does not keep the slice of its arguments, so they are held on Go's stack.
	var vals [maxArity]Value

	for i, kid := range node.Kids {
		// Most arguments are read here without a call.
		switch kid.Op {
		case OpLit:
			vals[i] = kid.Lit
		case OpLocal:
			vals[i] = env[kid.Index]
		default:
			vals[i] = s.quick(kid, env)
		}
	}

	res, msg := prim(node.Prim, vals[:len(node.Kids)])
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
