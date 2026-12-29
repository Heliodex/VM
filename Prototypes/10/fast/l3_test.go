package fast

import (
	"path/filepath"
	"strings"
	"testing"
)

const l3Programs = "../l3/programs/"

func compileL3(t *testing.T, load Loader, path string) (*L3Compiled, error) {
	t.Helper()

	stages, err := L3Stages()
	if err != nil {
		t.Fatal(err)
	}

	return CompileL3(stages, testStages(t), load, path)
}

// files is a loader of the texts of a map.
func files(texts map[string]string) Loader {
	return func(path string) (string, bool) {
		s, ok := texts[path]

		return s, ok
	}
}

// Every test of every L3 program file passes. A file in a folder of its own is read with that folder as the root.
func TestL3Programs(t *testing.T) {
	var paths []string

	for _, pattern := range []string{"*.l3", "*/*.l3"} {
		found, err := filepath.Glob(l3Programs + pattern)
		if err != nil {
			t.Fatal(err)
		}

		paths = append(paths, found...)
	}

	if len(paths) == 0 {
		t.Fatal("no L3 programs")
	}

	for _, path := range paths {
		t.Run(strings.TrimPrefix(path, l3Programs), func(t *testing.T) {
			dir, name := filepath.Split(path)

			c, err := compileL3(t, FileLoader(dir), name)
			if err != nil {
				t.Fatal(err)
			}

			for i, test := range c.Tests {
				if o := c.Test(i); !Passed(o) {
					t.Errorf("line %d: the test does not pass: %s %s", test.Line, o.Status, o.Message)
				}
			}
		})
	}
}
