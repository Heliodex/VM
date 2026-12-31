package fast

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"strings"

	"proto11/fast/machine"
)

// Finding the files a program is made of, and parsing them.
type (
	// Loader gives the text of a file by its path, and false when there is none.
	Loader func(path string) (string, bool)

	// unit is a file that is loaded.
	unit struct {
		path string
		std bool
		decls machine.Value
		key string // of the declarations: the compiler and the text
		uses []string
	}

	// openFile is a file whose uses are being loaded: the declarations still to be looked at are rest.
	openFile struct {
		unit unit
		rest []machine.Value
	}
)

// The constructors of ast.l3's Decl for a use, by tag, and the number of its values.
const (
	declUse = 0
	useValues = 3
)

//go:embed std/*.l3
var stdFiles embed.FS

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

// parse gives a file's declarations, and the key they are kept under. A file that does not parse is not kept.
func (b *build) parse(text string) (machine.Value, string, error) {
	var key string

	if b.cache != nil {
		key = b.key("l3 file", text)

		if v, ok := b.cache.getValue(key); ok {
			return v, key, nil
		}
	}

	stages, err := b.stages()
	if err != nil {
		return nil, "", err
	}

	v, err := strOf(text)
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
		b.cache.putValue(key, v)
	}

	return v, key, nil
}

// open reads and parses a file, and the prelude before it. It gives nil for a file that is loaded.
func (b *build) open(path, name string) (*openFile, error) {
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

	o := &openFile{
		unit: {
			path: path,
			std: stdErr == nil,
			decls: decls,
			key: key,
		},
		rest: listOf(decls),
	}

	if path != "prelude" {
		o.unit.uses = []string{"prelude"}
	}

	return o, nil
}

// file loads a file and, before it, those it uses. path has no .l3. The files whose uses are being loaded are kept in a slice, not on Go's stack, so a chain of them of any length can be loaded.
func (b *build) file(path, name string) error {
	var files []*openFile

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

		for len(f.rest) > 0 {
			decl := f.rest[0]
			f.rest = f.rest[1:]

			if tag, _ := tagOf(decl); tag != declUse {
				continue
			}

			used := textOf(valuesOf(decl, useValues)[0])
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

// loadAll loads the file at path (ending .l3) and those it uses, and gives them as the checker takes them.
func (b *build) loadAll(path string) (machine.Value, error) {
	name, ok := strings.CutSuffix(path, ".l3")
	if !ok {
		return nil, fmt.Errorf("%s does not end in .l3", path)
	}

	if err := b.file(name, ""); err != nil {
		return nil, err
	}

	units := make([]machine.Value, len(b.units))

	for i, u := range b.units {
		p, err := strOf(u.path)
		if err != nil {
			return nil, err
		}

		// ast.l3's Unit.
		units[i] = record(p, machine.Bool(u.std), u.decls)
	}

	return machine.ListOf(units...), nil
}
