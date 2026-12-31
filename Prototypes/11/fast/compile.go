package fast

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"proto11/fast/machine"
)

// The L3 compiler (../l3/SPEC.md). It is five programs written in L3 (../l3/compiler/): the tokenizer and layout, the parser, the checker, the lowering and lift. They are run from a seed (boot.go). The lowering gives the desugarer's code, which lift makes into a module. All the files of a program are checked together and make one module.
//
// With a cache, two things are kept (../../10/DESIGN.md): the declarations of each file, under its text, and the module of each program, under the path and text of every file it is made of. Both keys have the compiler (CompilerID) in them.
type (
	// Stages are the stage programs of the compiler, by name.
	Stages map[string]*machine.Program

	// Compiled is an L3 program compiled and linked. Its entry takes the pair (which . input): which is -1 to run main, or the number of a test.
	Compiled struct {
		Program *machine.Program
		HasMain bool
		Tests []Test // those of every file but the standard library's, in the order the files were loaded
		// Limit is the time a test may take, TestLimit unless it is changed. A property's runs, the shrinking of a failure included, share it.
		Limit time.Duration
		files []string
		// lines is where each definition of the program is written (link).
		lines []int
		cache *Cache // nil for none
		// Cached is whether the module was read from the cache, and Parsed counts the files that were parsed, not read from it.
		Cached bool
		Parsed int
	}

	// Test is a test: its file and line and, for a property, what its values are made from.
	Test struct {
		File string
		Line int
		property *property
		compared *comparisons // nil for a test that no comparison makes
		index int // among the tests of every file, as the program numbers them
		results string // the key of its file's results, with a cache
	}

	// Place is where a function is written. File is "" when that is not known.
	Place struct {
		File string
		Line int
	}

	// build is one compilation.
	build struct {
		stages func() (Stages, error)
		cache *Cache // nil for none
		compiler []byte
		parsed int
		load Loader
		done map[string]bool // false while a file's uses are being loaded
		units []unit
	}
)

const (
	// TestLimit is the time a test may take when nothing says otherwise.
	TestLimit = 10 * time.Second
	// The constructor of ast.l3's Decl for a test, by tag.
	declTest = 4
	// checkedFields are the fields of core.l3's Checked.
	checkedFields = 4
	// A line of the checker's is a file's number times lineFiles, and the line; a position of the parser's is a line times positionLines, and a column.
	lineFiles = 1_000_000
	positionLines = 100_000
	// maxPlaces is the most functions a run that stops reports.
	maxPlaces = 4
)

var (
	stageNames = []string{"lex", "parse", "check", "lower", "lift"}
	//go:embed testdata/l3seed.p11
	seed []byte
	// SeedStages are the stages of the compiler, from the seed built into the program.
	SeedStages = sync.OnceValues(func() (Stages, error) {
		return decodeStages(seed)
	})
)

func decodeStages(b []byte) (Stages, error) {
	s := Stages{}

	for _, name := range stageNames {
		n, size := binary.Uvarint(b)
		if size <= 0 || n > uint64(len(b)-size) {
			return nil, errors.New("L3 stages: the file ends early")
		}

		p, err := machine.DecodeProgram(b[size : size+int(n)])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		s[name], b = p, b[size+int(n):]
	}

	return s, nil
}

// Places are the functions a run that did not give a value was in whose lines are known, the innermost first, each line once, and no more than maxPlaces.
func (c *Compiled) Places(o machine.Outcome) (out []Place) {
	seen := map[int]bool{}

	for _, d := range o.At {
		line := c.lines[d.Index]
		if file := line / lineFiles; len(out) < maxPlaces && line > 0 && !seen[line] && file < len(c.files) {
			seen[line] = true
			out = append(out, {
				File: c.files[file],
				Line: line % lineFiles,
			})
		}
	}

	return out
}

// startClock gives a flag that is set once d has passed, for the runs that share that time, and what stops the clock.
func startClock(d time.Duration) (late *atomic.Bool, stop func()) {
	late = {}
	t := time.AfterFunc(d, func() {
		late.Store(true)
	})

	return late, func() {
		t.Stop()
	}
}

// RunTest runs the i'th test, which passes when the outcome is the value 1, True. For a property that fails it gives the values it failed for, as text. clocked says that the clock stopped something, so that the outcome may be another one elsewhere, and must not be kept.
func (c *Compiled) RunTest(i int) (o machine.Outcome, values string, clocked bool) {
	late, stop := startClock(c.Limit)

	defer stop()

	input := record(machine.Small(c.Tests[i].index), machine.Nil)

	if p := c.Tests[i].property; p == nil {
		o = machine.Run(c.Program, late, input)
	} else {
		o, values, clocked = p.run(late, func(args []machine.Value) machine.Outcome {
			// The entry gives the property's function, which takes the values.
			return machine.Run(c.Program, late, append([]machine.Value{input}, args...)...)
		})
	}

	if o.Status == "timeout" {
		o.Message = fmt.Sprintf("it was not over after %v; -timeout raises the limit", c.Limit)
		clocked = true
	}

	return o, values, clocked
}

func (c *Compiled) mainWithin(input []byte, late *atomic.Bool) (machine.Outcome, error) {
	if !c.HasMain {
		return {}, errors.New("the file has no pub main")
	}

	if !utf8.Valid(input) {
		return {}, errors.New("the input: the text is not valid UTF-8")
	}

	return machine.Run(c.Program, late, record(machine.Small(-1), machine.Bytes(input))), nil
}

// Main runs main on a text.
func (c *Compiled) Main(input []byte) (machine.Outcome, error) {
	return c.mainWithin(input, nil)
}

