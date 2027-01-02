// Command diff compares the machine in Blood (../machine, run by ../run) with
// the Go machine (../../fast/machine). From Prototypes/11:
//
//	(cd blood/run && blood build -o /tmp/run)
//	go run ./blood/diff -run /tmp/run -random 20000        random programs
//	go run ./blood/diff -run /tmp/run -bench               the benchmarks' results and times
//
// -keep DIR leaves the programs there; -from N starts at program N of the seed; -stress runs the Blood machine with a collection after every allocation.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math/big"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"proto11/fast"
	"proto11/fast/machine"
)

// show writes a value as the Blood machine's `show` does.
func show(b *strings.Builder, v machine.Value) {
	switch x := v.(type) {
	case machine.Small:
		fmt.Fprint(b, int64(x))
	case *big.Int:
		b.WriteString(x.String())
	case machine.Bytes:
		b.WriteByte('<')
		for i := range len(x) {
			if i > 0 {
				b.WriteByte(' ')
			}
			fmt.Fprintf(b, "%02x", x[i])
		}
		b.WriteByte('>')
	case *machine.Fn:
		fmt.Fprintf(b, "fn %d", x.Def.Index)
		if len(x.Args) > 0 {
			b.WriteByte('(')
			for i, a := range x.Args {
				if i > 0 {
					b.WriteString(", ")
				}
				show(b, a)
			}
			b.WriteByte(')')
		}
	case *machine.Map:
		b.WriteByte('{')
		first := true
		x.Each(func(k, v machine.Value) bool {
			if !first {
				b.WriteString(", ")
			}
			first = false
			show(b, k)
			b.WriteString(": ")
			show(b, v)
			return true
		})
		b.WriteByte('}')
	default:
		items, ok := machine.Items(v)
		if !ok {
			panic(fmt.Sprintf("a value of no kind: %T", v))
		}
		b.WriteByte('[')
		for i, it := range items {
			if i > 0 {
				b.WriteString(", ")
			}
			show(b, it)
		}
		b.WriteByte(']')
	}
}

// read is a value as show writes one, without functions and maps.
func read(s string) machine.Value {
	var at int
	var value func() machine.Value
	value = func() machine.Value {
		for s[at] == ' ' || s[at] == ',' {
			at++
		}
		switch s[at] {
		case '[':
			at++
			var items []machine.Value
			for {
				for s[at] == ' ' || s[at] == ',' {
					at++
				}
				if s[at] == ']' {
					at++
					return machine.BlockOf(items...)
				}
				items = append(items, value())
			}
		case '<':
			end := strings.IndexByte(s[at:], '>') + at
			var data []byte
			for _, h := range strings.Fields(s[at+1 : end]) {
				n, _ := strconv.ParseUint(h, 16, 8)
				data = append(data, byte(n))
			}
			at = end + 1
			return machine.Bytes(data)
		}
		from := at
		for at < len(s) && s[at] != ',' && s[at] != ']' {
			at++
		}
		x, ok := new(big.Int).SetString(s[from:at], 10)
		if !ok {
			panic(s)
		}
		return machine.Integer(x)
	}
	return value()
}

// expect is the line that the Blood runner is to write, or "" when the outcome depends on a limit.
func expect(p *machine.Program, input string) string {
	var late atomic.Bool
	timer := time.AfterFunc(300*time.Millisecond, func() { late.Store(true) })
	defer timer.Stop()
	o := machine.Run(p, machine.Limits{Late: &late, Stack: 32 << 20}, read(input))
	switch o.Status {
	case "value":
		var b strings.Builder
		show(&b, o.Value)
		if b.Len() > 1<<20 {
			return ""
		}
		return "value\t" + b.String() + "\t"
	case "error":
		var at strings.Builder
		for _, d := range o.At {
			fmt.Fprintf(&at, "%d ", d.Index)
		}
		return "error\t" + o.Message + "\t" + at.String()
	}
	return ""
}

