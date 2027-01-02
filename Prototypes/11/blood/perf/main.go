// Times the Go tooling (fast's TestPerf, each case in a process of its own) and the Blood one (../cmd) on the same work, one after the other, and gives the median and least time and the peak memory of both. From Prototypes/11:
//
//	go test -c -o /tmp/fast.test ./fast && (cd blood/cmd && blood build -o /tmp/p11b)
//	go run ./blood/perf -go /tmp/fast.test -blood /tmp/p11b
//
// The inputs of words and json are those of fast's tests, copied here.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

type result struct {
	median, least float64 // seconds
	peak          float64 // MB
}

func main() {
	goTest := flag.String("go", "", "fast's test binary")
	blood := flag.String("blood", "", "the Blood command, built")
	runs := flag.Int("runs", 5, "measured runs of each")
	only := flag.String("only", "", "a regular expression of the cases")
	inputs := flag.String("inputs", "", "a folder to write the inputs of words and json to, instead of timing")
	flag.Parse()
	if *inputs != "" {
		check(os.WriteFile(filepath.Join(*inputs, "words.in"), wordsInput(), 0o644))
		check(os.WriteFile(filepath.Join(*inputs, "json.in"), jsonInput(), 0o644))
		return
	}
	dir, err := os.MkdirTemp("", "p11perf")
	check(err)
	defer os.RemoveAll(dir)
	p11 := filepath.Join(dir, "p11")
	run(exec.Command("go", "build", "-o", p11, "./fast/cmd/p11"), nil)
	names := []string{"self", "words", "json", "fib", "deep", "loop", "alloc", "maps", "bytes", "integers", "closures", "switch", "sort", "text", "partial", "walk"}
	wanted := regexp.MustCompile(*only)
	fmt.Printf("%-9s %17s %17s %7s %15s\n", "", "Go: median least", "Blood: median least", "Go/Blood", "peak MB: Go Blood")
	var ratios, memory []float64
	for _, name := range names {
		if !wanted.MatchString(name) {
			continue
		}
		var input []byte
		source := filepath.Join("l3", "bench", name+".l3")
		switch name {
		case "words":
			input, source = wordsInput(), filepath.Join("l3", "programs", "words.l3")
		case "json":
			input, source = jsonInput(), filepath.Join("l3", "programs", "json.l3")
		}
		g := timeGo(*goTest, name, *runs)
		var b result
		if name == "self" {
			b = timeBlood(exec.Command(*blood, "time", strconv.Itoa(*runs)), nil)
		} else {
			program := filepath.Join(dir, name+".p11")
			run(exec.Command(*blood, "build", source, program), nil)
			want := run(exec.Command(p11, "-nocache", source, ""), input)
			got := run(exec.Command(*blood, "exec", program), input)
			if !bytes.Equal(want, got) {
				panic(name + ": the Blood machine writes something else")
			}
			b = timeBlood(exec.Command(*blood, "time-exec", program, strconv.Itoa(*runs)), input)
		}
		fmt.Printf("%-9s %8.3f %8.3f %8.3f %8.3f %8.2f %8.0f %6.0f\n", name, g.median, g.least, b.median, b.least, g.median/b.median, g.peak, b.peak)
		ratios = append(ratios, g.median/b.median)
		memory = append(memory, g.peak/b.peak)
	}
	fmt.Printf("geomean Go/Blood: time %.2f, peak memory %.2f\n", mean(ratios), mean(memory))
}

func mean(x []float64) float64 {
	sum := 0.0
	for _, v := range x {
		sum += math.Log(v)
	}
	return math.Exp(sum / float64(len(x)))
}

func run(cmd *exec.Cmd, input []byte) []byte {
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(input), &out, os.Stderr
	if err := cmd.Run(); err != nil {
		panic(fmt.Sprint(cmd.Args, err, out.String()))
	}
	return out.Bytes()
}

func peakMB(cmd *exec.Cmd) float64 {
	return float64(cmd.ProcessState.SysUsage().(*syscall.Rusage).Maxrss) / 1024
}

func timeGo(test, name string, runs int) result {
	cmd := exec.Command(test, "-test.run=^TestPerf$", "-test.v")
	cmd.Env = append(os.Environ(), "P11_BENCH=^"+name+"$", "P11_BENCH_RUNS="+strconv.Itoa(runs))
	cmd.Dir = "fast"
	out, err := cmd.CombinedOutput()
	check(err)
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		for i, x := range f {
			if x == name && len(f) >= i+7 {
				number := func(s string) float64 {
					v, err := strconv.ParseFloat(s, 64)
					check(err)
					return v
				}
				return result{number(f[i+1]), number(f[i+2]), number(f[i+6])}
			}
		}
	}
	panic("no result: " + string(out))
}

func timeBlood(cmd *exec.Cmd, input []byte) result {
	var errs bytes.Buffer
	cmd.Stdin, cmd.Stderr = bytes.NewReader(input), &errs
	if err := cmd.Run(); err != nil {
		panic(fmt.Sprint(cmd.Args, err, errs.String()))
	}
	var median, least float64
	_, err := fmt.Sscanf(errs.String(), "PERF %f %f", &median, &least)
	check(err)
	return result{median / 1e9, least / 1e9, peakMB(cmd)}
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func wordsInput() []byte {
	r := rand.New(rand.NewPCG(31, 32))
	words := make([]string, 4_000)

	for i := range words {
		var b strings.Builder

		for range 1 + r.IntN(10) {
			b.WriteByte(byte('a' + r.IntN(26)))
		}

		words[i] = b.String()
	}

	var b strings.Builder

	for b.Len() < 418_000 {
		b.WriteString(words[r.IntN(len(words))])
		b.WriteString([]string{" ", " ", " ", ", ", ". ", "\n"}[r.IntN(6)])
	}

	return []byte(b.String())
}

func jsonInput() []byte {
	r := rand.New(rand.NewPCG(33, 34))

	var value func(b *strings.Builder, depth int)

	value = func(b *strings.Builder, depth int) {
		switch kind := r.IntN(6); {
		case kind == 0 && depth < 5:
			b.WriteString("[")

			for i := range r.IntN(8) {
				if i > 0 {
					b.WriteString(", ")
				}

				value(b, depth+1)
			}

			b.WriteString("]")
		case kind == 1 && depth < 5:
			b.WriteString("{")

			for i := range r.IntN(8) {
				if i > 0 {
					b.WriteString(", ")
				}

				fmt.Fprintf(b, `"k%d": `, r.IntN(1_000))
				value(b, depth+1)
			}

			b.WriteString("}")
		case kind == 2:
			b.WriteString([]string{"true", "false", "null"}[r.IntN(3)])
		case kind == 3:
			b.WriteString(`"some text, é\n"`)
		default:
			fmt.Fprintf(b, "%d", r.IntN(1_000_000)-500_000)
		}
	}

	var b strings.Builder

	b.WriteString("[")

	for b.Len() < 148_000 {
		if b.Len() > 1 {
			b.WriteString(",\n")
		}

		value(&b, 1)
	}

	b.WriteString("]")

	return []byte(b.String())
}
