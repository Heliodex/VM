package fast

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

// The compiler, run on this machine. It is six stage programs (../l2/programs/boot): the layout, the tokenizer, the parser, the checker, the desugarer and lift. A file is compiled by running them in turn, its imports first, each once; the result is a module, and Link makes the program.

type (
	// Loader gives the text of an import by its path, and false when there is none.
	Loader func(path string) (string, bool)

	// Stages are the stage programs of the compiler, by name.
	Stages map[string]*Program

	// Compiler compiles the files of one build, each once.
	Compiler struct {
		stages Stages
		load Loader
		units map[string]*unit
	}

	// unit is a compiled file. Its interface, what an importer checks against, is scheme and decls.
	unit struct {
		module *Module
		parsed *Cell // the file's parse: (declarations . expression)
		inputTest, // only for the program that is run
		scheme Value // the type of the file's value, only for an imported file
		decls []declared // the types the file can see: those of its imports, then its own
		importNames []Value
		imports []*Module
		indented bool
	}

	// declared is one `type` declaration and the file that makes it.
	declared struct {
		path string
		decl Value
	}

	// Compiled is a program file compiled and linked.
	Compiled struct {
		Program *Program
		compiler *Compiler
		unit *unit
	}
)

// Unlimited is more fuel than a run can use.
const Unlimited = int64(1 << 60)

var (
	// stageNames are the stages, in the order the pipeline runs them, which is also their order in a seed.
	stageNames = []string{"layout", "lex", "parse", "check", "desugar", "lift"}
	stageSources = map[string]string{
		"check": "boot/types.l2",
		"desugar": "boot/desugar.l2",
		"layout": "boot/layout.l2",
		"lex": "boot/lex.l2",
		"lift": "boot/lift.l2",
		"parse": "boot/parse.l2",
	}
	noInputCheck Value = &Con{
		Tag: 0,
		Payload: NIL,
	}
)

func (c *Compiler) run(stage string, input Value) (Value, error) {
	o := RunBody(c.stages[stage], input, Unlimited)
	if o.Status != "value" {
		return nil, fmt.Errorf("the %s stage is %s: %s", stage, o.Status, o.Message)
	}

	return o.Value, nil
}

// result runs a stage that gives Ok of its result or Err of a message.
func (c *Compiler) result(stage string, input Value) (Value, error) {
	v, err := c.run(stage, input)
	if err != nil {
		return nil, err
	}

	con, ok := v.(*Con)
	if !ok {
		return nil, fmt.Errorf("the %s stage gave %T, not a result", stage, v)
	}

	if con.Tag != 0 {
		return nil, fmt.Errorf("%s: %s", stage, pipeText(con.Payload))
	}

	return con.Payload, nil
}

// parse lays out (when indented), tokenizes and parses a text, giving (declarations . expression).
func (c *Compiler) parse(text string, indented bool) (*Cell, error) {
	v, err := pipeSource(text)
	if err != nil {
		return nil, err
	}

	stages := []string{"layout", "lex", "parse"}

	if !indented {
		stages = stages[1:]
	}

	for _, stage := range stages {
		if v, err = c.result(stage, v); err != nil {
			return nil, err
		}
	}

	pair, ok := v.(*Cell)
	if !ok {
		return nil, fmt.Errorf("the parse is %T, not a pair", v)
	}

	return pair, nil
}

// DecodeStages reads what EncodeStages writes.
func DecodeStages(b []byte) (Stages, error) {
	s := Stages{}

	for _, name := range stageNames {
		n, size := binary.Uvarint(b)
		if size <= 0 || n > uint64(len(b)-size) {
			return nil, errors.New("stages: the file ends early")
		}

		p, err := DecodeProgram(b[size : size+int(n)])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		s[name], b = p, b[size+int(n):]
	}

	if len(b) > 0 {
		return nil, errors.New("stages: bytes after the last stage")
	}

	return s, nil
}

// EncodeStages writes the stages as one file: for each, in order, the length of its program as LEB128 and the program.
func EncodeStages(s Stages) ([]byte, error) {
	var out []byte

	for _, name := range stageNames {
		if s[name] == nil {
			return nil, fmt.Errorf("no %s stage", name)
		}

		b, err := EncodeProgram(s[name])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		out = binary.AppendUvarint(out, uint64(len(b)))
		out = append(out, b...)
	}

	return out, nil
}

