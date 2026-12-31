package fast

import (
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// The L3 compiler (../l3/SPEC.md). It is five programs written in L3 (../l3/compiler/): the tokenizer and layout, the parser, the checker and the lowering. and lift. They are run from a seed (l3boot.go). The lowering gives the desugarer's code, which lift makes into a module. All the files of a program are checked together and make one module.
//
// With a cache, two things are kept (../DESIGN.md): the declarations of each file, under its text, and the module of each program, under the path and text of every file it is made of. Both keys have the compiler (CompilerID) in them.

type (
	// L3Compiled is an L3 program compiled and linked. Its entry takes the pair (which . input): which is -1 to run main, or the number of a test.
	L3Compiled struct {
		Program *Program
		HasMain bool
		Tests []L3Test // those of every file but the standard library's, in the order the files were loaded
		files []string
		cache *Cache // nil for none
		// Cached is whether the module was read from the cache, and Parsed counts the files that were parsed, not read from it.
		Cached bool
		Parsed int
	}

	// L3Test is a test: its file and line, its fuel (0 when it states none) and, for a property, what its values are made from.
	L3Test struct {
		File string
		Line int
		Fuel int64
		property *property
		index int // among the tests of every file, as the program numbers them
		results string // the key of its file's results, with a cache
	}

	l3Unit struct {
		path string
		std bool
		decls Value
		key string // of the declarations: the compiler and the text
		uses []string
	}

	l3Build struct {
		stages func() (Stages, error)
		cache *Cache // nil for none
		compiler []byte
		parsed int
		load Loader
		done map[string]bool // false while a file's uses are being loaded
		units []l3Unit
	}
)

// The constructors of ast.l3's Decl that are read here, by tag.
const (
	declUse = 0
	declTest = 4
)

// TestFuel is the fuel of a test that states none.
const TestFuel = 10_000_000

const lineFiles = 1_000_000

var (
	l3StageNames = []string{"lex", "parse", "check", "lower", "lift"}

	//go:embed testdata/l3seed.p10
	l3seed []byte

	// L3Stages are the stages of the L3 compiler written in L3, from the seed built into the program.
	L3Stages = sync.OnceValues(func() (Stages, error) {
		return decodeL3Stages(l3seed)
	})

	//go:embed std/*.l3
	stdFiles embed.FS
)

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

func stageRun(stages Stages, stage string, input Value) (Value, error) {
	o := RunBody(stages[stage], input, Unlimited)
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

	con, ok := v.(*Con)
	if !ok {
		return nil, fmt.Errorf("the %s stage gave %T, not a result", stage, v)
	}

	if con.Tag != 0 {
		return nil, errors.New(pipeText(con.Payload))
	}

	return con.Payload, nil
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

// file loads a file and, before it, those it uses. path has no .l3.
func (b *l3Build) file(path, name string) error {
	if done, ok := b.done[path]; ok {
		if !done {
			return fmt.Errorf("%s uses itself, directly or not", name)
		}

		return nil
	}

	std, stdErr := stdFiles.ReadFile("std/" + path + ".l3")
	text, found := b.load(path + ".l3")

	switch {
	case stdErr == nil && found && name != "":
		return fmt.Errorf("%s.l3 has the name of a file of the standard library", path)
	case stdErr == nil:
		text = string(std)
	case !found:
		return fmt.Errorf("cannot find %s.l3", path)
	}

	b.done[path] = false

	// Every file has the prelude before it.
	if path != "prelude" {
		if err := b.file("prelude", "prelude"); err != nil {
			return err
		}
	}

	decls, key, err := b.parse(text)
	if err != nil {
		return fmt.Errorf("%s.l3: %w", path, err)
	}

	var uses []string

	if path != "prelude" {
		uses = []string{"prelude"}
	}

	for d := decls; d != NIL; d = d.(*Cell).Tail {
		con := d.(*Cell).Head.(*Con)

		if con.Tag == declUse {
			used := pipeText(con.Payload.(*Cell).Head)

			if used == "prelude" {
				return fmt.Errorf("%s.l3: prelude is not a file that can be used", path)
			}

			if err := b.file(used, used); err != nil {
				return fmt.Errorf("%s.l3: %w", path, err)
			}

			uses = append(uses, used)
		}
	}

	b.done[path] = true
	b.units = append(b.units, l3Unit{
		path: path,
		std: stdErr == nil,
		decls: decls,
		key: key,
		uses: uses,
	})

	return nil
}

// value is the file as the checker takes it: ast.l3's Unit.
func (u l3Unit) value() (Value, error) {
	p, err := pipeSource(u.path)
	if err != nil {
		return nil, err
	}

	return tuple(p, boolValue(u.std), u.decls), nil
}

func boolValue(b bool) Value {
	if b {
		return Small(1)
	}

	return Small(0)
}

// CompileL3 compiles the program whose file is at path (ending .l3), reading with load the files it uses.
func CompileL3(stages Stages, load Loader, path string) (*L3Compiled, error) {
	b := &l3Build{
		stages: func() (Stages, error) {
			return stages, nil
		},
		load: load,
		done: map[string]bool{},
	}

	return b.compile(path)
}

// CompileL3Cached is CompileL3 with the built-in stages, keeping what it compiles in cache; a nil cache keeps nothing. compiler names the program that compiles (CompilerID): nothing kept by another is read. The stages are only decoded when something has to be compiled.
func CompileL3Cached(cache *Cache, compiler []byte, load Loader, path string) (*L3Compiled, error) {
	b := &l3Build{
		stages: L3Stages,
		cache: cache,
		compiler: compiler,
		load: load,
		done: map[string]bool{},
	}

	return b.compile(path)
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

	// core.l3's Checked is a record: ⟨definitions main tests properties⟩.
	parts := checked.(*Cell)
	rest := parts.Tail.(*Cell)
	hasMain := boolValue(rest.Head.(Small) >= 0)
	props := rest.Tail.(*Cell).Tail

	code, err := stageRun(stages, "lower", checked)
	if err != nil {
		return nil, err
	}

	lifted, err := stageRun(stages, "lift", code)
	if err != nil {
		return nil, err
	}

	return tuple(hasMain, props, lifted), nil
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
		Parsed: b.parsed,
		cache: b.cache,
	}

	// The key of each file's results is made of its text and the keys of those it uses, which come before it.
	results := map[string]string{}
	tests := 0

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
			con := d.(*Cell).Head.(*Con)

			if con.Tag != declTest {
				continue
			}

			index := tests
			tests++

			if u.std {
				continue
			}

			// ast.l3's TestDecl: ⟨variables expression fuel position stale⟩
			rest := con.Payload.(*Cell).Tail.(*Cell).Tail.(*Cell)
			// Fuel past what a Small holds is more than any run can use.
			fuel := Unlimited
			if n, ok := rest.Head.(Small); ok {
				fuel = min(int64(n), Unlimited)
			}

			c.Tests = append(c.Tests, L3Test{
				File: u.path + ".l3",
				Line: int(rest.Tail.(*Cell).Head.(Small)) / 100000,
				Fuel: fuel,
				index: index,
				results: results[u.path],
			})
		}
	}

	var (
		key string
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

	kept, ok := entry.(*Cell)
	if !ok {
		return nil, fmt.Errorf("a compiled program is %T", entry)
	}

	c.HasMain = kept.Head == Small(1)

	rest := kept.Tail.(*Cell)

	props := listItems(rest.Head)

	for i, test := range c.Tests {
		if c.Tests[i].property = readProperty(props[test.index]); c.Tests[i].property == nil {
			continue
		}

		if err := c.Tests[i].property.check(); err != nil {
			return nil, fmt.Errorf("%s: line %d: %w", test.File, test.Line, err)
		}
	}

	m, err := ModuleOf(rest.Tail, nil)
	if err != nil {
		return nil, err
	}

	if c.Program, err = Link(m, nil); err != nil {
		return nil, err
	}

	return c, nil
}