// Output is what main gave, a Str or a Result Str Str, as text, and whether it is an Err.
func Output(v machine.Value) (text string, failed bool) {
	if tag, ok := tagOf(v); ok && tag < 2 {
		v, failed = valuesOf(v, 1)[0], tag == 1
	}

	return textOf(v), failed
}

// Passed is whether a test's outcome is a pass.
func Passed(o machine.Outcome) bool {
	return o.Status == "value" && o.Value == machine.Small(1)
}

// key is a cache key of this compiler: what is kept, then what it is made from.
func (b *build) key(kind string, parts ...string) string {
	k := newKeyHash()

	k.add({cacheVersion})
	k.add(b.compiler)
	k.add([]byte(kind))

	for _, part := range parts {
		k.add([]byte(part))
	}

	return k.String()
}

func stageRun(stages Stages, stage string, input machine.Value) (machine.Value, error) {
	o := machine.Run(stages[stage], nil, input)
	if o.Status != "value" {
		return nil, fmt.Errorf("the %s stage is %s: %s", stage, o.Status, o.Message)
	}

	return o.Value, nil
}

// stageResult runs a stage that gives Ok of its result or Err of a message.
func stageResult(stages Stages, stage string, input machine.Value) (machine.Value, error) {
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
		return nil, errors.New(textOf(result))
	}

	return result, nil
}

// module checks and lowers the files, and lifts them into the entry that is kept: (1 when there is a main, else 0 . (what each test's values are made from . the lift stage's output)).
func (b *build) module(units machine.Value) (machine.Value, error) {
	stages, err := b.stages()
	if err != nil {
		return nil, err
	}

	checked, err := stageResult(stages, "check", units)
	if err != nil {
		return nil, err
	}

	// core.l3's Checked is a record: definitions, main, tests, properties.
	parts := fieldsOf(checked, checkedFields)
	main, ok := parts[1].(machine.Small)

	if !ok {
		shapef("the number of main is %T", parts[1])
	}

	code, err := stageRun(stages, "lower", checked)
	if err != nil {
		return nil, err
	}

	lifted, err := stageRun(stages, "lift", code)
	if err != nil {
		return nil, err
	}

	return record(machine.Bool(main >= 0), parts[3], lifted), nil
}

// tests gives the program's tests, but the standard library's, and the key of each file's results.
func (b *build) tests(c *Compiled) {
	// The key of each file's results is made of its text and the keys of those it uses, which come before it.
	results := map[string]string{}

	var index int

	for _, u := range b.units {
		c.files = append(c.files, u.path+".l3")

		if b.cache != nil {
			parts := []string{u.path, fmt.Sprint(u.std), u.key}

			for _, used := range u.uses {
				parts = append(parts, results[used])
			}

			results[u.path] = b.key("l3 results", parts...)
		}

		for _, decl := range listOf(u.decls) {
			if tag, _ := tagOf(decl); tag != declTest {
				continue
			}

			index++

			if u.std {
				continue
			}

			// ast.l3's TestDecl: variables, expression, position.
			at := fieldsOf(valuesOf(decl, 1)[0], 3)[2]
			c.Tests = append(c.Tests, {
				File: u.path + ".l3",
				Line: numberOf(at) / positionLines,
				index: index - 1,
				results: results[u.path],
			})
		}
	}
}

func (b *build) compile(path string) (c *Compiled, err error) {
	defer recoverShape(&err)

	units, err := b.loadAll(path)
	if err != nil {
		return nil, err
	}

	c = {
		Limit: TestLimit,
		cache: b.cache,
		Parsed: b.parsed,
	}

	b.tests(c)

	var (
		key string
		entry machine.Value
	)

	if b.cache != nil {
		// Every file that was read, in the order they were loaded, with whether it is the library's: the root's path is the last.
		var parts []string

		for _, u := range b.units {
			parts = append(parts, u.path, fmt.Sprint(u.std), u.key)
		}

		key = b.key("l3 program", parts...)
		entry, c.Cached = b.cache.getValue(key)
	}

	if !c.Cached {
		if entry, err = b.module(units); err != nil {
			return nil, err
		}

		if b.cache != nil {
			b.cache.putValue(key, entry)
		}
	}

	kept := fieldsOf(entry, 3)
	c.HasMain = kept[0] == machine.Small(1)
	props := listOf(kept[1])

	for i, test := range c.Tests {
		if test.index >= len(props) {
			shapef("test %d has no property", test.index)
		}

		// core.l3's Prop: variables, their definitions, comparisons, the definitions those are written by.
		parts := fieldsOf(props[test.index], 4)
		c.Tests[i].compared = readComparisons(parts[2], parts[3])
		p := readProperty(parts)

		if p == nil {
			continue
		}

		c.Tests[i].property = p

		if err := p.check(); err != nil {
			return nil, fmt.Errorf("%s: line %d: %w", test.File, test.Line, err)
		}
	}

	if c.Program, c.lines, err = link(kept[2]); err != nil {
		return nil, err
	}

	return c, nil
}

// Compile compiles with these stages the program whose file is at path (ending .l3), reading with load the files it uses.
func Compile(stages Stages, load Loader, path string) (*Compiled, error) {
	b := &build{
		stages: func() (Stages, error) {
			return stages, nil
		},
		load: load,
		done: {},
	}

	return b.compile(path)
}

// CompileCached is Compile with the built-in stages, keeping what it compiles in cache; a nil cache keeps nothing. compiler names the program that compiles (CompilerID): nothing kept by another is read. The stages are only decoded when something has to be compiled.
func CompileCached(cache *Cache, compiler []byte, load Loader, path string) (*Compiled, error) {
	b := &build{
		stages: SeedStages,
		cache: cache,
		compiler: compiler,
		load: load,
		done: {},
	}

	return b.compile(path)
}
