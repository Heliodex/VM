package fast

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// BenchmarkBuild compiles the compiler's own sources and the standard library, as they are now, with the seed. It reports each stage's steps and time for one whole build, imports included (a library is compiled again by each file that imports it, as in a real build).
//
//	go test -run '^$' -bench Build -benchtime 5x
func BenchmarkBuild(b *testing.B) {
	const root = "../l2/programs/"

	stages, err := SeedStages()
	if err != nil {
		b.Fatal(err)
	}

	var lines int

	sources := map[string]string{}

	for _, dir := range []string{"boot", "lib"} {
		paths, err := filepath.Glob(root + dir + "/*.l2")
		if err != nil || len(paths) == 0 {
			b.Fatalf("no sources in %s", dir)
		}

		for _, path := range paths {
			text, err := os.ReadFile(path)
			if err != nil {
				b.Fatal(err)
			}

			sources[path] = string(text)
			lines += strings.Count(string(text), "\n")
		}
	}

	steps := map[string]int64{}
	times := map[string]time.Duration{}
	stageHook = func(stage string, n int64, d time.Duration) {
		steps[stage] += n
		times[stage] += d
	}

	defer func() {
		stageHook = nil
	}()

	for load := FileLoader(root); b.Loop(); {
		for path, text := range sources {
			if _, err := stages.Compile(text, path, load); err != nil {
				b.Fatalf("%s: %v", path, err)
			}
		}
	}

	n := float64(b.N)

	var total int64

	for _, stage := range []string{"layout", "lex", "parse", "check", "desugar"} {
		total += steps[stage]

		b.ReportMetric(float64(steps[stage])/n/1e6, stage+"-Msteps")
		b.ReportMetric(float64(times[stage].Milliseconds())/n, stage+"-ms")
	}

	b.ReportMetric(float64(total)/n/1e6, "total-Msteps")
	b.ReportMetric(float64(lines), "lines")
}
