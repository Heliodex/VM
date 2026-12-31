package fast

import "fmt"

// Modules and the linker (../../10/DESIGN.md). A module is one file's definitions, as the lift stage gives them (../l2/programs/boot/lift.l2), and Link joins modules into the table the machine runs.
type (
	// Module is a compiled file: what it imports, its definitions, and the number of the one that is its value.
	Module struct {
		Imports []*Module
		Export int
		File string // the path of the file it was compiled from
		defs []moduleDef
	}

	moduleDef struct {
		arity, line int
		body Value
	}

	linker struct {
		defs []*Def
		bases map[*Module]int
	}

	badModule struct {
		msg string
	}
)

// The constructors of lift.l2's type Form, by tag.
const (
	fmLit = iota
	fmNil
	fmArg
	fmGlobal
	fmImport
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

// ModuleOf reads the lift stage's output, (export . (count . definitions)), of a file with these imports.
func ModuleOf(v Value, imports []*Module) (m *Module, err error) {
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
		Imports: imports,
		Export: numberOf(top.Head),
		defs: make([]moduleDef, numberOf(table.Head)),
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
			line: numberOf(rest.Head),
			body: rest.Tail,
		}
	}

	return m, nil
}

func (l *linker) forms(list Value, base int, imports []int) (out []*Node) {
	for ; list != NIL; list = pairOf(list).Tail {
		out = append(out, l.form(pairOf(list).Head, base, imports))
	}

	return out
}

func (l *linker) form(v Value, base int, imports []int) *Node {
	c, ok := v.(*Con)
	if !ok {
		badf("a form is %T", v)
	}

	switch c.Tag {
	case fmLit:
		return {
			Op: OpLit,
			Lit: c.Payload,
		}
	case fmNil:
		return {
			Op: OpLit,
			Lit: NIL,
		}
	case fmArg:
		return {
			Op: OpArg,
			Index: numberOf(c.Payload),
		}
	case fmGlobal:
		return l.global(base + numberOf(c.Payload))
	case fmImport:
		k := numberOf(c.Payload)
		if k >= len(imports) {
			badf("import %d does not exist", k)
		}

		return l.global(imports[k])
	}

	switch p := pairOf(c.Payload); c.Tag {
	case fmCall:
		return {
			Op: OpCall,
			Kids: append([]*Node{l.form(p.Head, base, imports)}, l.forms(p.Tail, base, imports)...),
		}
	case fmCon:
		return {
			Op: OpCon,
			Tag: numberOf(p.Head),
			Kids: {l.form(p.Tail, base, imports)},
		}
	case fmIf:
		rest := pairOf(p.Tail)

		return {
			Op: OpIf,
			Kids: {l.form(p.Head, base, imports), l.form(rest.Head, base, imports), l.form(rest.Tail, base, imports)},
		}
	case fmLet:
		return {
			Op: OpLet,
			Kids: {l.form(p.Head, base, imports), l.form(p.Tail, base, imports)},
		}
	case fmPrim:
		tag := numberOf(p.Head)
		kids := l.forms(p.Tail, base, imports)

		if tag >= len(primArity) || len(kids) != primArity[tag] {
			badf("primitive %d with %d arguments", tag, len(kids))
		}

		return {
			Op: OpPrim,
			Tag: tag,
			Kids: kids,
		}
	}

	badf("a form has tag %d", c.Tag)

	return nil
}

// add puts a module's definitions in the table, after those of its imports, once, and gives the number its first one has.
func (l *linker) add(m *Module) int {
	if base, ok := l.bases[m]; ok {
		return base
	}

	imports := make([]int, len(m.Imports))

	for i, imp := range m.Imports {
		imports[i] = l.add(imp) + imp.Export
	}

	base := len(l.defs)
	l.bases[m] = base

	for i, d := range m.defs {
		def := NewDef(base+i, d.arity, nil)
		def.Line, def.File = d.line, m.File
		l.defs = append(l.defs, def)
	}

	for i, d := range m.defs {
		l.defs[base+i].setBody(l.form(d.body, base, imports))
	}

	return base
}

func primOf(tag int, args ...*Node) *Node {
	return {
		Op: OpPrim,
		Tag: tag,
		Kids: args,
	}
}

// Link gives the program whose entry applies root's value to the input. check, when not nil, is a module whose value takes the input to Ok of it or to Err of a message: the input check, which only the program that is run has.
func Link(root, check *Module) (p *Program, err error) {
	defer func() {
		if r := recover(); r != nil {
			bad, ok := r.(badModule)
			if !ok {
				panic(r)
			}

			err = fmt.Errorf("%s", bad.msg)
		}
	}()

	l := &linker{
		bases: {},
	}
	export := l.global(l.add(root) + root.Export)
	input := &Node{
		Op: OpArg,
	}
	body := callOf(export, input)

	if check != nil {
		// let r = check x in if tagof r = 0 then export (payload r) else r
		test := l.global(l.add(check) + check.Export)
		result := &Node{
			Op: OpArg,
			Index: 1,
		}
		passed := primOf(primEq, primOf(primTagof, result), {
			Op: OpLit,
			Lit: Small(0),
		})
		body = {
			Op: OpLet,
			Kids: {
				callOf(test, input),
				{
					Op: OpIf,
					Kids: {passed, callOf(export, primOf(primPayload, result)), result},
				},
			},
		}
	}

	entry := NewDef(len(l.defs), 1, nil)

	entry.setBody(body)

	l.defs = append(l.defs, entry)

	return {
		Defs: l.defs,
		Entry: entry.Index,
	}, nil
}
