package machine

// A table of definitions, top-level values and the map.
import (
	"maps"
	"math/big"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// Puts and gets against Go's map, with keys on both sides of int64, and the tree stays balanced.
func TestMapAgainstGo(t *testing.T) {
	t.Parallel()

	var (
		m *Map
		olds []*Map
	)

	model := map[int]int{}

	for i := range 5_000 {
		k := rand.IntN(700) - 350
		m = m.Put(Small(k), Small(i))
		model[k] = i

		if i%500 == 0 {
			olds = append(olds, m)
		}
	}

	if m.len() != len(model) {
		t.Fatalf("%d keys, want %d", m.len(), len(model))
	}

	for k := -360; k < 360; k++ {
		v, ok := m.Get(Small(k))
		if w, in := model[k]; ok != in || ok && v != Small(w) {
			t.Fatalf("key %d: %v %v, want %v %v", k, v, ok, w, in)
		}
	}

	var balanced func(m *Map)

	balanced = func(m *Map) {
		if m == nil {
			return
		}

		if d := m.left.depth() - m.right.depth(); d > 1 || d < -1 {
			t.Fatalf("unbalanced by %d", d)
		}

		balanced(m.left)
		balanced(m.right)
	}

	balanced(m)
	// An earlier map is unchanged by later puts.
	if olds[0].len() != 1 {
		t.Fatalf("the first map has %d keys", olds[0].len())
	}

	big := Integer((&big.Int{}).Lsh(big.NewInt(1), 124))
	v, ok := m.Put(big, Small(9)).Get(big)

	if !ok || v != Small(9) {
		t.Fatal("a big key")
	}
}

// Removes and puts against Go's map: every map keeps its keys, in order, and stays balanced; removing an absent key gives the same map.
func TestMapRemoveAgainstGo(t *testing.T) {
	t.Parallel()

	var check func(m *Map) (height, size int)

	check = func(m *Map) (int, int) {
		if m == nil {
			return 0, 0
		}

		lh, ls := check(m.left)
		if rh, rs := check(m.right); lh-rh > 1 || rh-lh > 1 || m.height != 1+max(lh, rh) || m.size != 1+ls+rs {
			t.Fatalf("unbalanced or miscounted: heights %d and %d, %d for %d; sizes %d and %d, %d", lh, rh, m.height, m.size, ls, rs, m.size)
		}

		return m.height, m.size
	}
	keys := func(m *Map) (out []int) {
		m.Each(func(k, _ Value) bool {
			out = append(out, int(k.(Small)))

			return true
		})

		return out
	}

	var m *Map

	model := map[int]bool{}
	r := rand.New(rand.NewPCG(5, 6))

	for i := range 20_000 {
		k := r.IntN(300)
		old, was := m, keys(m)

		// More puts than removes for a while, then the other way, so that the tree grows and empties.
		if r.IntN(10) < 3+4*(i/2_000%2) {
			m = m.remove(Small(k))

			if !model[k] && m != old {
				t.Fatal("removing an absent key made another map", k)
			}

			delete(model, k)
		} else {
			m = m.Put(Small(k), Small(i))
			model[k] = true
		}

		check(m)

		if got, want := keys(m), slices.Sorted(maps.Keys(model)); !slices.Equal(got, want) {
			t.Fatalf("keys %v, not %v", got, want)
		}

		if !slices.Equal(keys(old), was) {
			t.Fatal("the old map changed")
		}
	}

	for k := range 300 {
		m = m.remove(Small(k))

		check(m)
	}

	if m != nil {
		t.Fatal("not empty", m.len())
	}
}

func TestReaderRefuses(t *testing.T) {
	t.Parallel()

	for name, b := range map[string][]byte{
		"a global past the table": {programHeader, 1, 1, byte(OpGlobal), 1, 0},
		"a huge table": {programHeader, 0xff, 0xff, 0xff, 0x7f},
		"an entry of arity 0": {programHeader, 1, 0, byte(OpLocal), 0, 0},
		"an entry past the table": {programHeader, 1, 1, byte(OpLocal), 0, 1},
		"bytes after": {programHeader, 1, 1, byte(OpLocal), 0, 0, 0},
	} {
		if _, err := DecodeProgram(b); err == nil {
			t.Errorf("%s is read", name)
		}
	}
}

func arg(i int) *Node {
	return {
		Op: OpLocal,
		Index: i,
	}
}

func call(f *Node, args ...*Node) *Node {
	return {
		Op: OpCall,
		Kids: append([]*Node{f}, args...),
	}
}

// lit is a constant, and for [] the make that gives it: a constant is an integer or bytes.
func lit(v Value) *Node {
	if v == Nil {
		return {
			Op: OpMake,
		}
	}

	return {
		Op: OpLit,
		Lit: v,
	}
}

func lookupThen(m, k, found, missing *Node) *Node {
	return {
		Op: OpLookup,
		Kids: {m, k, found, missing},
	}
}

// lookup is the value of a key, or [] where the map has none, in a definition of arity 1.
func lookup(m, k *Node) *Node {
	return lookupThen(m, k, arg(1), lit(Nil))
}

func op(tag int, kids ...*Node) *Node {
	return {
		Op: OpPrim,
		Prim: tag,
		Kids: kids,
	}
}

func ref(d *Def) *Node {
	return {
		Op: OpGlobal,
		Def: d,
	}
}

func runTable(t *testing.T, defs []*Def, input Value) Outcome {
	t.Helper()

	for _, d := range defs {
		if d.body == nil {
			d.body = lit(Nil)
		}
	}

	p, err := DecodeProgram(EncodeProgram({
		Defs: defs,
	}))
	if err != nil {
		t.Fatal(err)
	}

	return Run(p, {}, input)
}

func table(arities ...int) (defs []*Def) {
	for i, a := range arities {
		defs = append(defs, NewDef(i, a))
	}

	return
}

func want(t *testing.T, out Outcome, v Value) {
	t.Helper()

	if out.Status != "value" || show(out.Value) != show(v) {
		t.Fatalf("%s %q %v, want %s", out.Status, out.Message, out.Value, show(v))
	}
}

func TestMapPrimitives(t *testing.T) {
	type result struct {
		body *Node
		want Value
	}

	t.Parallel()

	put := func(m *Node, k, v int) *Node {
		return op(primPut, m, lit(Small(k)), lit(Small(v)))
	}
	empty := op(primEmpty)
	ab := put(put(empty, 1, 10), 2, 20)
	ba := put(put(empty, 2, 20), 1, 10)
	d := table(1)

	for name, c := range map[string]result{
		"found": {
			body: lookup(ab, lit(Small(2))),
			want: Small(20),
		},
		"missing": {
			body: lookup(ab, lit(Small(3))),
			want: Nil,
		},
		"replaced": {
			body: lookup(put(ab, 1, 11), lit(Small(1))),
			want: Small(11),
		},
		// The value is in the slot after those there are, which a let and a lookup inside add to.
		"found beside other slots": {
			body: {
				Op: OpLet,
				Kids: {
					lit(Small(7)),
					lookupThen(ab, lit(Small(1)), lookupThen(ab, lit(Small(2)), op(0, arg(1), op(0, arg(2), arg(3))), arg(0)), arg(0)),
				},
			},
			want: Small(37),
		},
		"equal in any order": {
			body: op(primEq, ab, ba),
			want: Small(1),
		},
		"other value": {
			body: op(primEq, ab, put(ba, 1, 11)),
			want: Small(0),
		},
		"other keys": {
			body: op(primEq, ab, put(put(empty, 1, 10), 3, 20)),
			want: Small(0),
		},
		"fewer keys": {
			body: op(primEq, ab, put(empty, 1, 10)),
			want: Small(0),
		},
		"removed": {
			body: op(primEntries, op(primRemove, ab, lit(Small(1)))),
			want: ListOf(BlockOf(Small(2), Small(20))),
		},
		"removed to none": {
			body: op(primEq, op(primRemove, op(primRemove, ab, lit(Small(2))), lit(Small(1))), empty),
			want: Small(1),
		},
		"removed is not found": {
			body: lookup(op(primRemove, ab, lit(Small(2))), lit(Small(2))),
			want: Nil,
		},
		"removing leaves the map as it was": {
			body: {
				Op: OpLet,
				Kids: {
					ab,
					{
						Op: OpLet,
						Kids: {op(primRemove, arg(1), lit(Small(1))), lookupThen(arg(1), lit(Small(1)), arg(3), arg(0))},
					},
				},
			},
			want: Small(10),
		},
		"removing an absent key": {
			body: op(primEq, op(primRemove, ab, lit(Small(3))), ab),
			want: Small(1),
		},
		"removing from none": {
			body: op(primEq, op(primRemove, empty, lit(Small(3))), empty),
			want: Small(1),
		},
		"entries of none": {
			body: op(primEntries, empty),
			want: Nil,
		},
		"entries in key order": {
			body: op(primEntries, ba),
			want: ListOf(BlockOf(Small(1), Small(10)), BlockOf(Small(2), Small(20))),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// A table of its own: the others run at the same time.
			d := table(1)
			d[0].body = c.body

			want(t, runTable(t, d, Nil), c.want)
		})
	}

	for name, body := range map[string]*Node{
		"not a map": lookup(lit(Nil), lit(Small(1))),
		"a function looked up": lookup(empty, ref(d[0])),
		"entries of no map": op(primEntries, lit(Nil)),
		"a map as a key": op(primPut, empty, empty, lit(Nil)),
		"a function as a key": op(primPut, empty, ref(d[0]), lit(Nil)),
		"removing from no map": op(primRemove, lit(Nil), lit(Small(1))),
		"removing a map": op(primRemove, empty, empty),
		"removing a function": op(primRemove, empty, ref(d[0])),
		"a function inside": op(primEq, op(primPut, empty, lit(Small(1)), ref(d[0])), op(primPut, empty, lit(Small(1)), lit(Nil))),
	} {
		// One at a time: they share the table, to which "a function inside" refers.
		t.Run(name, func(t *testing.T) {
			d[0].body = body

			if out := runTable(t, d, Nil); out.Status != "error" {
				t.Fatal(out.Status, out.Message)
			}
		})
	}
}

