package fast

import (
	"slices"

	"proto11/fast/machine"
)

type (
	// linkWork is a form that is still to be read, and where its node goes.
	linkWork struct {
		v machine.Value
		dst **machine.Node
	}

	linker struct {
		defs []*machine.Def
	}
)

// The linker: the lift stage gives a program as (export . (count . definitions)) (../l3/compiler/lift.l3), and link makes the table the machine runs of it, whose entry applies the definition numbered export to the input.

// The constructors of lift.l3's type Form, by tag.
const (
	fmLit = iota
	fmArg
	fmGlobal
	fmCall
	fmIf
	fmLet
	fmPrim
	fmMake
	fmField
	fmSwitch
	fmFall
	fmBytes
	fmLookup
)

func (l *linker) def(i int) *machine.Def {
	if i >= len(l.defs) {
		shapef("definition %d does not exist", i)
	}

	return l.defs[i]
}

// switchNode is a switch of (subject, cases, default), and its parts. The cases are kept in the order of their labels.
func switchNode(p []machine.Value) (*machine.Node, []machine.Value) {
	var cases [][]machine.Value

	for _, c := range listOf(p[1]) {
		cases = append(cases, fieldsOf(c, 2))
	}

	slices.SortStableFunc(cases, func(a, b []machine.Value) int {
		return numberOf(a[0]) - numberOf(b[0])
	})

	n := &machine.Node{
		Op: machine.OpSwitch,
	}
	parts := []machine.Value{p[0]}

	for _, c := range cases {
		n.Labels = append(n.Labels, numberOf(c[0]))
		parts = append(parts, c[1])
	}

	return n, append(parts, p[2])
}

// node is the node of a form, and the forms of its parts, which are still to be read into its Kids.
func (l *linker) node(v machine.Value) (*machine.Node, []machine.Value) {
	tag, ok := tagOf(v)
	if !ok {
		shapef("a form is %T", v)
	}

	switch tag {
	case fmLit:
		return {
			Op: machine.OpLit,
			Lit: valuesOf(v, 1)[0],
		}, nil
	case fmArg:
		return {
			Op: machine.OpLocal,
			Index: numberOf(valuesOf(v, 1)[0]),
		}, nil
	case fmGlobal:
		return {
			Op: machine.OpGlobal,
			Def: l.def(numberOf(valuesOf(v, 1)[0])),
		}, nil
	case fmCall:
		p := valuesOf(v, 2)

		return {
			Op: machine.OpCall,
		}, append([]machine.Value{p[0]}, listOf(p[1])...)
	case fmIf:
		return {
			Op: machine.OpIf,
		}, valuesOf(v, 3)
	case fmLet:
		return {
			Op: machine.OpLet,
		}, valuesOf(v, 2)
	case fmPrim:
		p := valuesOf(v, 2)

		return {
			Op: machine.OpPrim,
			Prim: numberOf(p[0]),
		}, listOf(p[1])
	case fmMake:
		return {
			Op: machine.OpMake,
		}, listOf(valuesOf(v, 1)[0])
	case fmField:
		p := valuesOf(v, 2)

		return {
			Op: machine.OpField,
			Index: numberOf(p[0]),
		}, p[1:]
	case fmSwitch:
		return switchNode(valuesOf(v, 3))
	case fmFall:
		return {
			Op: machine.OpFall,
		}, nil
	case fmBytes:
		return {
			Op: machine.OpLit,
			Lit: machine.Bytes(textOf(valuesOf(v, 1)[0])),
		}, nil
	case fmLookup:
		return {
			Op: machine.OpLookup,
		}, valuesOf(v, 4)
	}

	shapef("a form has tag %d", tag)

	return nil, nil
}

// form reads a form. What is left to read is kept in a slice, not on Go's stack, so a form of any depth can be read.
func (l *linker) form(root machine.Value) (out *machine.Node) {
	todo := []linkWork{
		{
			v: root,
			dst: &out,
		},
	}

	for len(todo) > 0 {
		w := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		n, parts := l.node(w.v)
		*w.dst = n

		if parts == nil {
			continue
		}

		n.Kids = make([]*machine.Node, len(parts))

		// Pushed from the last, so that the first mistake is the one reported.
		for i := len(parts) - 1; i >= 0; i-- {
			todo = append(todo, {
				v: parts[i],
				dst: &n.Kids[i],
			})
		}
	}

	return out
}

// link gives the program of the lift stage's output, and the line of each of its definitions, as the output has them: a file's number times lineFiles, and the line.
func link(v machine.Value) (p *machine.Program, lines []int, err error) {
	defer recoverShape(&err)

	top := fieldsOf(v, 3)
	defs := listOf(top[2])

	if count := numberOf(top[1]); count != len(defs) {
		shapef("%d definitions are %d", count, len(defs))
	}

	l := &linker{
		defs: make([]*machine.Def, len(defs)),
	}
	bodies := make([]machine.Value, len(defs))
	lines = make([]int, len(defs)+1)

	for _, d := range defs {
		// (number, arity, line, body)
		f := fieldsOf(d, 4)
		i := numberOf(f[0])

		if i >= len(defs) || l.defs[i] != nil {
			shapef("definition %d is past the table, or twice in it", i)
		}

		l.defs[i] = machine.NewDef(i, numberOf(f[1]))
		lines[i], bodies[i] = numberOf(f[2]), f[3]
	}

	for i, d := range l.defs {
		if err := d.SetBody(l.form(bodies[i])); err != nil {
			return nil, nil, err
		}
	}

	entry := machine.NewDef(len(l.defs), 1)

	if err := entry.SetBody({
		Op: machine.OpCall,
		Kids: {
			{
				Op: machine.OpGlobal,
				Def: l.def(numberOf(top[0])),
			},
			{
				Op: machine.OpLocal,
			},
		},
	}); err != nil {
		return nil, nil, err
	}

	return {
		Defs: append(l.defs, entry),
		Entry: entry.Index,
	}, lines, nil
}