// FileLoader reads the files under a programs folder.
func FileLoader(root string) Loader {
	if root != "" && !strings.HasSuffix(root, "/") {
		root += "/"
	}

	return func(path string) (string, bool) {
		b, err := os.ReadFile(root + path)
		if err != nil {
			return "", false
		}

		return string(b), true
	}
}

// NewCompiler is a build with these stages, reading imports with load.
func NewCompiler(stages Stages, load Loader) *Compiler {
	return {
		stages: stages,
		load: load,
		units: {},
	}
}

func pipeList(items []Value) Value {
	var v Value = NIL

	for _, item := range slices.Backward(items) {
		v = &Cell{
			Head: item,
			Tail: v,
		}
	}

	return v
}

func tuple(items ...Value) Value {
	v := items[len(items)-1]

	for _, item := range slices.Backward(items[:len(items)-1]) {
		v = &Cell{
			Head: item,
			Tail: v,
		}
	}

	return v
}

// module desugars and lifts an expression with these declarations and imports into a module. The desugarer is given the imports' names and no code for them, so they stay free in its output, and lift makes them the module's imports.
func (c *Compiler) module(decls, expr, checks, inputTest Value, names []Value, imports []*Module) (*Module, error) {
	code, err := c.result("desugar", tuple(pipeList(names), decls, expr, checks, NIL, inputTest))
	if err != nil {
		return nil, err
	}

	lifted, err := c.run("lift", tuple(Small(len(names)), code))
	if err != nil {
		return nil, err
	}

	if con, ok := lifted.(*Con); ok {
		return nil, fmt.Errorf("lift: %s", pipeText(con.Payload))
	}

	return ModuleOf(lifted, imports)
}

func (u *unit) declList() Value {
	items := make([]Value, len(u.decls))

	for i, d := range u.decls {
		items[i] = d.decl
	}

	return pipeList(items)
}

// Eval evaluates an expression with the file's declarations and imports in scope.
func (c *Compiled) Eval(text string) (Value, error) {
	u := c.unit

	parsed, err := c.compiler.parse(text, u.indented)
	if err != nil {
		return nil, err
	}

	m, err := c.compiler.module(u.declList(), parsed.Tail, NIL, noInputCheck, u.importNames, u.imports)
	if err != nil {
		return nil, err
	}

	p, err := Link(m, nil)
	if err != nil {
		return nil, err
	}

	// The entry calls the value; here the value itself is wanted.
	p.Defs[p.Entry].Body = p.Defs[p.Entry].Body.Kids[0]
	out := RunBody(p, NIL, Unlimited)

	if out.Status != "value" {
		return nil, fmt.Errorf("the expression is %s: %s", out.Status, out.Message)
	}

	return out.Value, nil
}

// see adds a declaration to those a file can see, once for each file that makes it. A name that two files declare is an error.
func (u *unit) see(d declared, names map[string]string) error {
	decl := d.decl.(*Cell) // (name . (parameters . (constructors . position)))
	declaredNames := []string{"type " + pipeText(decl.Head)}

	for c := decl.Tail.(*Cell).Tail.(*Cell).Head; c != NIL; c = c.(*Cell).Tail {
		declaredNames = append(declaredNames, "constructor "+pipeText(c.(*Cell).Head.(*Cell).Head))
	}

	for _, name := range declaredNames {
		if other, ok := names[name]; ok && other != d.path {
			return fmt.Errorf("%s is declared by both %s and %s", name, other, d.path)
		}

		names[name] = d.path
	}

	u.decls = append(u.decls, d)

	return nil
}

