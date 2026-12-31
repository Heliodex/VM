package fast

import "fmt"

// Modules and the linker (../../10/DESIGN.md). A module is one file's definitions, as the lift stage gives them (../l3/compiler/lift.l3), and Link makes the table the machine runs.
type (
	// Module is a compiled program: its definitions, and the number of the one that is its value.
	Module struct {
		Export int
		defs   []moduleDef
	}

	moduleDef struct {
		arity, line int
		body        Value
	}

	linker struct {
		defs []*Def
	}

	badModule struct {
		msg string
	}
)

// The constructors of lift.l3's type Form, by tag. Nothing makes FImport.
const (
	fmLit = iota
	fmNil
	fmArg
	fmGlobal
	_ // FImport
	fmCall
	fmCon
	fmIf
	fmLet
	fmPrim
)

func badf(format string, args ...any) {
	panic(badModule{
		msg: fmt.Sprintf(format, args...),
	})
}

func callOf(f *Node, args ...*Node) *Node {
	return {
		Op:   OpCall,
		Kids: append([]*Node{f}, args...),
	}
}

func (l *linker) global(i int) *Node {
	if i >= len(l.defs) {
		badf("definition %d does not exist", i)
	}

	return {
		Op:  OpGlobal,
		Def: l.defs[i],
	}
}

func numberOf(v Value) int {
	s, ok := v.(Small)
	if !ok || s < 0 {
		badf("a module has %v where a number belongs", v)
	}

	return int(s)
}

func pairOf(v Value) *Cell {
	c, ok := v.(*Cell)
	if !ok {
		badf("a module has %T where a pair belongs", v)
	}

	return c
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

	top := pairOf(v)
	table := pairOf(top.Tail)
	m = {
		Export: numberOf(top.Head),
		defs:   make([]moduleDef, numberOf(table.Head)),
	}

	for list := table.Tail; list != NIL; list = pairOf(list).Tail {
		d := pairOf(pairOf(list).Head)
		i := numberOf(d.Head)

		if i >= len(m.defs) {
			badf("definition %d is past the table", i)
		}

		rest := pairOf(pairOf(d.Tail).Tail)
		m.defs[i] = {
			arity: numberOf(pairOf(d.Tail).Head),
			line:  numberOf(rest.Head),
			body:  rest.Tail,
		}
	}

	return m, nil
}

func (l *linker) forms(list Value) (out []*Node) {
	for ; list != NIL; list = pairOf(list).Tail {
		out = append(out, l.form(pairOf(list).Head))
	}

	return out
}

func (l *linker) form(v Value) *Node {
	c, ok := v.(*Con)
	if !ok {
		badf("a form is %T", v)
	}

	switch c.Tag {
	case fmLit:
		return {
			Op:  OpLit,
			Lit: c.Payload,
		}
	case fmNil:
		return {
			Op:  OpLit,
			Lit: NIL,
		}
	case fmArg:
		return {
			Op:    OpArg,
			Index: numberOf(c.Payload),
		}
	case fmGlobal:
		return l.global(numberOf(c.Payload))
	}

	switch p := pairOf(c.Payload); c.Tag {
	case fmCall:
		return {
			Op:   OpCall,
			Kids: append([]*Node{l.form(p.Head)}, l.forms(p.Tail)...),
		}
	case fmCon:
		return {
			Op:   OpCon,
			Tag:  numberOf(p.Head),
			Kids: {l.form(p.Tail)},
		}
	case fmIf:
		rest := pairOf(p.Tail)

		return {
			Op:   OpIf,
			Kids: {l.form(p.Head), l.form(rest.Head), l.form(rest.Tail)},
		}
	case fmLet:
		return {
			Op:   OpLet,
			Kids: {l.form(p.Head), l.form(p.Tail)},
		}
	case fmPrim:
		tag := numberOf(p.Head)
		kids := l.forms(p.Tail)

		if tag >= len(primArity) || len(kids) != primArity[tag] {
			badf("primitive %d with %d arguments", tag, len(kids))
		}

		return {
			Op:   OpPrim,
			Tag:  tag,
			Kids: kids,
		}
	}

	badf("a form has tag %d", c.Tag)

	return nil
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
		l.defs[i].setBody(l.form(d.body))
	}

	export := l.global(m.Export)
	entry := NewDef(len(l.defs), 1, nil)

	entry.setBody(callOf(export, &Node{
		Op: OpArg,
	}))

	l.defs = append(l.defs, entry)

	return {
		Defs:  l.defs,
		Entry: entry.Index,
	}, nil
}
