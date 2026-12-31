package fast

// The parts of the machine that Prototype 8 did not have: a table of definitions, top-level values and the map.
import (
	"bytes"
	"math/rand/v2"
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

	if m.Len() != len(model) {
		t.Fatalf("%d keys, want %d", m.Len(), len(model))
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
	if olds[0].Len() != 1 {
		t.Fatalf("the first map has %d keys", olds[0].Len())
	}

	big := mul(Small(1<<62), Small(1<<62))
	v, ok := m.Put(big, Small(9)).Get(big)

	if !ok || v != Small(9) {
		t.Fatal("a big key")
	}
}

func TestMapBytes(t *testing.T) {
	t.Parallel()

	var m *Map

	for _, k := range []int{3, -1, 2} {
		m = m.Put(Small(k), &Cell{
			Head: Small(k),
			Tail: (*Map)(nil),
		})
	}

	b, err := EncodeValue(m)
	if err != nil {
		t.Fatal(err)
	}

	back, err := DecodeValue(b)
	if err != nil {
		t.Fatal(err)
	}

	again, err := EncodeValue(back)
	if err != nil || !bytes.Equal(b, again) {
		t.Fatalf("%x then %x %v", b, again, err)
	}
}

func TestReaderRefuses(t *testing.T) {
	t.Parallel()

	for name, b := range map[string][]byte{
		"a function value": {1, 5},
		"a key that is a map": {1, vMap, 1, vMap, 0, vNil},
		"a key twice": {1, vMap, 2, vPos, 1, vNil, vPos, 1, vNil},
		"keys out of order": {1, vMap, 2, vPos, 2, vNil, vPos, 1, vNil},
	} {
		if _, err := DecodeValue(b); err == nil {
			t.Errorf("%s is read", name)
		}
	}

	for name, b := range map[string][]byte{
		"a global past the table": {2, 1, 1, fGlobal, 1, 0},
		"a huge table": {2, 0xff, 0xff, 0xff, 0x7f},
		"an entry of arity 0": {2, 1, 0, fArg, 0, 0},
		"an entry past the table": {2, 1, 1, fArg, 0, 1},
		"bytes after": {2, 1, 1, fArg, 0, 0, 0},
	} {
		if _, err := DecodeProgram(b); err == nil {
			t.Errorf("%s is read", name)
		}
	}
}

func arg(i int) *Node {
	return {
		Op: OpArg,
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
	if v == NIL {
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
	return lookupThen(m, k, arg(1), lit(NIL))
}

func op(tag int, kids ...*Node) *Node {
	return {
		Op: OpPrim,
		Tag: tag,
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

	b, err := EncodeProgram({
		Defs: defs,
	})
	if err != nil {
		t.Fatal(err)
	}

	p, err := DecodeProgram(b)
	if err != nil {
		t.Fatal(err)
	}

	return Run(p, input)
}

func table(arities ...int) (defs []*Def) {
	for i, a := range arities {
		defs = append(defs, NewDef(i, a, nil))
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
			want: NIL,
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
		"entries of none": {
			body: op(primEntries, empty),
			want: NIL,
		},
		"entries in key order": {
			body: op(primEntries, ba),
			want: pipeList({record(Small(1), Small(10)), record(Small(2), Small(20))}),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// A table of its own: the others run at the same time.
			d := table(1)
			d[0].Body = c.body

			want(t, runTable(t, d, NIL), c.want)
		})
	}

	for name, body := range map[string]*Node{
		"not a map": lookup(lit(NIL), lit(Small(1))),
		"a function looked up": lookup(empty, ref(d[0])),
		"entries of no map": op(primEntries, lit(NIL)),
		"a map as a key": op(primPut, empty, empty, lit(NIL)),
		"a function as a key": op(primPut, empty, ref(d[0]), lit(NIL)),
		"a function inside": op(primEq, op(primPut, empty, lit(Small(1)), ref(d[0])), op(primPut, empty, lit(Small(1)), lit(NIL))),
	} {
		// One at a time: they share the table, to which "a function inside" refers.
		t.Run(name, func(t *testing.T) {
			d[0].Body = body

			if out := runTable(t, d, NIL); out.Status != "error" {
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
	even.Body = step(odd, Small(1))
	odd.Body = step(even, Small(0))

	want(t, runTable(t, d, Small(1_000)), Small(1))
	want(t, runTable(t, d, Small(1_001)), Small(0))
}

func TestTopLevelValue(t *testing.T) {
	t.Parallel()

	d := table(1, 0)
	d[1].Body = op(0, lit(Small(40)), lit(Small(2)))
	d[0].Body = op(0, ref(d[1]), ref(d[1]))

	want(t, runTable(t, d, NIL), Small(84))

	// The value is computed once: both uses are the very same block.
	d[1].Body = op(primPut, op(primEmpty), lit(Small(1)), lit(Small(2)))
	d[0].Body = {
		Op: OpMake,
		Kids: {ref(d[1]), ref(d[1])},
	}
	out := runTable(t, d, NIL)

	if c, ok := out.Value.(*Cell); !ok || c.Head.(*Map) != c.Tail.(*Map) {
		t.Fatal("the value is computed again", out.Status, out.Message)
	}
}

func TestTopLevelValueThatDependsOnItself(t *testing.T) {
	t.Parallel()

	d := table(1, 0)
	d[1].Body = op(0, ref(d[1]), lit(Small(1)))
	d[0].Body = ref(d[1])

	if out := runTable(t, d, NIL); out.Status != "error" || !strings.Contains(out.Message, "depends on itself") {
		t.Fatal(out.Status, out.Message)
	}

	// Unused, it is never computed.
	d[0].Body = arg(0)

	want(t, runTable(t, d, Small(7)), Small(7))
}
