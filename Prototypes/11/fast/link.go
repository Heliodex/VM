package fast

import (
	"fmt"
	"unicode/utf8"
)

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
		defs:   make([]moduleDef, numberOf(top[1])),
	}

	for list := top[2]; list != NIL; list = fieldsOf(list, 2)[1] {
		d := fieldsOf(fieldsOf(list, 2)[0], 4)
		i := numberOf(d[0])

		if i >= len(m.defs) {
			badf("definition %d is past the table", i)
		}

		m.defs[i] = {
			arity: numberOf(d[1]),
			line:  numberOf(d[2]),
			body:  d[3],
		}
	}

	return m, nil
}

func (l *linker) forms(list Value) (out []*Node) {
	for ; list != NIL; list = fieldsOf(list, 2)[1] {
		out = append(out, l.form(fieldsOf(list, 2)[0]))
	}

	return out
}

func (l *linker) form(v Value) *Node {
	tag, ok := tagOf(v)
	if !ok {
		badf("a form is %T", v)
	}

	switch tag {
	case fmLit:
		return {
			Op:  OpLit,
			Lit: valuesOf(v, 1)[0],
		}
	case fmArg:
		return {
			Op:    OpArg,
			Index: numberOf(valuesOf(v, 1)[0]),
		}
	case fmGlobal:
		return l.global(numberOf(valuesOf(v, 1)[0]))
	case fmSwitch:
		p := valuesOf(v, 3)

		var (
			labels []int
			bodies []*Node
		)

		for list := p[1]; list != NIL; list = fieldsOf(list, 2)[1] {
			c := fieldsOf(fieldsOf(list, 2)[0], 2)
			labels, bodies = append(labels, numberOf(c[0])), append(bodies, l.form(c[1]))
		}

		return switchOn(l.form(p[0]), labels, bodies, l.form(p[2]))
	case fmFall:
		return {
			Op: OpFall,
		}
	case fmCall:
		p := valuesOf(v, 2)

		return {
			Op:   OpCall,
			Kids: append([]*Node{l.form(p[0])}, l.forms(p[1])...),
		}
	case fmMake:
		kids := l.forms(valuesOf(v, 1)[0])

		if s, ok := literalStr(kids); ok {
			return {
				Op:  OpLit,
				Lit: s,
			}
		}

		return {
			Op:   OpMake,
			Kids: kids,
		}
	case fmField:
		p := valuesOf(v, 2)

		return {
			Op:    OpField,
			Index: numberOf(p[0]),
			Kids:  {l.form(p[1])},
		}
	case fmIf:
		p := valuesOf(v, 3)

		return {
			Op:   OpIf,
			Kids: {l.form(p[0]), l.form(p[1]), l.form(p[2])},
		}
	case fmLet:
		p := valuesOf(v, 2)

		return {
			Op:   OpLet,
			Kids: {l.form(p[0]), l.form(p[1])},
		}
	case fmPrim:
		p := valuesOf(v, 2)
		op := numberOf(p[0])
		kids := l.forms(p[1])

		if arity(op) != len(kids) {
			badf("primitive %d with %d arguments", op, len(kids))
		}

		return {
			Op:   OpPrim,
			Tag:  op,
			Kids: kids,
		}
	}

	badf("a form has tag %d", tag)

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
		if err := l.defs[i].setBody(l.form(d.body)); err != nil {
			return nil, err
		}
	}

	export := l.global(m.Export)
	entry := NewDef(len(l.defs), 1, nil)

	if err := entry.setBody(callOf(export, &Node{
		Op: OpArg,
	})); err != nil {
		return nil, err
	}

	l.defs = append(l.defs, entry)

	return {
		Defs:  l.defs,
		Entry: entry.Index,
	}, nil
}

// literalStr is the bytes of a string literal, which the lowering writes as a constructor of the list of its code points, under a tag that no sum reaches. It goes when the lowering gives literals as constants.
func literalStr(kids []*Node) (Bytes, bool) {
	if len(kids) != 2 || kids[0].Op != OpLit || kids[0].Lit != Small(1<<30) {
		return "", false
	}

	var out []byte

	for n := kids[1]; ; n = n.Kids[1] {
		if n.Op == OpMake && len(n.Kids) == 0 {
			return Bytes(out), true
		}

		if n.Op != OpMake || len(n.Kids) != 2 || n.Kids[0].Op != OpLit {
			return "", false
		}

		c, ok := n.Kids[0].Lit.(Small)
		if !ok {
			return "", false
		}

		out = utf8.AppendRune(out, rune(c))
	}
}
