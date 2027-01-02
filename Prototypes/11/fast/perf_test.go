package fast

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The benchmarks of the machine: the programs of ../l3/bench/, the word counter, the JSON printer and the compiler compiling itself.
//
//	P11_BENCH=. go test -count=1 -run 'Perf$' -v          # all of them; the value is a regular expression of names
//
// Each is run in a process of its own, so that its peak memory is its own: the program is compiled there from a cache that is filled first, then run once uncounted and P11_BENCH_RUNS times (5). Time is the median and the least of those, allocations are the mean, and the peak is the most memory the process had, which GOGC moves.

const l3Bench = "../l3/bench"

type perfCase struct {
	name string
	// dir and file are the program, and input and want its standard input and output. The compiler compiling itself has none.
	dir, file string
	input func() []byte
	want string
}

var perfCases = []perfCase{
	{
		name: "self",
	},
	{
		name: "words",
		dir: l3Programs,
		file: "words.l3",
		input: wordsInput,
	},
	{
		name: "json",
		dir: l3Programs,
		file: "json.l3",
		input: jsonInput,
	},
	bench("fib", "832040"),
	bench("deep", "200001000000"),
	bench("loop", "7313095"),
	bench("alloc", "676760"),
	bench("maps", "1687948"),
	bench("bytes", "747480"),
	bench("integers", "1125001766731"),
	bench("closures", "212196000"),
	bench("switch", "-71000"),
	bench("sort", "352750"),
	bench("text", "5279780"),
	bench("partial", "1080"),
	bench("walk", "2170880"),
}

func bench(name, want string) perfCase {
	return {
		name: name,
		dir: l3Bench,
		file: name + ".l3",
		want: want,
	}
}

// prepare gives what one run of the case does. cache is where its program is kept.
func (p perfCase) prepare(cache string) (func() error, error) {
	if p.file == "" {
		stages, err := SeedStages()
		if err != nil {
			return nil, err
		}

		return func() error {
			_, err := selfSeed(stages, l3Compiler)

			return err
		}, nil
	}

	id, err := CompilerID()
	if err != nil {
		return nil, err
	}

	c, err := CompileCached(&Cache{
		Dir: cache,
	}, id, FileLoader(p.dir), p.file)
	if err != nil {
		return nil, err
	}

	var input []byte

	if p.input != nil {
		input = p.input()
	}

	return func() error {
		var out bytes.Buffer

		a, err := c.Act(nil, bytes.NewReader(input), &out, nil)

		switch {
		case err != nil:
			return err
		case a.Outcome.Status != "value" || a.Failed:
			return fmt.Errorf("%s %s %s", a.Outcome.Status, a.Outcome.Message, a.Why)
		case p.want != "" && out.String() != p.want:
			return fmt.Errorf("wrote %q, not %q", out.String(), p.want)
		}

		return nil
	}, nil
}

// child runs a case and prints what it measured.
func (p perfCase) child(t *testing.T, runs int) {
	run, err := p.prepare(os.Getenv("P11_BENCH_CACHE"))
	if err != nil {
		t.Fatal(err)
	}

	if err := run(); err != nil {
		t.Fatal(err)
	}

	var before, after runtime.MemStats

	times := make([]time.Duration, runs)

	runtime.GC()
	runtime.ReadMemStats(&before)

	for i := range times {
		start := time.Now()

		if err := run(); err != nil {
			t.Fatal(err)
		}

		times[i] = time.Since(start)
	}

	runtime.ReadMemStats(&after)
	slices.Sort(times)
	fmt.Println("PERF", times[runs/2].Nanoseconds(), times[0].Nanoseconds(), (after.Mallocs-before.Mallocs)/uint64(runs), (after.TotalAlloc-before.TotalAlloc)/uint64(runs), (after.NumGC-before.NumGC)/uint32(runs))
}

func TestPerf(t *testing.T) {
	pattern := os.Getenv("P11_BENCH")
	if pattern == "" {
		t.Skip("set P11_BENCH to a regular expression of names, such as .")
	}

	runs := 5

	if n, err := strconv.Atoi(os.Getenv("P11_BENCH_RUNS")); err == nil && n > 0 {
		runs = n
	}

	if name := os.Getenv("P11_BENCH_CASE"); name != "" {
		for _, p := range perfCases {
			if p.name == name {
				p.child(t, runs)
			}
		}

		return
	}

	wanted := regexp.MustCompile(pattern)
	cache := filepath.Join(t.TempDir(), "cache")

	t.Logf("%-10s %9s %9s %10s %9s %6s %9s", "name", "median s", "least s", "M allocs", "MB", "GCs", "peak MB")

	for _, p := range perfCases {
		if !wanted.MatchString(p.name) {
			continue
		}

		if p.file != "" {
			if _, err := p.prepare(cache); err != nil {
				t.Fatal(p.name, err)
			}
		}

		cmd := exec.Command(os.Args[0], "-test.run=^TestPerf$")
		cmd.Env = append(os.Environ(), "P11_BENCH_CASE="+p.name, "P11_BENCH_CACHE="+cache)
		out, err := cmd.CombinedOutput()

		if err != nil {
			t.Fatal(p.name, ": ", err, "\n", string(out))
		}

		var median, least, allocs, allocated, collections int64

		at := strings.Index(string(out), "PERF ")
		if at < 0 {
			t.Fatal(p.name, ": ", string(out))
		}

		if _, err := fmt.Sscan(string(out)[at+len("PERF "):], &median, &least, &allocs, &allocated, &collections); err != nil {
			t.Fatal(p.name, ": ", err)
		}

		peak := cmd.ProcessState.SysUsage().(*syscall.Rusage).Maxrss

		t.Logf("%-10s %9.3f %9.3f %10.2f %9.0f %6d %9.0f", p.name, float64(median)/1e9, float64(least)/1e9, float64(allocs)/1e6, float64(allocated)/1e6, collections, float64(peak)/1024)
	}
}
