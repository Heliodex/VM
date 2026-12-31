package machine

import "sync/atomic"

// Outcome is the result of a run (../../SPEC.md section 2). Status is "value", "error", or a resource limit: "timeout" for the time limit, and "host_limit" for a run whose stack goes over StackLimit.
type Outcome struct {
	Status string
	Value Value
	Message string
	// At is where a run that did not give a value was: the definitions whose bodies it was evaluating, the innermost first, each once.
	At []*Def
}

// StackLimit is the most bytes the stack of a run may hold: what waits for a value, the parts evaluated, and the frames and extra arguments of the calls that wait. A run that goes over it ends with the status "host_limit". The values themselves are not counted.
var StackLimit int64 = 1 << 30

// Run applies the program's entry to the input, and what that gives to the further arguments, if there are any. The run ends with a timeout once late is set; a nil late sets no time limit.
func Run(p *Program, late *atomic.Bool, args ...Value) (out Outcome) {
	s := &runState{
		late: late,
		limit: StackLimit,
		values: make([]Value, len(p.Defs)),
		busy: make([]bool, len(p.Defs)),
	}

	defer func() {
		if p := recover(); p != nil {
			stop, ok := p.(stopRun)
			if !ok {
				panic(p)
			}

			out = stop.o
			out.At = s.at()
		}
	}()

	return {
		Status: "value",
		Value: s.run(p.Defs[p.Entry].fn, args),
	}
}
