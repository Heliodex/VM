package fast

import "testing"
import "path/filepath"
import "strings"

// TestPrograms runs every test of the program files: each input and output is evaluated with the file's declarations, the program is run on the input, and it must give the output.
func TestPrograms(t *testing.T) {
	t.Parallel()

	stages := testStages(t)
	load := FileLoader(programsRoot)

	var paths []string

	for _, pattern := range []string{"*.l2", "boot/*.l2", "lib/*.l2", "forth/*.l2", "json/*.l2", "words/*.l2"} {
		files, err := filepath.Glob(programsRoot + pattern)
		if err != nil {
			t.Fatal(err)
		}

		for _, f := range files {
			paths = append(paths, strings.TrimPrefix(f, programsRoot))
		}
	}

	var total int

	for _, path := range paths {
		text, _ := load(path)

		file, err := ParseProgramFile(text)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}

		// A library has no tests, and its value need not be a program.
		if len(file.Tests) == 0 {
			continue
		}

		c, err := NewCompiler(stages, load).Compile(path)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}

		for _, test := range file.Tests {
			total++

			input, err := c.Eval(test.Input)
			if err != nil {
				t.Errorf("%s:%d: the input %s: %v", path, test.Line, test.Input, err)
				continue
			}

			if test.Outcome != "value" {
				if out := Run(c.Program, input, test.Fuel); TestStatus(out) != test.Outcome {
					t.Errorf("%s:%d: the program is %s, not %s: %s", path, test.Line, TestStatus(out), test.Outcome, out.Message)
				}

				continue
			}

			want, err := c.Eval(test.Output)
			if err != nil {
				t.Errorf("%s:%d: the output %s: %v", path, test.Line, test.Output, err)
				continue
			}

			if out := Run(c.Program, input, test.Fuel); out.Status != "value" {
				t.Errorf("%s:%d: the program is %s: %s", path, test.Line, out.Status, out.Message)
			} else if same, msg := deepEqual(out.Value, want); !same {
				t.Errorf("%s:%d: the program does not give %s %s", path, test.Line, test.Output, msg)
			}
		}
	}

	t.Logf("%d tests of %d program files", total, len(paths))
}
