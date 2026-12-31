package fast

import "fmt"

type (
	// linkWork is a form of a module that is still to be read, and where its node goes.
	linkWork struct {
		v Value
		dst **Node
	}

	// Modules and the linker (../../10/DESIGN.md). A module is one file's definitions, as the lift stage gives them (../l3/compiler/lift.l3), and Link makes the table the machine runs.

	// Module is a compiled program: its definitions, and the number of the one that is its value.
	Module struct {
		Export int
		defs []moduleDef
	}

	moduleDef struct {
		arity, line int
		body Value
	}

	linker struct {
		defs []*Def
	}

	badModule struct {
		msg string
	}
)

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

func badf(format string, args ...any) {
	panic(badModule{
		msg: fmt.Sprintf(format, args...),
	})
}

func callOf(f *Node, args ...*Node) *Node {
	return {
		Op: OpCall,
		Kids: append([]*Node{f}, args...),
	}
}

func (l *linker) global(i int) *Node {
	if i >= len(l.defs) {
		badf("definition %d does not exist", i)
	}

	return {
		Op: OpGlobal,
		Def: l.defs[i],
	}
}

// listOfFields is the items of a list of a module's, which must be one.
func listOfFields(list Value) (out []Value) {
	for ; list != NIL; list = fieldsOf(list, 2)[1] {
		out = append(out, fieldsOf(list, 2)[0])
	}

	return out
}

func numberOf(v Value) int {
	s, ok := v.(Small)
	if !ok || s < 0 {
		// Not the value itself: it may be of any depth.
		badf("a module has a %T where a number belongs", v)
	}

	return int(s)
}

// ModuleOf reads the lift stage's output, (export . (count . definitions)).
func ModuleOf(v Value) (m *Module, err error) {
	defer func() {
		if p := recover(); p != nil {
			bad, ok := p.(badModule)
			if !ok {
				panic(p)
			}

			err = fmt.Errorf("%s", bad.msg)
		}
	}()

	top := fieldsOf(v, 3)
	m = {
		Export: numberOf(top[0]),
		defs: make([]moduleDef, numberOf(top[1])),
	}

	for list := top[2]; list != NIL; list = fieldsOf(list, 2)[1] {
		d := fieldsOf(fieldsOf(list, 2)[0], 4)
		i := numberOf(d[0])

		if i >= len(m.defs) {
			badf("definition %d is past the table", i)
		}

		m.defs[i] = {
			arity: numberOf(d[1]),
			line: numberOf(d[2]),
			body: d[3],
		}
	}

	return m, nil
}

// node is the node of a form, and the forms of its parts, which are still to be read into its Kids.
func (l *linker) node(v Value) (*Node, []Value) {
	tag, ok := tagOf(v)
	if !ok {
		badf("a form is %T", v)
	}

	switch tag {
	case fmLit:
		return {
			Op: OpLit,
			Lit: valuesOf(v, 1)[0],
		}, nil
	case fmBytes:
		s, ok := valuesOf(v, 1)[0].(Bytes)
		if !ok {
			badf("a constant of bytes is %T", valuesOf(v, 1)[0])
		}

		return {
			Op: OpLit,
			Lit: s,
		}, nil
	case fmArg:
		return {
			Op: OpArg,
			Index: numberOf(valuesOf(v, 1)[0]),
		}, nil
	case fmGlobal:
		return l.global(numberOf(valuesOf(v, 1)[0])), nil
	case fmSwitch:
		p := valuesOf(v, 3)

		var (
			labels []int
			bodies []Value
		)

		for _, item := range listOfFields(p[1]) {
			c := fieldsOf(item, 2)
			labels, bodies = append(labels, numberOf(c[0])), append(bodies, c[1])
		}

		// switchOn puts the cases in the order of their labels: each body is stood for by a node of its number.
		places := make([]*Node, len(bodies))

		for i := range places {
			places[i] = {
				Index: i,
			}
		}

		n := switchOn(nil, labels, places, nil)
		parts := []Value{p[0]}

		for _, place := range n.Kids[1 : len(n.Kids)-1] {
			parts = append(parts, bodies[place.Index])
		}

		return n, append(parts, p[2])
	case fmLookup:
		p := valuesOf(v, 4)

		return {
			Op: OpLookup,
		}, p
	case fmFall:
		return {
			Op: OpFall,
		}, nil
	case fmCall:
		p := valuesOf(v, 2)

		return {
			Op: OpCall,
		}, append([]Value{p[0]}, listOfFields(p[1])...)
	case fmMake:
		return {
			Op: OpMake,
		}, listOfFields(valuesOf(v, 1)[0])
	case fmField:
		p := valuesOf(v, 2)

		return {
			Op: OpField,
			Index: numberOf(p[0]),
		}, p[1:]
	case fmIf:
		return {
			Op: OpIf,
		}, valuesOf(v, 3)
	case fmLet:
		return {
			Op: OpLet,
		}, valuesOf(v, 2)
	case fmPrim:
		p := valuesOf(v, 2)
		op := numberOf(p[0])
		kids := listOfFields(p[1])

		if arity(op) != len(kids) {
			badf("primitive %d with %d arguments", op, len(kids))
		}

		return {
			Op: OpPrim,
			Tag: op,
		}, kids
	}

	badf("a form has tag %d", tag)

	return nil, nil
}

// form reads a form of a module. What is left to read is kept in a slice, not on Go's stack, so a form of any depth can be read.
func (l *linker) form(root Value) (out *Node) {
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

		if n.Kids == nil {
			n.Kids = make([]*Node, len(parts))
		}

		// Pushed from the last, so that the first mistake is the one reported.
		for i := len(parts) - 1; i >= 0; i-- {
			todo = append(todo, {
				v: parts[i],
				dst: &n.Kids[i],
			})
		}
	}

	return
}

// Link gives the program whose entry applies the module's value to the input.
func Link(m *Module) (p *Program, err error) {
	defer func() {
		if r := recover(); r != nil {
			bad, ok := r.(badModule)
			if !ok {
				panic(r)
			}

			err = fmt.Errorf("%s", bad.msg)
		}
	}()

	l := &linker{}

	for i, d := range m.defs {
		def := NewDef(i, d.arity, nil)
		def.Line = d.line
		l.defs = append(l.defs, def)
	}

	for i, d := range m.defs {
		if err := l.defs[i].setBody(l.form(d.body)); err != nil {
			return nil, err
		}
	}

	export := l.global(m.Export)
	entry := NewDef(len(l.defs), 1, nil)

	if err := entry.setBody(callOf(export, {
		Op: OpArg,
	})); err != nil {
		return nil, err
	}

	l.defs = append(l.defs, entry)

	return {
		Defs: l.defs,
		Entry: entry.Index,
	}, nil
}
