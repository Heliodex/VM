package fast

import (
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The L3 compiler (../l3/SPEC.md). It is five programs written in L3 (../l3/compiler/): the tokenizer and layout, the parser, the checker and the lowering. and lift. They are run from a seed (l3boot.go). The lowering gives the desugarer's code, which lift makes into a module. All the files of a program are checked together and make one module.
//
// With a cache, two things are kept (../../10/DESIGN.md): the declarations of each file, under its text, and the module of each program, under the path and text of every file it is made of. Both keys have the compiler (CompilerID) in them.
type (
	// L3Compiled is an L3 program compiled and linked. Its entry takes the pair (which . input): which is -1 to run main, or the number of a test.
	L3Compiled struct {
		Program *Program
		HasMain bool
		Tests   []L3Test // those of every file but the standard library's, in the order the files were loaded
		// Limit is the time a test may take, TestLimit unless it is changed. A property's runs, the shrinking of a failure included, share it.
		Limit time.Duration
		files []string
		cache *Cache // nil for none
		// Cached is whether the module was read from the cache, and Parsed counts the files that were parsed, not read from it.
		Cached bool
		Parsed int
	}

	// L3Test is a test: its file and line and, for a property, what its values are made from.
	L3Test struct {
		File     string
		Line     int
		property *property
		index    int    // among the tests of every file, as the program numbers them
		results  string // the key of its file's results, with a cache
	}

	l3Unit struct {
		path  string
		std   bool
		decls Value
		key   string // of the declarations: the compiler and the text
		uses  []string
	}

	// l3Open is a file whose uses are being loaded: the declarations still to be looked at are rest.
	l3Open struct {
		unit l3Unit
		rest Value
	}

	l3Build struct {
		stages   func() (Stages, error)
		cache    *Cache // nil for none
		compiler []byte
		parsed   int
		load     Loader
		done     map[string]bool // false while a file's uses are being loaded
		units    []l3Unit
	}
)

const (
	// TestLimit is the time a test may take when nothing says otherwise.
	TestLimit = 10 * time.Second
	declTest  = 4
	// The constructors of ast.l3's Decl that are read here, by tag.
	declUse = 0
	// useValues is the number of values of DUse, and checkedFields of the fields of core.l3's Checked.
	useValues     = 3
	checkedFields = 4
	lineFiles     = 1_000_000
)

var (
	l3StageNames = []string{"lex", "parse", "check", "lower", "lift"}
	//go:embed testdata/l3seed.p11
	l3seed []byte
	// L3Stages are the stages of the L3 compiler written in L3, from the seed built into the program.
	L3Stages = sync.OnceValues(func() (Stages, error) {
		return decodeL3Stages(l3seed)
	})
	//go:embed std/*.l3
	stdFiles embed.FS
)

// Main runs main on a text.
func (c *L3Compiled) Main(input []byte) (Outcome, error) {
	return c.mainWithin(input, &noLimit)
}

func (c *L3Compiled) mainWithin(input []byte, late *atomic.Bool) (Outcome, error) {
	if !c.HasMain {
		return {}, errors.New("the file has no pub main")
	}

	v, err := StringValue(input)
	if err != nil {
		return {}, fmt.Errorf("the input: %w", err)
	}

	return runWithin(c.Program, record(Small(-1), v), late), nil
}

// Place says where a function a run stopped in is written.
func (c *L3Compiled) Place(d *Def) (file string, line int) {
	i := d.Line / lineFiles
	if i >= len(c.files) {
		return "", 0
	}

	return c.files[i], d.Line % lineFiles
}

// RunTest is Test, and for a property that fails gives the values it failed for, as text. machine says that the clock stopped something, so that the outcome may be another one elsewhere, and must not be kept.
func (c *L3Compiled) RunTest(i int) (o Outcome, values string, machine bool) {
	late, stop := startClock(c.Limit)

	defer stop()

	input := record(Small(c.Tests[i].index), NIL)

	if p := c.Tests[i].property; p == nil {
		o = runWithin(c.Program, input, late)
	} else {
		o, values, machine = p.run(late, func(args []Value) Outcome {
			return runMachine(c.Program, late, func(r *runState) Value {
				// The entry gives the property's function, which takes the values.
				f := r.apply(c.Program.Defs[c.Program.Entry].fn, {input})

				return r.apply(f, args)
			})
		})
	}

	if o.Status == "timeout" {
		o.Message = fmt.Sprintf("it was not over after %v; -timeout raises the limit", c.Limit)
		machine = true
	}

	return o, values, machine
}

// Test runs the i'th test. It passes when the outcome is the value 1, True.
func (c *L3Compiled) Test(i int) Outcome {
	o, _, _ := c.RunTest(i)

	return o
}

// L3Output is what main gave, a Str or a Result Str Str, as text, and whether it is an Err.
func L3Output(v Value) (text string, failed bool) {
	if tag, ok := tagOf(v); ok && tag < 2 {
		return pipeText(valuesOf(v, 1)[0]), tag == 1
	}

	return pipeText(v), false
}

// Passed is whether a test's outcome is a pass.
func Passed(o Outcome) bool {
	return o.Status == "value" && o.Value == Small(1)
}

func boolValue(b bool) Value {
	if b {
		return Small(1)
	}

	return Small(0)
}

func decodeL3Stages(b []byte) (Stages, error) {
	s := Stages{}

	for _, name := range l3StageNames {
		n, size := binary.Uvarint(b)
		if size <= 0 || n > uint64(len(b)-size) {
			return nil, errors.New("L3 stages: the file ends early")
		}

		p, err := DecodeProgram(b[size : size+int(n)])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		s[name], b = p, b[size+int(n):]
	}

	return s, nil
}

// key is a cache key of this compiler: what is kept, then what it is made from.
func (b *l3Build) key(kind string, parts ...string) string {
	k := newKeyHash()

	k.add({cacheVersion})
	k.add(b.compiler)
	k.add([]byte(kind))

	for _, part := range parts {
		k.add([]byte(part))
	}

	return k.String()
}

// value is the file as the checker takes it: ast.l3's Unit.
func (u l3Unit) value() (Value, error) {
	p, err := pipeSource(u.path)
	if err != nil {
		return nil, err
	}

	return record(p, boolValue(u.std), u.decls), nil
}

func stageRun(stages Stages, stage string, input Value) (Value, error) {
	o := RunBody(stages[stage], input)
	if o.Status != "value" {
		return nil, fmt.Errorf("the %s stage is %s: %s", stage, o.Status, o.Message)
	}

	return o.Value, nil
}

// stageResult runs a stage that gives Ok of its result or Err of a message.
func stageResult(stages Stages, stage string, input Value) (Value, error) {
	v, err := stageRun(stages, stage, input)
	if err != nil {
		return nil, err
	}

	tag, ok := tagOf(v)
	if !ok {
		return nil, fmt.Errorf("the %s stage gave %T, not a result", stage, v)
	}

	result := valuesOf(v, 1)[0]
	if tag != 0 {
		return nil, errors.New(pipeText(result))
	}

	return result, nil
}

// module checks and lowers the files, and lifts them into the entry that is kept: (1 when there is a main, else 0 . (what each test's values are made from . the lift stage's output)).
func (b *l3Build) module(units []Value) (Value, error) {
	stages, err := b.stages()
	if err != nil {
		return nil, err
	}

	checked, err := stageResult(stages, "check", pipeList(units))
	if err != nil {
		return nil, err
	}

	// core.l3's Checked is a record: definitions, main, tests, properties.
	parts := fieldsOf(checked, checkedFields)
	hasMain := boolValue(parts[1].(Small) >= 0)
	props := parts[3]

	code, err := stageRun(stages, "lower", checked)
	if err != nil {
		return nil, err
	}

	lifted, err := stageRun(stages, "lift", code)
	if err != nil {
		return nil, err
	}

	return record(hasMain, props, lifted), nil
}

// parse gives a file's declarations, and the key they are kept under. A file that does not parse is not kept.
func (b *l3Build) parse(text string) (Value, string, error) {
	var key string

	if b.cache != nil {
		key = b.key("l3 file", text)

		if v, ok := b.cache.get(key); ok {
			return v, key, nil
		}
	}

	stages, err := b.stages()
	if err != nil {
		return nil, "", err
	}

	v, err := pipeSource(text)
	if err != nil {
		return nil, "", err
	}

	if v, err = stageResult(stages, "lex", v); err != nil {
		return nil, "", err
	}

	if v, err = stageResult(stages, "parse", v); err != nil {
		return nil, "", err
	}

	b.parsed++

	if b.cache != nil {
		b.cache.put(key, v)
	}

	return v, key, nil
}

// open reads and parses a file, and the prelude before it. It gives nil for a file that is loaded.
func (b *l3Build) open(path, name string) (*l3Open, error) {
	if done, ok := b.done[path]; ok {
		if !done {
			return nil, fmt.Errorf("%s uses itself, directly or not", name)
		}

		return nil, nil
	}

	std, stdErr := stdFiles.ReadFile("std/" + path + ".l3")
	text, found := b.load(path + ".l3")

	switch {
	case stdErr == nil && found && name != "":
		return nil, fmt.Errorf("%s.l3 has the name of a file of the standard library", path)
	case stdErr == nil:
		text = string(std)
	case !found:
		return nil, fmt.Errorf("cannot find %s.l3", path)
	}

	b.done[path] = false

	// Every file has the prelude before it. The prelude uses nothing, so this goes one deep.
	if path != "prelude" {
		if err := b.file("prelude", "prelude"); err != nil {
			return nil, err
		}
	}

	decls, key, err := b.parse(text)
	if err != nil {
		return nil, fmt.Errorf("%s.l3: %w", path, err)
	}

	o := &l3Open{
		unit: l3Unit{
			path:  path,
			std:   stdErr == nil,
			decls: decls,
			key:   key,
		},
		rest: decls,
	}

	if path != "prelude" {
		o.unit.uses = []string{"prelude"}
	}

	return o, nil
}

// file loads a file and, before it, those it uses. path has no .l3. The files whose uses are being loaded are kept in a slice, not on Go's stack, so a chain of them of any length can be loaded.
func (b *l3Build) file(path, name string) error {
	var files []*l3Open

	// within says of an error which files led to it.
	within := func(err error) error {
		var chain strings.Builder

		for _, f := range files {
			chain.WriteString(f.unit.path)
			chain.WriteString(".l3: ")
		}

		return fmt.Errorf("%s%w", chain.String(), err)
	}

	first, err := b.open(path, name)
	if err != nil || first == nil {
		return err
	}

	files = append(files, first)

next:
	for len(files) > 0 {
		f := files[len(files)-1]

		for f.rest != NIL {
			cell := f.rest.(*Cell)
			f.rest = cell.Tail

			if !isDecl(cell.Head, declUse) {
				continue
			}

			used := pipeText(valuesOf(cell.Head, useValues)[0])
			if used == "prelude" {
				return within(errors.New("prelude is not a file that can be used"))
			}

			f.unit.uses = append(f.unit.uses, used)

			o, err := b.open(used, used)
			if err != nil {
				return within(err)
			}

			if o != nil {
				files = append(files, o)
				continue next
			}
		}

		b.done[f.unit.path] = true
		b.units = append(b.units, f.unit)
		files = files[:len(files)-1]
	}

	return nil
}

// fileUnits loads the file at path (ending .l3) and those it uses, and gives them as the checker takes them.
func (b *l3Build) fileUnits(path string) ([]Value, error) {
	name, ok := strings.CutSuffix(path, ".l3")
	if !ok {
		return nil, fmt.Errorf("%s does not end in .l3", path)
	}

	if err := b.file(name, ""); err != nil {
		return nil, err
	}

	units := make([]Value, len(b.units))

	for i, u := range b.units {
		v, err := u.value()
		if err != nil {
			return nil, err
		}

		units[i] = v
	}

	return units, nil
}

func (b *l3Build) compile(path string) (*L3Compiled, error) {
	units, err := b.fileUnits(path)
	if err != nil {
		return nil, err
	}

	c := &L3Compiled{
		cache:  b.cache,
		Parsed: b.parsed,
		Limit:  TestLimit,
	}
	// The key of each file's results is made of its text and the keys of those it uses, which come before it.
	results := map[string]string{}

	var tests int

	for _, u := range b.units {
		c.files = append(c.files, u.path+".l3")

		if b.cache != nil {
			parts := []string{u.path, fmt.Sprint(u.std), u.key}

			for _, used := range u.uses {
				parts = append(parts, results[used])
			}

			results[u.path] = b.key("l3 results", parts...)
		}

		for d := u.decls; d != NIL; d = d.(*Cell).Tail {
			decl := d.(*Cell).Head
			if !isDecl(decl, declTest) {
				continue
			}

			index := tests
			tests++

			if u.std {
				continue
			}

			// ast.l3's TestDecl: variables, expression, position.
			at := fieldsOf(valuesOf(decl, 1)[0], 3)[2]

			c.Tests = append(c.Tests, L3Test{
				File:    u.path + ".l3",
				Line:    int(at.(Small)) / 100_000,
				index:   index,
				results: results[u.path],
			})
		}
	}

	var (
		key   string
		entry Value
	)

	if b.cache != nil {
		// Every file that was read, in the order they were loaded, with whether it is the library's: the root's path is the last.
		var parts []string

		for _, u := range b.units {
			parts = append(parts, u.path, fmt.Sprint(u.std), u.key)
		}

		key = b.key("l3 program", parts...)
		entry, c.Cached = b.cache.get(key)
	}

	if !c.Cached {
		if entry, err = b.module(units); err != nil {
			return nil, err
		}

		if b.cache != nil {
			b.cache.put(key, entry)
		}
	}

	if w, ok := width(entry); !ok || w != 3 {
		return nil, fmt.Errorf("a compiled program is %T", entry)
	}

	kept := fieldsOf(entry, 3)
	c.HasMain = kept[0] == Small(1)
	props := listItems(kept[1])

	for i, test := range c.Tests {
		if c.Tests[i].property = readProperty(props[test.index]); c.Tests[i].property == nil {
			continue
		}

		if err := c.Tests[i].property.check(); err != nil {
			return nil, fmt.Errorf("%s: line %d: %w", test.File, test.Line, err)
		}
	}

	m, err := ModuleOf(kept[2])
	if err != nil {
		return nil, err
	}

	if c.Program, err = Link(m); err != nil {
		return nil, err
	}

	return c, nil
}

// isDecl is whether a declaration has this tag.
func isDecl(d Value, tag int) bool {
	t, ok := tagOf(d)

	return ok && t == tag
}

// CompileL3 compiles the program whose file is at path (ending .l3), reading with load the files it uses.
func CompileL3(stages Stages, load Loader, path string) (*L3Compiled, error) {
	b := &l3Build{
		stages: func() (Stages, error) {
			return stages, nil
		},
		load: load,
		done: {},
	}

	return b.compile(path)
}

// CompileL3Cached is CompileL3 with the built-in stages, keeping what it compiles in cache; a nil cache keeps nothing. compiler names the program that compiles (CompilerID): nothing kept by another is read. The stages are only decoded when something has to be compiled.
func CompileL3Cached(cache *Cache, compiler []byte, load Loader, path string) (*L3Compiled, error) {
	b := &l3Build{
		stages:   L3Stages,
		cache:    cache,
		compiler: compiler,
		load:     load,
		done:     {},
	}

	return b.compile(path)
}
