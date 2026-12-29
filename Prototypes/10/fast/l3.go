package fast

import (
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// The L3 compiler (../l3/SPEC.md). Its front end is four programs written in L2 (../l3/compiler/): the tokenizer and layout, the parser, the checker and the lowering. The lowering gives the desugarer's code, which L2's lift stage makes into a module. All the files of a program are checked together and make one module.

type (
	// L3Compiled is an L3 program compiled and linked. Its entry takes the pair (which . input): which is -1 to run main, or the number of a test.
	L3Compiled struct {
		Program *Program
		HasMain bool
		Tests []L3Test // those of the file that was compiled
		files []string
		firstTest int
	}

	// L3Test is a test of the file: its line, its source line and its fuel (0 when it states none).
	L3Test struct {
		Line int
		Fuel int64
	}

	l3Unit struct {
		path string
		std bool
		decls Value
	}

	l3Build struct {
		stages Stages
		load Loader
		done map[string]bool // false while a file's uses are being loaded
		units []l3Unit
	}
)

// The constructors of ast.l2's Decl, by tag.
const (
	declUse = 0
	declTest = 4
)

// TestFuel is the fuel of a test that states none.
const TestFuel = 10_000_000

const lineFiles = 1_000_000

var (
	l3StageNames = []string{"lex", "parse", "check", "lower"}

	//go:embed testdata/l3seed.p10
	l3seed []byte

	// L3Stages are the stages of the L3 compiler, from the seed built into the program.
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

// CompileL3Stages compiles the L3 compiler's sources, under root, with the L2 compiler, and gives them as one file.
func CompileL3Stages(l2 Stages, root string) ([]byte, error) {
	c := NewCompiler(l2, FileLoader(root))

	var out []byte

	for _, name := range l3StageNames {
		compiled, err := c.Compile("compiler/" + name + ".l2")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		// The stages' inputs are made by the stage before, so they are not checked.
		b, err := EncodeProgram(compiled.Unchecked)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		out = binary.AppendUvarint(out, uint64(len(b)))
		out = append(out, b...)
	}

	return out, nil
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

func (b *l3Build) parse(text string) (Value, error) {
	v, err := pipeSource(text)
	if err != nil {
		return nil, err
	}

	if v, err = stageResult(b.stages, "lex", v); err != nil {
		return nil, err
	}

	return stageResult(b.stages, "parse", v)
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

	decls, err := b.parse(text)
	if err != nil {
		return fmt.Errorf("%s.l3: %w", path, err)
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
		}
	}

	b.done[path] = true
	b.units = append(b.units, l3Unit{
		path: path,
		std: stdErr == nil,
		decls: decls,
	})

	return nil
}

func boolValue(b bool) Value {
	if b {
		return Small(1)
	}

	return Small(0)
}

// CompileL3 compiles the program whose file is at path (ending .l3), reading with load the files it uses. lift is the L2 compiler's stages.
func CompileL3(stages, l2 Stages, load Loader, path string) (*L3Compiled, error) {
	b := &l3Build{
		stages: stages,
		load: load,
		done: map[string]bool{},
	}

	name, ok := strings.CutSuffix(path, ".l3")
	if !ok {
		return nil, fmt.Errorf("%s does not end in .l3", path)
	}

	if err := b.file(name, ""); err != nil {
		return nil, err
	}

	c := &L3Compiled{}
	units := make([]Value, len(b.units))

	for i, u := range b.units {
		p, err := pipeSource(u.path)
		if err != nil {
			return nil, err
		}

		c.files = append(c.files, u.path+".l3")
		units[i] = &Con{
			Tag: 0,
			Payload: tuple(p, boolValue(u.std), u.decls),
		}

		for d := u.decls; d != NIL; d = d.(*Cell).Tail {
			con := d.(*Cell).Head.(*Con)

			if con.Tag != declTest {
				continue
			}

			if i < len(b.units)-1 {
				c.firstTest++
				continue
			}

			// ⟨expression fuel position⟩
			rest := con.Payload.(*Cell).Tail.(*Cell)
			c.Tests = append(c.Tests, L3Test{
				Line: int(rest.Tail.(Small)) / 100000,
				Fuel: int64(rest.Head.(Small)),
			})
		}
	}

	checked, err := stageResult(stages, "check", pipeList(units))
	if err != nil {
		return nil, err
	}

	// Checked is one constructor: ⟨definitions main tests⟩.
	parts := checked.(*Con).Payload.(*Cell)
	c.HasMain = parts.Tail.(*Cell).Head.(Small) >= 0

	code, err := stageRun(stages, "lower", checked)
	if err != nil {
		return nil, err
	}

	lifted, err := stageRun(l2, "lift", tuple(Small(0), code))
	if err != nil {
		return nil, err
	}

	m, err := ModuleOf(lifted, nil)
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

// Test runs the i'th test of the file. It passes when the outcome is the value 1, True.
func (c *L3Compiled) Test(i int) Outcome {
	fuel := c.Tests[i].Fuel
	if fuel == 0 {
		fuel = TestFuel
	}

	return Run(c.Program, &Cell{
		Head: Small(c.firstTest + i),
		Tail: NIL,
	}, fuel)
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
