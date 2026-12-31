package fast

import (
	"sync/atomic"
	"time"
)

type (
	// Outcome is the result of a run (../SPEC.md section 2). Status is "value", "error", or a resource limit: "timeout" for the time limit, and "host_limit" for a run that nests its evaluations deeper than MaxNesting (eval.go). Steps are counted only when measuring (counters.go).
	Outcome struct {
		Status string
		Value Value
		Message string
		Steps int64
		// At is where a run that did not give a value was: the functions it was in, the innermost first, each once.
		At []*Def
	}
)

// noLimit is never set: the flag of a run with no time limit.
var noLimit atomic.Bool

// startClock gives a flag that is set once d has passed, for the runs that share that time, and what stops the clock.
func startClock(d time.Duration) (late *atomic.Bool, stop func()) {
	late = &atomic.Bool{}
	t := time.AfterFunc(d, func() {
		late.Store(true)
	})

	return late, func() {
		t.Stop()
	}
}

// Run applies a program's entry to an input. The application is an entry, so it costs one step.
func Run(p *Program, input Value) Outcome {
	return runWithin(p, input, &noLimit)
}

func runWithin(p *Program, input Value, late *atomic.Bool) Outcome {
	return runRecursive(p, late, func(r *recRun) Value {
		return r.apply(p.Defs[p.Entry].fn, {input})
	})
}

// RunBody evaluates the entry's body with the input as its argument, with no entry step. The compiler's stages and the tests use it.
func RunBody(p *Program, input Value) Outcome {
	return runRecursive(p, &noLimit, func(r *recRun) Value {
		v, _ := r.eval(p.Defs[p.Entry].Body, {input}, false)

		return v
	})
}

func fail(msg string, steps int64) Outcome {
	return {
		Status: "error",
		Message: msg,
		Steps: steps,
	}
}