func benchmarks(run, dir string, runs int) bool {
	stages, err := fast.SeedStages()
	check(err)
	names, _ := filepath.Glob("l3/bench/*.l3")
	ok := true
	fmt.Printf("%-9s %10s %10s %7s\n", "", "Go ms", "Blood ms", "Go/Blood")
	for _, path := range names {
		name := strings.TrimSuffix(filepath.Base(path), ".l3")
		c, err := fast.Compile(stages, fast.FileLoader(filepath.Dir(path)), filepath.Base(path))
		check(err)
		file := filepath.Join(dir, name+".p11")
		check(os.WriteFile(file, machine.EncodeProgram(c.Program), 0o644))
		best := time.Hour
		var o machine.Outcome
		for range runs {
			runtime.GC()
			start := time.Now()
			o = machine.Run(c.Program, machine.Limits{}, machine.BlockOf(machine.Small(-1), machine.Bytes("")))
			best = min(best, time.Since(start))
		}
		var s strings.Builder
		show(&s, o.Value)
		cmd := exec.Command(run, file, "[-1, <>]", strconv.Itoa(runs))
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		check(err)
		cells := strings.Split(strings.TrimRight(string(out), "\n"), "\t")
		ns, err := strconv.ParseInt(cells[0], 10, 64)
		check(err)
		mark := ""
		if cells[1] != "value" || cells[2] != s.String() {
			mark, ok = "  DIFFERENT", false
		}
		fmt.Printf("%-9s %10.1f %10.1f %7.2f%s\n", name, float64(best.Microseconds())/1000, float64(ns)/1e6, float64(best)/float64(ns), mark)
	}
	return ok
}

func random(run, dir string, from, n int, seed uint64) bool {
	list, err := os.Create(filepath.Join(dir, "list"))
	check(err)
	w := bufio.NewWriter(list)
	var want []string
	var files []string
	kinds := map[string]int{}
	skipped := 0
	for i := from; len(want) < n; i++ {
		r := rand.New(rand.NewPCG(seed, uint64(i)))
		p, input := generate(r)
		data := machine.EncodeProgram(p)
		q, err := machine.DecodeProgram(data)
		check(err)
		e := expect(q, input)
		if e == "" {
			skipped++
			continue
		}
		kind, _, _ := strings.Cut(e, "\t")
		if kind == "error" {
			kind = "error: " + strings.Split(e, "\t")[1]
		}
		kinds[kind]++
		file := filepath.Join(dir, fmt.Sprintf("r%d.p11", i))
		check(os.WriteFile(file, data, 0o644))
		fmt.Fprintf(w, "%s\t%s\n", file, input)
		want = append(want, e)
		files = append(files, file+" "+input)
	}
	check(w.Flush())
	check(list.Close())
	cmd := exec.Command(run, filepath.Join(dir, "list"))
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if err != nil {
		at := min(len(got), len(files)-1)
		fmt.Println("the runner stopped:", err, "after", len(got), "near", files[at])
		return false
	}
	bad, limited := 0, 0
	for i, e := range want {
		if strings.HasPrefix(got[i], "timeout") || strings.HasPrefix(got[i], "host_limit") {
			limited++
			if limited <= 5 {
				fmt.Printf("limit: %s\n  Go:    %.200q\n  Blood: %.200q\n", files[i], e, got[i])
			}
			continue
		}
		if got[i] != e {
			bad++
			if bad <= 10 {
				fmt.Printf("%s\n  Go:    %.300q\n  Blood: %.300q\n", files[i], e, got[i])
			}
		}
	}
	fmt.Printf("%d programs (%d more left out, which met a limit in Go): %d differ, %d met a limit in Blood only\n", n, skipped, bad, limited)
	fmt.Printf("%d end in a value, %d in an error of %d kinds\n", kinds["value"], n-kinds["value"], len(kinds)-1)
	return bad == 0 && limited == 0
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	run := flag.String("run", "", "the built blood/run")
	count := flag.Int("random", 0, "how many random programs")
	bench := flag.Bool("bench", false, "the benchmarks")
	runs := flag.Int("runs", 5, "runs of each benchmark")
	seed := flag.Uint64("seed", 1, "seed of the random programs")
	from := flag.Int("from", 0, "the number of the first random program")
	keep := flag.String("keep", "", "a directory to leave the programs in")
	stress := flag.Bool("stress", false, "collect after every allocation")
	flag.Parse()
	debug.SetGCPercent(200) // as p11 does
	if *stress {
		os.Setenv("RUN_STRESS", "1")
	}
	dir := *keep
	if dir == "" {
		var err error
		dir, err = os.MkdirTemp("", "p11diff")
		check(err)
		defer os.RemoveAll(dir)
	}
	ok := true
	if *bench {
		ok = benchmarks(*run, dir, *runs)
	}
	if *count > 0 {
		ok = random(*run, dir, *from, *count, *seed) && ok
	}
	if !ok {
		if *keep == "" {
			os.RemoveAll(dir)
		}
		os.Exit(1)
	}
}
