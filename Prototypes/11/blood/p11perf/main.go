// Command p11perf times the Go p11 and the Blood one as commands: the median wall time and the largest peak resident memory of some runs of each case.
//
// From Prototypes/11, with the binaries built as ../p11diff says:
//
//	go run ./blood/p11perf -go /tmp/p11go -blood /tmp/p11b
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

var (
	goBinary    = flag.String("go", "", "the Go p11")
	bloodBinary = flag.String("blood", "", "the Blood p11")
	runs        = flag.Int("runs", 7, "runs of each case")
)

func measure(binary, cache string, args []string) (time.Duration, int64) {
	var (
		times []time.Duration
		peak  int64
	)

	for range *runs {
		cmd := exec.Command(binary, args...)
		cmd.Env = append(os.Environ(), "XDG_CACHE_HOME="+cache)
		began := time.Now()
		// A case may fail: what it writes and how it ends are p11diff's matter.
		_ = cmd.Run()
		times = append(times, time.Since(began))

		if cmd.ProcessState == nil {
			panic("did not run: " + binary)
		}

		peak = max(peak, cmd.ProcessState.SysUsage().(*syscall.Rusage).Maxrss)
	}

	slices.Sort(times)

	return times[len(times)/2], peak / 1024
}

func main() {
	flag.Parse()

	dir, err := os.MkdirTemp("", "p11perf-*")
	if err != nil {
		panic(err)
	}

	defer os.RemoveAll(dir)

	small := filepath.Join(dir, "ok.l3")

	if err := os.WriteFile(small, []byte("test 1 == 1\n"), 0o600); err != nil {
		panic(err)
	}

	cases := []struct {
		name string
		args []string
	}{
		{"help", []string{"-h"}},
		{"one test, nothing kept", []string{"-nocache", small}},
		{"one test, all kept", []string{small}},
		{"json tests, nothing kept", []string{"-nocache", "l3/programs/json.l3"}},
		{"json tests, all kept", []string{"l3/programs/json.l3"}},
		{"core tests, nothing kept", []string{"-nocache", "l3/programs/core.l3"}},
		{"core tests, all kept", []string{"l3/programs/core.l3"}},
		{"props tests, nothing kept", []string{"-nocache", "l3/programs/props.l3"}},
		{"game tests, nothing kept", []string{"-nocache", "l3/programs/game.l3"}},
		{"interp tests, nothing kept", []string{"-nocache", "l3/programs/interp.l3"}},
		{"markdown tests, nothing kept", []string{"-nocache", "l3/programs/markdown.l3"}},
		{"check.l3 (the checker), nothing kept", []string{"-nocache", "l3/compiler/check.l3"}},
		{"check.l3, all kept", []string{"l3/compiler/check.l3"}},
		{"main of fib", []string{"-nocache", "l3/bench/fib.l3", ""}},
		{"main of loop", []string{"-nocache", "l3/bench/loop.l3", ""}},
		{"fmt-check of the checker", []string{"-fmt-check", "l3/compiler/check.l3"}},
	}

	fmt.Println("| | Go ms | Blood ms | Go MB | Blood MB |\n| --- | ---: | ---: | ---: | ---: |")

	for i, c := range cases {
		var (
			took [2]time.Duration
			mb   [2]int64
		)

		for j, binary := range []string{*goBinary, *bloodBinary} {
			cache := filepath.Join(dir, fmt.Sprintf("cache-%d-%d", i, j))
			// What is kept is kept before it is measured.
			warm := exec.Command(binary, c.args...)
			warm.Env = append(os.Environ(), "XDG_CACHE_HOME="+cache)
			_ = warm.Run()

			took[j], mb[j] = measure(binary, cache, c.args)
		}

		ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

		fmt.Printf("| %s | %.1f | %.1f | %d | %d |\n", c.name, ms(took[0]), ms(took[1]), mb[0], mb[1])
	}
}
