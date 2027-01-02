// Command dump compiles the benchmarks of ../../l3/bench to the machine's binary
// format, runs each on the Go machine and times it: the reference for the spikes.
//
//	go run ./blood/spikes/dump OUTDIR [runs]     (from Prototypes/11)
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"proto11/fast"
	"proto11/fast/machine"
)

// show writes a value as the spikes do, without recursion on lists.
func show(b *strings.Builder, v machine.Value) {
	switch x := v.(type) {
	case machine.Small:
		fmt.Fprint(b, int64(x))
	case machine.Bytes:
		b.WriteString(strconv.Quote(string(x)))
	default:
		items, ok := machine.Items(v)
		if !ok {
			fmt.Fprintf(b, "?%T", v)
			return
		}
		b.WriteByte('[')
		for i, it := range items {
			if i > 0 {
				b.WriteByte(' ')
			}
			show(b, it)
		}
		b.WriteByte(']')
	}
}

func main() {
	out := os.Args[1]
	runs := 5
	if len(os.Args) > 2 {
		runs, _ = strconv.Atoi(os.Args[2])
	}
	debug.SetGCPercent(200) // as p11 does
	stages, err := fast.SeedStages()
	if err != nil {
		panic(err)
	}
	names, _ := filepath.Glob("l3/bench/*.l3")
	for _, path := range names {
		name := strings.TrimSuffix(filepath.Base(path), ".l3")
		c, err := fast.Compile(stages, fast.FileLoader(filepath.Dir(path)), filepath.Base(path))
		if err != nil {
			panic(err)
		}
		if err := os.WriteFile(filepath.Join(out, name+".p11"), machine.EncodeProgram(c.Program), 0o644); err != nil {
			panic(err)
		}
		best := time.Hour
		var o machine.Outcome
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for range runs {
			runtime.GC()
			start := time.Now()
			o = machine.Run(c.Program, machine.Limits{}, machine.BlockOf(machine.Small(-1), machine.Bytes("")))
			best = min(best, time.Since(start))
		}
		runtime.ReadMemStats(&after)
		var s strings.Builder
		show(&s, o.Value)
		fmt.Printf("%-9s %8.1f ms %7d MB alloc  %s %s\n", name, float64(best.Microseconds())/1000,
			(after.TotalAlloc-before.TotalAlloc)/uint64(runs)>>20, o.Status, s.String()+o.Message)
	}
}
