package fast

// The jets for findB and setB, the radix-4 trie of the checker (boot/types.l2). A node is TNode (binding . (c0 . (c1 . (c2 . c3)))), and the empty trie is TEmpty; TEmpty is tag 0 and TNode tag 1 in the trie's type. A binding is Unbound i (tag 0) or Bound t (tag 1), and the lookup of id 0 gives the node's own binding. A walk goes to child id mod 4 with id / 4, so it ends on every id that is not negative.
//
// A walk that meets anything the body would reject (a value that is not a trie, a negative id) gives up, and the body runs.

var (
	unboundZero Value = &Con{
		Tag: 0,
		Payload: Small(0),
	}
	emptyTrie Value = &Con{
		Tag: 0,
		Payload: NIL,
	}
)

// build4 is the node's children again, as (c0 . (c1 . (c2 . c3))).
func build4(k [4]Value) Value {
	return &Cell{
		Head: k[0],
		Tail: &Cell{
			Head: k[1],
			Tail: &Cell{
				Head: k[2],
				Tail: k[3],
			},
		},
	}
}

// kids4 reads the four children of a node, (c0 . (c1 . (c2 . c3))). It gives up on a shape the body would not read as four.
func kids4(v Value) ([4]Value, bool) {
	var out [4]Value

	cur := v

	for i := range 3 {
		c, ok := cur.(*Cell)
		if !ok {
			return out, false
		}

		out[i] = c.Head
		cur = c.Tail
	}

	out[3] = cur

	return out, true
}

// node reads a trie's node: its binding, and its children. ok is false for a value that is not a TNode.
func node(v Value) (Value, [4]Value, bool) {
	c, ok := v.(*Con)
	if !ok || c.Tag != 1 {
		return nil, {}, false
	}

	p, ok := c.Payload.(*Cell)
	if !ok {
		return nil, {}, false
	}

	k, ok := kids4(p.Tail)
	if !ok {
		return nil, {}, false
	}

	return p.Head, k, true
}

// findBWalk is findB: the binding of id in the trie. The id is a non-negative integer (a negative one would not end, and the body decides that).
func findBWalk(bs Value, id int64) (Value, bool) {
	if id < 0 {
		return nil, false
	}

	for {
		c, ok := bs.(*Con)
		if !ok {
			return nil, false
		}

		switch c.Tag {
		case 0:
			return unboundZero, true
		case 1:
			binding, k, ok := node(bs)
			if !ok {
				return nil, false
			}

			if id == 0 {
				return binding, true
			}

			q := id / 4
			r := id - 4*q
			bs = k[r]
			id = q
		default:
			return nil, false
		}
	}
}

// setBWalk is setB: the trie with id set to b.
func setBWalk(bs Value, id int64, b Value) (Value, bool) {
	c, ok := bs.(*Con)
	if !ok {
		return nil, false
	}

	switch c.Tag {
	case 0:
		fresh := &Con{
			Tag: 1,
			Payload: &Cell{
				Head: unboundZero,
				Tail: build4({emptyTrie, emptyTrie, emptyTrie, emptyTrie}),
			},
		}

		return setBWalk(fresh, id, b)
	case 1:
		binding, k, ok := node(bs)
		if !ok {
			return nil, false
		}

		if id == 0 {
			return &Con{
				Tag: 1,
				Payload: &Cell{
					Head: b,
					Tail: c.Payload.(*Cell).Tail,
				},
			}, true
		}

		q := id / 4
		r := id - 4*q
		child, ok := setBWalk(k[r], q, b)

		if !ok {
			return nil, false
		}

		k[r] = child

		return &Con{
			Tag: 1,
			Payload: &Cell{
				Head: binding,
				Tail: build4(k),
			},
		}, true
	}

	return nil, false
}

func init() {
	// findB: arity 2, the trie and the id.
	register("873affdce7765ba148a94774ab20277d2304aa9768d4aaaf146d4f7cabb3f2f4", func(args []Value) (Value, bool) {
		id, ok := args[1].(Small)
		if !ok {
			return nil, false
		}

		return findBWalk(args[0], int64(id))
	})

	// setB: arity 3, the trie, the id and the binding.
	register("9d8c48d54a9318b0fc5419e9ea9534d8a22280272f03ddf9fd9fad320abafd5c", func(args []Value) (Value, bool) {
		id, ok := args[1].(Small)
		if !ok || id < 0 {
			return nil, false
		}

		return setBWalk(args[0], int64(id), args[2])
	})
}
