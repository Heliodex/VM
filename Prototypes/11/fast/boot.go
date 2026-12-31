package fast

import (
	"encoding/binary"
	"errors"
	"fmt"

	"proto11/fast/machine"
)

// Building the compiler. p11 compiles L3 with the compiler written in L3 (../l3/compiler/), from a seed: its five stages, each a program of its own, which that same seed compiles their sources into.
//
// A stage is not a program a user could write: its entry is not main but a pub function of its file, of any type. Only the functions here can name one.
const (
	// The constructor of ast.l3's Decl for a definition, by tag.
	declDef = 3
	// The fields of ast.l3's Def that are read here, by their number among its defFields.
	defPub = 0
	defName = 1
	defParams = 4
	defAt = 6
	defFields = 7
)

// definitionLine is the line that the checker gives the pub function of this name among a file's declarations. file is the file's number among those checked together.
func definitionLine(decls machine.Value, file int, name string) (int, error) {
	for _, d := range listOf(decls) {
		if tag, _ := tagOf(d); tag != declDef {
			continue
		}

		// Def is a record.
		fields := fieldsOf(valuesOf(d, 1)[0], defFields)
		if textOf(fields[defName]) != name {
			continue
		}

		switch {
		case fields[defPub] == machine.Small(0):
			return 0, fmt.Errorf("%s is not pub", name)
		case len(listOf(fields[defParams])) != 1:
			return 0, fmt.Errorf("%s is not written with one parameter", name)
		}

		return file*lineFiles + numberOf(fields[defAt])/positionLines, nil
	}

	return 0, errors.New("there is no definition of " + name)
}

// entryProgram compiles the file at path, and those it uses, into a program that is its pub function of this name, which takes one argument. It is run as a stage is.
func entryProgram(stages Stages, load Loader, path, name string) (p *machine.Program, err error) {
	defer recoverShape(&err)

	b := &build{
		stages: func() (Stages, error) {
			return stages, nil
		},
		load: load,
		done: {},
	}

	units, err := b.loadAll(path)
	if err != nil {
		return nil, err
	}

	// The file compiled is the last of them.
	line, err := definitionLine(b.units[len(b.units)-1].decls, len(b.units)-1, name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	checked, err := stageResult(stages, "check", units)
	if err != nil {
		return nil, err
	}

	code, err := stageRun(stages, "lower", checked)
	if err != nil {
		return nil, err
	}

	// The definitions are numbered in the checker's order, each with the line it is on.
	number, found := 0, -1

	for _, d := range listOf(fieldsOf(checked, checkedFields)[0]) {
		if fieldsOf(d, 2)[1] == machine.Small(line) {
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

	// The lowered code is one mutual group of its members and its body, and the body is the variable for the member that the program is. The last member is variable 0.
	group, _ := tagOf(code)
	parts := valuesOf(code, 2)
	body, _ := tagOf(parts[1])
	named := ctor(group, parts[0], ctor(body, machine.Small(len(listOf(parts[0]))-1-found)))

	lifted, err := stageRun(stages, "lift", named)
	if err != nil {
		return nil, err
	}

	p, _, err = link(lifted)

	return p, err
}

// selfSeed compiles the compiler written in L3, under root, with these stages, and gives it as a seed.
func selfSeed(stages Stages, root string) ([]byte, error) {
	var out []byte

	for _, name := range stageNames {
		p, err := entryProgram(stages, FileLoader(root), name+".l3", name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		b := machine.EncodeProgram(p)
		out = append(binary.AppendUvarint(out, uint64(len(b))), b...)
	}

	return out, nil
}
