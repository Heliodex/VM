package fast

import (
	"math/big"
	"slices"
	"testing"
)

// eqForms is the steps of a body that is = on two literals: the = form and its two literals, one step each. The comparison itself is one primitive, so it adds no steps, whatever its operands.
const eqForms = 3

// = keeps its tag and its arity, so the programs and the format are unchanged.
func TestEqIsTagSix(t *testing.T) {
	if primEq != 6 || primArity[primEq] != 2 {
		t.Fatalf("= is tag %d with arity %d, want tag 6 with arity 2", primEq, primArity[primEq])
	}
}

// eqBody is the body: a = b, both literals.
func eqBody(a, b Value) *Node {
	return {
		Op: OpPrim,
		Tag: primEq,
		Kids: {
			{
				Op: OpLit,
				Lit: a,
			},
			{
				Op: OpLit,
				Lit: b,
			},
		},
	}
}

func TestEqualAtoms(t *testing.T) {
	big1 := norm((&big.Int{}).Lsh(big.NewInt(1), 100))
	big2 := norm((&big.Int{}).Lsh(big.NewInt(1), 100))
	cases := []struct {
		name string
		a, b Value
		want Small
	}{
		{
			name: "integers, equal",
			a: Small(7),
			b: Small(7),
			want: 1,
		},
		{
			name: "integers, different",
			a: Small(7),
			b: Small(8),
			want: 0,
		},
		{
			name: "big integers, equal",
			a: big1,
			b: big2,
			want: 1,
		},
		{
			name: "big and small integer, different",
			a: big1,
			b: Small(1),
			want: 0,
		},
		{
			name: "nil and nil",
			a: NIL,
			b: NIL,
			want: 1,
		},
		{
			name: "integer and nil",
			a: Small(0),
			b: NIL,
			want: 0,
		},
		{
			name: "integer and cell",
			a: Small(0),
			b: &Cell{
				Head: Small(0),
				Tail: NIL,
			},
			want: 0,
		},
		{
			name: "constructors, same tag and payload",
			a: &Con{
				Tag: 3,
				Payload: NIL,
			},
			b: &Con{
				Tag: 3,
				Payload: NIL,
			},
			want: 1,
		},
		{
			name: "constructors, different tag",
			a: &Con{
				Tag: 3,
				Payload: NIL,
			},
			b: &Con{
				Tag: 4,
				Payload: NIL,
			},
			want: 0,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := RunBody(eqBody(c.a, c.b), NIL, 1e6)
			if out.Status != "value" || out.Value != c.want {
				t.Fatalf("got %s %v (%s), want %d", out.Status, out.Value, out.Message, c.want)
			}

			if out.Steps != eqForms {
				t.Fatalf("steps %d, want %d", out.Steps, eqForms)
			}
		})
	}
}

// The comparison stops at the first difference, so a value that would be an error later is not reached.
func TestEqualStopsAtFirstDifference(t *testing.T) {
	a := &Cell{
		Head: Small(1),
		Tail: &Law{
			Arity: 1,
		},
	}
	b := &Cell{
		Head: Small(2),
		Tail: &Law{
			Arity: 1,
		},
	}

	if out := RunBody(eqBody(a, b), NIL, 1e6); out.Status != "value" || out.Value != Small(0) {
		t.Fatalf("got %s %v (%s), want 0", out.Status, out.Value, out.Message)
	}
}

// list builds the list [vals...] of pair cells ending in nil.
func list(vals ...Value) Value {
	var v Value = NIL

	for _, val := range slices.Backward(vals) {
		v = &Cell{
			Head: val,
			Tail: v,
		}
	}

	return v
}

func TestEqualDeep(t *testing.T) {
	cases := []struct {
		name string
		a, b Value
		want Small
	}{
		{
			name: "lists, equal",
			a: list(Small(1), Small(2)),
			b: list(Small(1), Small(2)),
			want: 1,
		},
		{
			name: "lists, differ in the second item",
			a: list(Small(1), Small(2)),
			b: list(Small(1), Small(3)),
			want: 0,
		},
		{
			name: "lists, one a prefix of the other",
			a: list(Small(1)),
			b: list(Small(1), Small(2)),
			want: 0,
		},
		{
			name: "nested pairs, equal",
			a: &Cell{
				Head: list(Small(1)),
				Tail: Small(2),
			},
			b: &Cell{
				Head: list(Small(1)),
				Tail: Small(2),
			},
			want: 1,
		},
		{
			name: "empty list against itself",
			a: NIL,
			b: NIL,
			want: 1,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := RunBody(eqBody(c.a, c.b), NIL, 1e6)
			if out.Status != "value" || out.Value != c.want {
				t.Fatalf("got %s %v (%s), want %d", out.Status, out.Value, out.Message, c.want)
			}

			if out.Steps != eqForms {
				t.Fatalf("steps %d, want %d", out.Steps, eqForms)
			}
		})
	}
}

// Comparing two long lists is one primitive, so it costs what comparing two integers costs. This is the fuel gap the spec records.
func TestEqualLongListCostsOneStep(t *testing.T) {
	vals := make([]Value, 1_000)

	for i := range vals {
		vals[i] = Small(i)
	}

	if out := RunBody(eqBody(list(vals...), list(vals...)), NIL, 1e6); out.Status != "value" || out.Value != Small(1) || out.Steps != eqForms {
		t.Fatalf("got %s %v after %d steps, want value 1 after %d", out.Status, out.Value, out.Steps, eqForms)
	}
}

func TestEqualRefusesFunctions(t *testing.T) {
	law := &Law{
		Arity: 1,
		Body: {
			Op: OpArg,
			Index: 1,
		},
	}
	cases := map[string][2]Value{
		"a law against an integer": {law, Small(1)},
		"a law against a law": {law, law},
		"a law inside a list": {list(Small(1), law), list(Small(1), Small(1))},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if out := RunBody(eqBody(c[0], c[1]), NIL, 1e6); out.Status != "error" || out.Message != "equal of a function" {
				t.Fatalf("got %s (%q), want an error", out.Status, out.Message)
			}
		})
	}
}