// Main runs main on a text.
func (c *L3Compiled) Main(input []byte, fuel int64) (Outcome, error) {
	if !c.HasMain {
		return Outcome{}, errors.New("the file has no pub main")
	}

	v, err := StringValue(input)
	if err != nil {
		return Outcome{}, fmt.Errorf("the input: %w", err)
	}

	return Run(c.Program, &Cell{
		Head: Small(-1),
		Tail: v,
	}, fuel), nil
}

// Test runs the i'th test. It passes when the outcome is the value 1, True.
func (c *L3Compiled) Test(i int) Outcome {
	o, _ := c.RunTest(i)

	return o
}

// RunTest is Test, and for a property that fails gives the values it failed for, as text. Fuel bounds each of a property's runs.
func (c *L3Compiled) RunTest(i int) (Outcome, string) {
	fuel := c.Tests[i].Fuel
	if fuel == 0 {
		fuel = TestFuel
	}

	input := &Cell{
		Head: Small(c.Tests[i].index),
		Tail: NIL,
	}
	p := c.Tests[i].property

	if p == nil {
		return Run(c.Program, input, fuel), ""
	}

	return p.run(fuel, func(args []Value) Outcome {
		return runRecursive(c.Program, fuel, func(r *recRun) Value {
			// The entry gives the property's function, which takes the values. Finding it is not part of the run that fuel bounds.
			r.fuel = Unlimited
			f := r.apply(c.Program.Defs[c.Program.Entry].fn, {input})
			r.steps, r.fuel = 0, fuel

			return r.apply(f, args)
		})
	})
}

// Passed is whether a test's outcome is a pass.
func Passed(o Outcome) bool {
	return o.Status == "value" && o.Value == Small(1)
}

// Place says where a function a run stopped in is written.
func (c *L3Compiled) Place(d *Def) (file string, line int) {
	i := d.Line / lineFiles
	if i >= len(c.files) {
		return "", 0
	}

	return c.files[i], d.Line % lineFiles
}

// L3Output is what main gave, a Str or a Result Str Str, as text, and whether it is an Err.
func L3Output(v Value) (text string, failed bool) {
	if con, ok := v.(*Con); ok && con.Tag < 2 {
		return pipeText(con.Payload), con.Tag == 1
	}

	return pipeText(v), false
}