// Two functions that call each other: whether the input is even.
func TestMutualRecursion(t *testing.T) {
	t.Parallel()

	d := table(1, 1)
	even, odd := d[0], d[1]
	step := func(other *Def, atZero Value) *Node {
		return {
			Op: OpIf,
			Kids: {op(primEq, arg(0), lit(Small(0))), lit(atZero), call(ref(other), op(1, arg(0), lit(Small(1))))},
		}
	}
	even.body = step(odd, Small(1))
	odd.body = step(even, Small(0))

	want(t, runTable(t, d, Small(1_000)), Small(1))
	want(t, runTable(t, d, Small(1_001)), Small(0))
}

func TestTopLevelValue(t *testing.T) {
	t.Parallel()

	d := table(1, 0)
	d[1].body = op(0, lit(Small(40)), lit(Small(2)))
	d[0].body = op(0, ref(d[1]), ref(d[1]))

	want(t, runTable(t, d, Nil), Small(84))

	// The value is computed once: both uses are the very same block.
	d[1].body = op(primPut, op(primEmpty), lit(Small(1)), lit(Small(2)))
	d[0].body = {
		Op: OpMake,
		Kids: {ref(d[1]), ref(d[1])},
	}
	out := runTable(t, d, Nil)

	if c, ok := out.Value.(*Pair); !ok || c[0].(*Map) != c[1].(*Map) {
		t.Fatal("the value is computed again", out.Status, out.Message)
	}
}

func TestTopLevelValueThatDependsOnItself(t *testing.T) {
	t.Parallel()

	d := table(1, 0)
	d[1].body = op(0, ref(d[1]), lit(Small(1)))
	d[0].body = ref(d[1])

	if out := runTable(t, d, Nil); out.Status != "error" || !strings.Contains(out.Message, "depends on itself") {
		t.Fatal(out.Status, out.Message)
	}

	// Unused, it is never computed.
	d[0].body = arg(0)

	want(t, runTable(t, d, Small(7)), Small(7))
}
