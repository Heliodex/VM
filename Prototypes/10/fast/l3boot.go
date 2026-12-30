package fast

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Building the L3 compiler. p10 compiles L3 with the compiler written in L3 (../l3/compiler3/), from a seed: its four stages, each a program of its own, which that same seed compiles their sources into.
//
// A stage is not a program a user could write: its entry is not main but a pub function of its file, of any type. Only the functions here can name one.

const (
	// The constructor of ast.l2's Decl for a definition, by tag.
	declDef = 3
	// The fields of ast.l2's Def that are read here, by their number among its defFields.
	defPub = 0
	defName = 1
	defParams = 4
	defAt = 6
	defFields = 7
)

// l3SelfSeed compiles the compiler written in L3, under root, with these stages, and gives it as a seed. l2 is the L2 compiler's stages, for lift.
func l3SelfSeed(stages, l2 Stages, root string) ([]byte, error) {
	var out []byte

	for _, name := range l3StageNames {
		p, err := l3Entry(stages, l2, FileLoader(root), name+".l3", name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		b, err := EncodeProgram(p)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		out = binary.AppendUvarint(out, uint64(len(b)))
		out = append(out, b...)
	}

	return out, nil
}

// l3Entry compiles the file at path, and those it uses, into a program that is its pub function of this name, which takes one argument. It is run as a stage is.
func l3Entry(stages, l2 Stages, load Loader, path, name string) (*Program, error) {
	b := &l3Build{
		stages: func() (Stages, error) {
			return stages, nil
		},
		load: load,
		done: map[string]bool{},
	}

	units, err := b.fileUnits(path)
	if err != nil {
		return nil, err
	}

	// The file compiled is the last of them.
	line, err := definitionLine(b.units[len(b.units)-1].decls, len(b.units)-1, name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	checked, err := stageResult(stages, "check", pipeList(units))
	if err != nil {
		return nil, err
	}

	code, err := stageRun(stages, "lower", checked)
	if err != nil {
		return nil, err
	}

	// The definitions are numbered in the checker's order, each with the line it is on.
	number, found := 0, -1

	for _, d := range listItems(checked.(*Con).Payload.(*Cell).Head) {
		if d.(*Cell).Tail == Small(line) {
			if found >= 0 {
				return nil, fmt.Errorf("%s: more than one definition is on the line of %s", path, name)
			}

			found = number
		}

		number++
	}

	if found < 0 {
		return nil, fmt.Errorf("%s: the checker gave no definition of %s", path, name)
	}

	// The lowered code is one mutual group, ⟨members body⟩, and its body is the variable for the member that the program is. The last member is variable 0.
	group := code.(*Con)
	parts := group.Payload.(*Cell)
	body := parts.Tail.(*Con)
	named := &Con{
		Tag: group.Tag,
		Payload: tuple(parts.Head, &Con{
			Tag: body.Tag,
			Payload: Small(len(listItems(parts.Head)) - 1 - found),
		}),
	}

	lifted, err := stageRun(l2, "lift", tuple(Small(0), named))
	if err != nil {
		return nil, err
	}

	m, err := ModuleOf(lifted, nil)
	if err != nil {
		return nil, err
	}

	return Link(m, nil)
}

// definitionLine is the line that the checker gives the pub function of this name among a file's declarations. file is the file's number among those checked together.
func definitionLine(decls Value, file int, name string) (int, error) {
	for _, d := range listItems(decls) {
		con := d.(*Con)
		if con.Tag != declDef {
			continue
		}

		var fields [defFields]Value

		// Def has one constructor.
		rest := con.Payload.(*Con).Payload

		for i := range defFields - 1 {
			cell := rest.(*Cell)
			fields[i], rest = cell.Head, cell.Tail
		}

		fields[defFields-1] = rest

		if pipeText(fields[defName]) != name {
			continue
		}

		switch {
		case fields[defPub] == Small(0):
			return 0, fmt.Errorf("%s is not pub", name)
		case len(listItems(fields[defParams])) != 1:
			return 0, fmt.Errorf("%s is not written with one parameter", name)
		}

		// A position is the line, then the column in five digits.
		return file*lineFiles + int(fields[defAt].(Small))/100000, nil
	}

	return 0, errors.New("there is no definition of " + name)
}