// compile gives the unit of a file's text. isRoot is whether it is the program that is run, which must be a function; an imported file may have any value.
func (c *Compiler) compile(text, name string, isRoot bool) (*unit, error) {
	file, err := ParseProgramFile(text)
	if err != nil {
		return nil, err
	}

	u := &unit{
		indented: strings.HasSuffix(name, ".l2"),
		inputTest: noInputCheck,
	}

	if u.parsed, err = c.parse(file.Program, u.indented); err != nil {
		return nil, err
	}

	var schemes []Value

	names := map[string]string{}
	seenFiles := map[string]bool{}

	for _, imp := range file.Imports {
		lib, err := c.file(imp.File)
		if err != nil {
			return nil, fmt.Errorf("import %s: %w", imp.File, err)
		}

		importName, err := pipeSource(imp.Name)
		if err != nil {
			return nil, err
		}

		u.importNames = append(u.importNames, importName)
		u.imports = append(u.imports, lib.module)
		schemes = append(schemes, tuple(importName, lib.scheme))

		// A file reached by two routes declares its types once.
		added := map[string]bool{}

		for _, d := range lib.decls {
			if !seenFiles[d.path] {
				added[d.path] = true

				if err := u.see(d, names); err != nil {
					return nil, err
				}
			}
		}

		maps.Copy(seenFiles, added)
	}

	for d := u.parsed.Head; d != NIL; d = d.(*Cell).Tail {
		if err := u.see({
			path: name,
			decl: d.(*Cell).Head,
		}, names); err != nil {
			return nil, err
		}
	}

	root := Small(0)

	if isRoot {
		root = 1
	}

	// The checker's request InferM (tag 6). Its result is (text . (errors . (checks . (input test . schemes)))).
	checked, err := c.run("check", &Con{
		Tag: 6,
		Payload: tuple(root, pipeList(schemes), tuple(u.declList(), u.parsed.Tail)),
	})
	if err != nil {
		return nil, err
	}

	result, ok := checked.(*Cell)
	if !ok {
		return nil, fmt.Errorf("the checker's result is not a pair")
	}

	errs, ok := result.Tail.(*Cell)
	if !ok {
		return nil, fmt.Errorf("the checker's result has no errors")
	}

	if first, ok := errs.Head.(*Cell); ok {
		return nil, fmt.Errorf("check: %s", pipeText(first.Head))
	}

	rest, ok := errs.Tail.(*Cell)
	if !ok {
		return nil, fmt.Errorf("the checker's result has no checks")
	}

	info, ok := rest.Tail.(*Cell)
	if !ok {
		return nil, fmt.Errorf("the checker's result has no interface")
	}

	u.inputTest = info.Head

	if list, ok := info.Tail.(*Cell); ok {
		u.scheme = list.Head
	}

	u.module, err = c.module(u.declList(), u.parsed.Tail, rest.Head, noInputCheck, u.importNames, u.imports)

	return u, err
}

// file is the unit of an imported file, compiled once in a build.
func (c *Compiler) file(path string) (*unit, error) {
	if u, ok := c.units[path]; ok {
		if u == nil {
			return nil, fmt.Errorf("%s imports itself", path)
		}

		return u, nil
	}

	text, ok := c.load(path)
	if !ok {
		return nil, fmt.Errorf("cannot find %s", path)
	}

	c.units[path] = nil

	u, err := c.compile(text, path, false)
	if err != nil {
		delete(c.units, path)
		return nil, err
	}

	c.units[path] = u

	return u, nil
}

// Compile compiles a program file and links it, with its input check when it has one.
func (c *Compiler) Compile(path string) (*Compiled, error) {
	text, ok := c.load(path)
	if !ok {
		return nil, fmt.Errorf("cannot find %s", path)
	}

	// Marked as being compiled, so that a file that imports it is a cycle. It is not kept: as a program it is compiled differently.
	c.units[path] = nil
	u, err := c.compile(text, path, true)

	delete(c.units, path)

	if err != nil {
		return nil, err
	}

	var check *Module

	if con, ok := u.inputTest.(*Con); ok && con.Tag != 0 {
		// The desugarer puts the test round a program's expression. Round `fn v (Ok v)` it gives a function from the input to Ok of it, or to Err of the message, which the linker puts before the file's value.
		parsed, err := c.parse("fn v\n\t(Ok v)", true)
		if err != nil {
			return nil, err
		}

		check, err = c.module(u.declList(), parsed.Tail, NIL, u.inputTest, nil, nil)
		if err != nil {
			return nil, fmt.Errorf("the input check: %w", err)
		}
	}

	p, err := Link(u.module, check)
	if err != nil {
		return nil, err
	}

	return {
		Program: p,
		compiler: c,
		unit: u,
	}, nil
}

// CompileStages compiles each stage's source with the stages from, which gives the next generation of the compiler.
func CompileStages(from Stages, root string) (Stages, error) {
	c := NewCompiler(from, FileLoader(root))
	next := Stages{}

	for _, name := range stageNames {
		compiled, err := c.Compile(stageSources[name])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		next[name] = compiled.Program
	}

	return next, nil
}
