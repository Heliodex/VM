package machine

// Map is an immutable map from keys (order.go) to values: an AVL tree ordered by key. A nil *Map is the empty map. Put shares every subtree it does not change.
type Map struct {
	key, val Value
	left, right *Map
	height, size int
}

// Each visits the keys in increasing order, until f gives false.
func (m *Map) Each(f func(key, val Value) bool) bool {
	return m == nil || m.left.Each(f) && f(m.key, m.val) && m.right.Each(f)
}

// Get gives the value of the key.
func (m *Map) Get(key Value) (Value, bool) {
	for m != nil {
		switch c, _ := order(key, m.key); {
		case c < 0:
			m = m.left
		case c > 0:
			m = m.right
		default:
			return m.val, true
		}
	}

	return nil, false
}

// Len is the number of keys.
func (m *Map) Len() int {
	if m == nil {
		return 0
	}

	return m.size
}

func (m *Map) depth() int {
	if m == nil {
		return 0
	}

	return m.height
}

// entries is the list of the blocks [key, value] in increasing order of the keys, followed by rest. It recurses only as deep as the tree.
func (m *Map) entries(rest Value) Value {
	if m == nil {
		return rest
	}

	return m.left.entries(&Pair{&Pair{m.key, m.val}, m.right.entries(rest)})
}

func node(key, val Value, left, right *Map) *Map {
	return {
		key: key,
		val: val,
		left: left,
		right: right,
		height: 1 + max(left.depth(), right.depth()),
		size: 1 + left.Len() + right.Len(),
	}
}

// balance is node, rotating when one side is two deeper than the other.
func balance(key, val Value, left, right *Map) *Map {
	switch {
	case left.depth() > right.depth()+1:
		if left.left.depth() >= left.right.depth() {
			return node(left.key, left.val, left.left, node(key, val, left.right, right))
		}

		m := left.right

		return node(m.key, m.val, node(left.key, left.val, left.left, m.left), node(key, val, m.right, right))
	case right.depth() > left.depth()+1:
		if right.right.depth() >= right.left.depth() {
			return node(right.key, right.val, node(key, val, left, right.left), right.right)
		}

		m := right.left

		return node(m.key, m.val, node(key, val, left, m.left), node(right.key, right.val, m.right, right.right))
	}

	return node(key, val, left, right)
}

// Put gives the map with the key set to val. m itself is unchanged. The key must be one (order.go).
func (m *Map) Put(key, val Value) *Map {
	if m == nil {
		return node(key, val, nil, nil)
	}

	switch c, _ := order(key, m.key); {
	case c < 0:
		return balance(m.key, m.val, m.left.Put(key, val), m.right)
	case c > 0:
		return balance(m.key, m.val, m.left, m.right.Put(key, val))
	}

	return node(key, val, m.left, m.right)
}

// Remove gives the map without the key, which is m itself when m has no such key. m is unchanged. The key must be one (order.go).
func (m *Map) Remove(key Value) *Map {
	if m == nil {
		return nil
	}

	switch c, _ := order(key, m.key); {
	case c < 0:
		if left := m.left.Remove(key); left != m.left {
			return balance(m.key, m.val, left, m.right)
		}

		return m
	case c > 0:
		if right := m.right.Remove(key); right != m.right {
			return balance(m.key, m.val, m.left, right)
		}

		return m
	}

	if m.left == nil {
		return m.right
	}

	if m.right == nil {
		return m.left
	}

	// The least key after it takes its place.
	next, right := m.right.removeLeast()

	return balance(next.key, next.val, m.left, right)
}

// removeLeast gives the node of the least key of a map that is not empty, and the map without it.
func (m *Map) removeLeast() (least, rest *Map) {
	if m.left == nil {
		return m, m.right
	}

	least, left := m.left.removeLeast()

	return least, balance(m.key, m.val, left, m.right)
}
