// Command microgo is ../micro's first loop in Go: a switch over instructions on 16-byte values.
//
//	go run ./blood/spikes/microgo     (from Prototypes/11)
package main

import (
	"fmt"
	"time"
)

type value struct {
	tag uint32
	n   int64
}

type instr struct {
	op      uint32
	a, b, c uint32
}

const (
	addK = iota
	subK
	jumpZero
	jump
	halt
)

//go:noinline
func run(code []instr, r []value) int64 {
	pc := 0
	for {
		i := code[pc]
		pc++
		switch i.op {
		case addK:
			if x := r[i.b]; x.tag == 0 {
				r[i.a] = value{n: x.n + int64(i.c)}
			}
		case subK:
			if x := r[i.b]; x.tag == 0 {
				r[i.a] = value{n: x.n - int64(i.c)}
			}
		case jumpZero:
			if x := r[i.a]; x.tag == 0 && x.n == 0 {
				pc = int(i.c)
			}
		case jump:
			pc = int(i.c)
		case halt:
			return r[i.a].n
		}
	}
}

func main() {
	code := []instr{{jumpZero, 0, 0, 4}, {addK, 1, 1, 3}, {subK, 0, 0, 1}, {jump, 0, 0, 0}, {halt, 1, 0, 0}}
	best := time.Hour
	for range 5 {
		start := time.Now()
		if run(code, []value{{n: 50_000_000}, {}}) != 150_000_000 {
			panic("wrong")
		}
		best = min(best, time.Since(start))
	}
	fmt.Println("200M instructions, ms:", best.Milliseconds())
}
