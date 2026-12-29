package fast

import (
	"path/filepath"
	"strings"
	"testing"
)

// BenchmarkBuild compiles the compiler's sources and the library, as Prototype 8's does: each file on its own, so an import is compiled again by each file that imports it.
func BenchmarkBuild(b *testing.B) {
	stages := testStages(b)

	var paths []string

	for _, dir := range []string{"boot", "lib"} {
		files, err := filepath.Glob(programsRoot + dir + "/*.l2")
		if err != nil {
			b.Fatal(err)
		}

		for _, f := range files {
			paths = append(paths, strings.TrimPrefix(f, programsRoot))
		}
	}

	for b.Loop() {
		for _, p := range paths {
			if _, err := NewCompiler(stages, FileLoader(programsRoot)).Compile(p); err != nil {
				b.Fatal(p, err)
			}
		}
	}

	b.ReportMetric(float64(len(paths)), "files")
}
