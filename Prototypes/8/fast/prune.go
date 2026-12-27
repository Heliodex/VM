package fast

// The jet for prune (boot/types.l2): the chase of a type variable through the bindings of the checker's trie. A constructor (tag 1) is returned. A variable (tag 0) is looked up, and if it is bound the chase goes on with what it is bound to.

// maxPrune is the most bindings the jet follows. A trie can bind a variable to itself, and the body would then run until it is out of fuel, so past this the jet gives up and the body runs.
const maxPrune = 1 << 16

func pruneWalk(bs, t Value) (Value, bool) {
	for range maxPrune {
		c, ok := t.(*Con)
		if !ok {
			return nil, false
		}

		if c.Tag == 1 {
			return t, true
		}

		id, ok := c.Payload.(Small)
		if c.Tag != 0 || !ok || id < 0 {
			return nil, false
		}

		bind, ok := findBWalk(bs, int64(id))
		if !ok {
			return nil, false
		}

		b, ok := bind.(*Con)
		if !ok {
			return nil, false
		}

		switch b.Tag {
		case 0:
			return t, true
		case 1:
			t = b.Payload
		default:
			return nil, false
		}
	}

	return nil, false
}

func init() {
	// prune: arity 2, the trie and the type.
	register("584760e6947018adf101e6fd7d9052ece11e7e74c74cc222ceb6e5c624695835", func(args []Value) (Value, bool) {
		return pruneWalk(args[0], args[1])
	})
}
