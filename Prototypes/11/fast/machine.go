package fast

type (
	// Outcome is the result of a run (../../10/SPEC.md section 5). Status is "value", "error" or "out_of_fuel". Steps is the fuel used. A run that nests its evaluations deeper than MaxNesting ends with "host_limit", a status of the host, which the spec does not have (eval.go).
	Outcome struct {
		Status string
		Value Value
		Message string
		Steps int64
		// At is where a run that did not give a value was: the functions it was in, the innermost first, each once.
		At []*Def
	}
)

// Run applies a program's entry to an input. The application is an entry, so it costs one step.
func Run(p *Program, input Value, fuel int64) Outcome {
	return runRecursive(p, fuel, func(r *recRun) Value {
		return r.apply(p.Defs[p.Entry].fn, {input})
	})
}

// RunBody evaluates the entry's body with the input as its argument, with no entry step. The examples and the tests use it.
func RunBody(p *Program, input Value, fuel int64) Outcome {
	return runRecursive(p, fuel, func(r *recRun) Value {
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
