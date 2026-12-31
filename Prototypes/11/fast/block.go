package fast

// Block is a block of one item, or of three or more. A block of none is NIL and a block of two is a *Cell, so that lists take no more memory than they need; a program cannot tell.
type Block struct {
	Fields []Value
}

// newBlock is a block of n items, for the caller to write. A small one is one allocation, its items beside it.
func newBlock(n int) *Block {
	switch n {
	case 1:
		b := &struct {
			Block
			a [1]Value
		}{}
		b.Fields = b.a[:]

		return &b.Block
	case 3:
		b := &struct {
			Block
			a [3]Value
		}{}
		b.Fields = b.a[:]

		return &b.Block
	case 4:
		b := &struct {
			Block
			a [4]Value
		}{}
		b.Fields = b.a[:]

		return &b.Block
	}

	return &Block{
		Fields: make([]Value, n),
	}
}

// block is the block of the items, which it does not keep.
func block(items []Value) Value {
	switch len(items) {
	case 0:
		return NIL
	case 2:
		return &Cell{
			Head: items[0],
			Tail: items[1],
		}
	}

	b := newBlock(len(items))

	copy(b.Fields, items)

	return b
}

// width is how many items a block has, and false for a value that is no block.
func width(v Value) (int, bool) {
	switch x := v.(type) {
	case *Cell:
		return 2, true
	case *Block:
		return len(x.Fields), true
	case NilT:
		return 0, true
	}

	return 0, false
}

// item is item i of a block, and false when it has none.
func item(v Value, i int) (Value, bool) {
	switch x := v.(type) {
	case *Cell:
		switch i {
		case 0:
			return x.Head, true
		case 1:
			return x.Tail, true
		}
	case *Block:
		if i < len(x.Fields) {
			return x.Fields[i], true
		}
	}

	return nil, false
}
