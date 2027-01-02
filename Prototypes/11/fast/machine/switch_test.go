package machine

import (
	"slices"
	"strings"
	"testing"
)

// switchOn is a switch of a subject on cases, given in any order, with a default.
func switchOn(subject *Node, labels []int, bodies []*Node, other *Node) *Node {
	order := make([]int, len(labels))

	for i := range order {
		order[i] = i
	}

	slices.SortFunc(order, func(a, b int) int {
		return labels[a] - labels[b]
	})

	n := &Node{
		Op: OpSwitch,
		Kids: {subject},
	}

	for _, i := range order {
		n.Labels = append(n.Labels, labels[i])
		n.Kids = append(n.Kids, bodies[i])
	}

	n.Kids = append(n.Kids, other)

	return n
}

// The example of SPEC.md section 6, a fall through two switches, and what is no program.
func TestSwitch(t *testing.T) {
	t.Parallel()

	field := func(i int) *Node {
		return {
			Op: OpField,
			Index: i,
			Kids: {arg(0)},
		}
	}
	fall := func() *Node {
		return {
			Op: OpFall,
		}
	}
	// A new tree each time: what a fall leads to is written into it.
	spec := func() *Node {
		return switchOn(field(0), {1, 0}, {
			op(0, field(1), field(2)),
			{
				Op: OpIf,
				Kids: {op(primLt, field(1), lit(Small(10))), field(1), fall()},
			},
		}, lit(Small(-1)))
	}
	list := func(items ...Value) Value {
		return BlockOf(items...)
	}
	run := func(body *Node, in Value) Outcome {
		d := table(1)
		d[0].body = body

		return runTable(t, d, in)
	}

	for _, c := range []struct {
		in, want Value
	}{
		{
			in: list(Small(0), Small(5)),
			want: Small(5),
		},
		{
			in: list(Small(0), Small(12)),
			want: Small(-1),
		},
		{
			in: list(Small(1), Small(2), Small(3)),
			want: Small(5),
		},
		{
			in: list(Small(2)),
			want: Small(-1),
		},
		{
			in: list(Nil, Small(1)),
			want: nil,
		},
		{
			in: list(Small(1 << 40)),
			want: Small(-1),
		},
		{
			in: list(Small(-3)),
			want: Small(-1),
		},
	} {
		if o := run(spec(), c.in); c.want == nil && o.Status != "error" || c.want != nil && o.Value != c.want {
			t.Errorf("%s: %s %v %s, not %v", show(c.in), o.Status, o.Value, o.Message, c.want)
		}
	}

	// A fall from either side of a lookup, where what it found is gone from the frame.
	for _, key := range []int{1, 2} {
		looks := switchOn(field(0), {0}, {lookupThen(op(primPut, op(primEmpty), lit(Small(1)), lit(Small(5))), field(1), fall(), fall())}, arg(0))
		in := list(Small(0), Small(key))

		if o := run(looks, in); o.Status != "value" || show(o.Value) != show(in) {
			t.Error(key, o.Status, o.Message, o.Value)
		}
	}

	// The inner default falls too, so a fall in the inner case leaves both switches, and the slot added between them.
	nested := switchOn(field(0), {0}, {
		{
			Op: OpLet,
			Kids: {lit(Small(7)), switchOn(field(1), {0}, {fall()}, fall())},
		},
	}, arg(0))

	for _, in := range []Value{list(Small(0), Small(0)), list(Small(0), Small(1))} {
		if o := run(nested, in); o.Status != "value" || show(o.Value) != show(in) {
			t.Error(o.Status, o.Message, o.Value)
		}
	}

	for want, body := range map[string]*Node{
		"not at a fall point": fall(),
		"increasing order": switchOn(arg(0), {1, 1}, {arg(0), arg(0)}, arg(0)),
		"at a fall point": switchOn(fall(), nil, nil, arg(0)),
	} {
		if err := NewDef(0, 1).SetBody(body); err == nil || !strings.Contains(err.Error(), want) {
			t.Error(want, err)
		}
	}
}
