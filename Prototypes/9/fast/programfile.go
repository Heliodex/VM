package fast

import (
	"fmt"
	"strconv"
	"strings"
)

type (
	// The L2 program file (as in Prototype 8): four sections, separated by three lines that hold only ---. The first is a header, the second the imports (name = path), the third the program, and the fourth the tests. A test is an input, =>, an output, and fuel; it may span lines that start with a space or a tab.
	//
	// The program section is text, as the file has it: the compiler lays it out (a file named .l2 is indented).

	// ProgramImport is an import: its name in the program, and the path of its file.
	ProgramImport struct {
		Line int
		Name, File string
	}

	// ProgramTest is a test: its input and its output (expressions of the program), its fuel, and its outcome: value, error, out_of_fuel or not_data (TestStatus).
	ProgramTest struct {
		Line int
		Input, Output, Outcome string
		Fuel int64
	}

	// ProgramFile is a program file split into its sections.
	ProgramFile struct {
		Header string
		Imports []ProgramImport
		ProgramLine int // the line of the file the program starts on
		Program string
		Tests []ProgramTest
	}
)

// parseProgramImport reads name = path.
func parseProgramImport(text string, line int) (ProgramImport, error) {
	name, file, ok := strings.Cut(text, "=")
	name = strings.TrimSpace(name)
	file = strings.TrimSpace(file)

	if !ok || name == "" || file == "" || strings.ContainsAny(name+file, " \t") {
		return {}, fmt.Errorf("line %d: an import is name = path, but this is %s", line, text)
	}

	if why := unbindable(name); why != "" {
		return ProgramImport{}, fmt.Errorf("line %d: %s %s", line, name, why)
	}

	return {
		Line: line,
		Name: name,
		File: file,
	}, nil
}

// unbindable is why a name cannot be bound, or "". An import binds its name, so it is refused as a let of it is (../l2/programs/boot: checkBinder in the desugarer, letNameOk in the parser).
func unbindable(name string) string {
	switch name {
	case "+", "-", "*", "/", "%", "<", "=", "@", "head", "tail", "fst", "snd", "fix":
		return "is a primitive, and cannot be bound"
	case "fn", "let", "letrec", "if", "match", "cond", "with", "check", "untyped", "type", "_", "~":
		return "cannot be bound"
	}

	if name[0] >= 'A' && name[0] <= 'Z' {
		return "is a constructor, and cannot be bound"
	}

	return ""
}

// parseProgramTest reads input => output fuel n.
func parseProgramTest(text string, line int) (ProgramTest, error) {
	before, after, ok := strings.Cut(text, " => ")
	if !ok {
		return {}, fmt.Errorf("line %d: a test needs => between its input and its output", line)
	}

	input := strings.TrimSpace(before)
	rest := after
	before0, after0, ok0 := strings.Cut(rest, " fuel ")

	if !ok0 {
		return {}, fmt.Errorf("line %d: a test needs fuel and a number of steps after its output", line)
	}

	output := strings.TrimSpace(before0)
	fuelText := strings.TrimSpace(after0)
	fuel, err := strconv.ParseInt(fuelText, 10, 64)

	if err != nil || fuel <= 0 {
		return {}, fmt.Errorf("line %d: fuel must be a whole number above zero, not %s", line, fuelText)
	}

	test := ProgramTest{
		Line: line,
		Input: input,
		Output: output,
		Outcome: "value",
		Fuel: fuel,
	}

	switch output {
	case "error", "not_data", "out_of_fuel":
		test.Outcome = output
		test.Output = ""
	}

	return test, nil
}

// ParseProgramFile splits a program file into its sections.
func ParseProgramFile(text string) (*ProgramFile, error) {
	raw := strings.Split(text+"\n", "\n")
	lines := make([]string, len(raw))

	for i, l := range raw {
		lines[i] = strings.TrimSuffix(l, "\r")
	}

	var separators []int

	for i, l := range lines {
		if strings.TrimSpace(l) == "---" {
			separators = append(separators, i)
		}
	}

	if len(separators) != 3 {
		return nil, fmt.Errorf("a program file has four sections, separated by three lines of ---, but this one has %d such lines", len(separators))
	}

	first, second, third := separators[0], separators[1], separators[2]
	file := &ProgramFile{
		Header: strings.Join(lines[:first], "\n"),
	}
	seen := map[string]bool{}

	for i := first + 1; i < second; i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}

		imp, err := parseProgramImport(line, i+1)
		if err != nil {
			return nil, err
		}

		if seen[imp.Name] {
			return nil, fmt.Errorf("line %d: %s is imported twice", i+1, imp.Name)
		}

		seen[imp.Name] = true
		file.Imports = append(file.Imports, imp)
	}

	// A test starts on a line of its own; the lines after it that start with a space or a tab continue it.
	for i := third + 1; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}

		parts := []string{lines[i]}
		start := i
		i++

		for i < len(lines) && strings.TrimSpace(lines[i]) != "" && (lines[i][0] == ' ' || lines[i][0] == '\t') {
			parts = append(parts, lines[i])
			i++
		}

		test, err := parseProgramTest(strings.Join(parts, "\n"), start+1)
		if err != nil {
			return nil, err
		}

		file.Tests = append(file.Tests, test)
	}

	file.ProgramLine = second + 2
	file.Program = strings.Join(lines[second+1:third], "\n")

	return file, nil
}
