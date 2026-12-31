package fast

import (
	"fmt"
	"sync/atomic"
)

// The evaluator. A node is evaluated by a call, and its value is returned, so the Go stack holds the forms that are waiting: an operand is evaluated before the operation, as the spec's order says (../../10/SPEC.md section 3). Steps are only counted when measuring (counters.go). A run may have a time limit, which is looked at when a function or a top-level value is entered: nothing else repeats. Errors and running out of time end the run by a panic, which Run and RunBody recover.
//
// A call in tail position is not a recursion: its body returns the call to a loop (runBody), which applies it, so a loop of any length uses the Go stack of one call.
//
// The depth of nested evaluations is limited (MaxNesting): a run that goes deeper ends with the status "host_limit", which the spec does not have, rather than with the Go stack overflowing.
type (
	// recRun is one run: its steps, the flag that its time is over, its depth of nested evaluations, the operands on vs, and the tail call a body returns (tailFv, tailArgs).
	recRun struct {
		steps int64
		late *atomic.Bool
		depth int
		vs []Value
		tailFv Value
		tailArgs []Value
		// frames is the pool of frames no body uses any more, by their length (see getFrame).
		frames [maxPooledFrame][][]Value
		// values are the top-level values computed so far, by their definition's number, and busy marks those being computed.
		values []Value
		busy []bool
		// active is the definitions whose bodies are running, the innermost last. A tail call replaces the last.
		active []*Def
	}

	// stopRun is the panic that ends a run with an outcome other than a value.
	stopRun struct {
		o Outcome
	}
)

const (
	// maxAt is the most functions a run that stops reports.
	maxAt = 4
	// maxPooledFrame is the longest frame that is recycled; a longer one is left to the collector.
	maxPooledFrame = 32
)

// MaxNesting is the deepest a run may nest its evaluations (a form inside a form, a call inside a call). It bounds the Go stack: a nested evaluation takes about a kilobyte of it, and the default Go stack is one gigabyte. A run that goes deeper ends with the status "host_limit".
var MaxNesting = 400_000

// partial gives the function of def with the arguments it has, when they are fewer than its arity. It is not an entry, so it costs nothing.
func partial(def *Def, have, args []Value) Value {
	if len(have)+len(args) == 0 {
		return def.fn
	}

	all := make([]Value, 0, len(have)+len(args))
	all = append(all, have...)
	all = append(all, args...)

	return &Fn{
		Def: def,
		Args: all,
	}
}

// at is the functions the run is in whose lines are known, the innermost first, each line once.
func (r *recRun) at() (out []*Def) {
	seen := map[int]bool{}

	for i := len(r.active) - 1; i >= 0 && len(out) < maxAt; i-- {
		d := r.active[i]
		if d.Line > 0 && !seen[d.Line] {
			seen[d.Line] = true

			out = append(out, d)
		}
	}

	return out
}

// charge counts the step of a form or an entry, when measuring.
func (r *recRun) charge() {
	if counting {
		r.steps++
	}
}

// enter is the entry of a function or of a top-level value: the run ends if its time is over.
func (r *recRun) enter() {
	if r.late.Load() {
		panic(stopRun{
			o: {
				Status: "timeout",
				Steps: r.steps,
			},
		})
	}

	r.charge()
}

func (r *recRun) fail(msg string) {
	panic(stopRun{
		o: fail(msg, r.steps),
	})
}

// argOf gives the value of an argument: its slot in the frame.
func (r *recRun) argOf(node *Node, env []Value) Value {
	if node.Index < 0 || node.Index >= len(env) {
		r.fail(fmt.Sprintf("no slot %d in the frame", node.Index))
	}

	return env[node.Index]
}

// getFrame gives a frame of n slots, from the pool when there is one. Its slots are not cleared: the caller writes all of them.
func (r *recRun) getFrame(n int) []Value {
	if n < maxPooledFrame {
		if p := r.frames[n]; len(p) > 0 {
			f := p[len(p)-1]
			r.frames[n] = p[:len(p)-1]

			return f
		}
	}

	return make([]Value, n)
}

func (r *recRun) makeFrame(def *Def, have, args []Value) (slots, extra []Value) {
	from := def.Arity - len(have)
	slots = r.getFrame(max(def.Arity, def.Slots))[:def.Arity]

	copy(slots, have)
	copy(slots[len(have):], args[:from])

	if len(args) > from {
		extra = append([]Value(nil), args[from:]...)
	}

	return slots, extra
}

// putFrame gives a frame back to the pool. Its slots are cleared, so the pool keeps no value alive. A frame is given back once, by the body that owns it (runBody), when nothing refers to it any more.
func (r *recRun) putFrame(f []Value) {
	if n := cap(f); n < maxPooledFrame {
		f = f[:n]

		clear(f)

		r.frames[n] = append(r.frames[n], f)
	}
}

// resolve gives the definition of a function value and the arguments it already has. A value that is not a function fails. It is charged nothing.
func (r *recRun) resolve(fv Value) (*Def, []Value) {
	if f, ok := fv.(*Fn); ok {
		return f.Def, f.Args
	}

	r.fail("a call of a value that is not a function")

	return nil, nil
}

// global gives a definition's value: the function itself, or the top-level value, which is computed the first time it is used (an entry, so it costs a step) and kept for the rest of the run.
func (r *recRun) global(def *Def) Value {
	if def.Arity > 0 {
		return def.fn
	}

	if v := r.values[def.Index]; v != nil {
		return v
	}

	if r.busy[def.Index] {
		r.fail(fmt.Sprintf("the value of definition %d depends on itself", def.Index))
	}

	r.busy[def.Index] = true

	r.enter()

	v := r.runBody(def, nil)
	r.values[def.Index] = v

	return v
}

// eval gives the value of node in env. In tail position, a call is not applied: eval returns (nil, true) and sets tailFv and tailArgs, for runBody to apply. Each node is charged when it is entered, and a node nested too deep ends the run (MaxNesting).
func (r *recRun) eval(node *Node, env []Value, tail bool) (Value, bool) {
	r.depth++

	if r.depth > MaxNesting {
		panic(stopRun{
			o: {
				Status: "host_limit",
				Message: fmt.Sprintf("the run nests its evaluations deeper than %d", MaxNesting),
				Steps: r.steps,
			},
		})
	}

	r.charge()

	var (
		v Value
		t bool
	)

	switch node.Op {
	case OpLit:
		v = node.Lit
	case OpArg:
		v = r.argOf(node, env)
	case OpGlobal:
		v = r.global(node.Def)
	case OpCall:
		v, t = r.call(node, env, tail)
	case OpCon:
		v = r.conOf(node, env)
	case OpIf:
		v, t = r.ifOf(node, env, tail)
	case OpLet:
		v, t = r.letOf(node, env, tail)
	case OpPrim:
		v = r.prim(node, env)
	default:
		panic("the form is not one the machine knows")
	}

	r.depth--

	return v, t
}

// conOf gives a constructor of the value of its child.
func (r *recRun) conOf(node *Node, env []Value) Value {
	v := r.operand(node.Kids[0], env)

	return &Con{
		Tag: node.Tag,
		Payload: v,
	}
}

// ifOf evaluates an if: its condition, then the branch it picks.
func (r *recRun) ifOf(node *Node, env []Value, tail bool) (Value, bool) {
	v := r.operand(node.Kids[0], env)
	if !isInt(v) {
		r.fail("if needs an integer condition")
	}

	if sign(v) != 0 {
		return r.eval(node.Kids[1], env, tail)
	}

	return r.eval(node.Kids[2], env, tail)
}

// letOf evaluates a let: its value, then its body with the value in the frame.
func (r *recRun) letOf(node *Node, env []Value, tail bool) (Value, bool) {
	v := r.operand(node.Kids[0], env)

	return r.eval(node.Kids[1], append(env, v), tail)
}

// operand gives the value of a node that is an operand (not in tail position). A leaf, a lit or an arg, is its own step and cannot nest, so it is read here, without the depth count of eval; any other node is evaluated by eval.
func (r *recRun) operand(node *Node, env []Value) Value {
	switch node.Op {
	case OpLit:
		r.charge()
		return node.Lit
	case OpArg:
		r.charge()
		return r.argOf(node, env)
	}

	v, _ := r.eval(node, env, false)

	return v
}

// operands evaluates kids in order, onto the operand stack, and gives the window of their values. The window is valid until the stack is cut back below it.
func (r *recRun) operands(kids []*Node, env []Value) []Value {
	base := len(r.vs)

	for _, a := range kids {
		r.vs = append(r.vs, r.operand(a, env))
	}

	return r.vs[base:]
}

// call evaluates a call: its function, then its arguments. In tail position the call is returned to runBody, with its arguments (which it reads at once, before anything else is evaluated).
func (r *recRun) call(node *Node, env []Value, tail bool) (Value, bool) {
	base := len(r.vs)
	fv := r.operand(node.Kids[0], env)
	args := r.operands(node.Kids[1:], env)

	if tail {
		r.tailFv = fv
		r.tailArgs = args
		r.vs = r.vs[:base]

		return nil, true
	}

	v := r.apply(fv, args)
	r.vs = r.vs[:base]

	return v, false
}

// prim evaluates a primitive on its operands.
func (r *recRun) prim(node *Node, env []Value) Value {
	// A primitive has at most three arguments, and does not keep the slice, so they are held on the Go stack rather than on the operand stack.
	var vals [3]Value

	for i, kid := range node.Kids {
		vals[i] = r.operand(kid, env)
	}

	res, msg := prim(node.Tag, vals[:len(node.Kids)])
	if msg != "" {
		r.fail(msg)
	}

	return res
}

// apply applies fv to args, not in tail position: the value of the call. The arguments are read before anything else is evaluated.
func (r *recRun) apply(fv Value, args []Value) Value {
	for {
		def, have := r.resolve(fv)
		if len(have)+len(args) < def.Arity {
			return partial(def, have, args)
		}

		slots, extra := r.makeFrame(def, have, args)

		r.enter()

		v := r.runBody(def, slots)

		if len(extra) == 0 {
			return v
		}

		// Over-applied: the function's result is applied to the rest.
		fv, args = v, extra
	}
}

// runBody gives the value of def's body in its frame. A tail call the body makes is applied here, in a loop; a call that is over-applied is applied to its rest after its function's body. runBody owns its frame: it gives the frame back to the pool when the frame is done with.
func (r *recRun) runBody(def *Def, frame []Value) Value {
	top := len(r.active)
	r.active = append(r.active, def)

	for {
		if v, tail := r.eval(def.Body, frame, true); !tail {
			r.putFrame(frame)

			r.active = r.active[:top]

			return v
		}

		// The arguments of the tail call are read from the operands, not from the frame, so the frame is done with once they are read.
		fv, args := r.tailFv, r.tailArgs
		r.tailFv, r.tailArgs = nil, nil
		next, have := r.resolve(fv)

		if len(have)+len(args) < next.Arity {
			res := partial(next, have, args)

			r.putFrame(frame)

			r.active = r.active[:top]

			return res
		}

		slots, extra := r.makeFrame(next, have, args)

		r.enter()
		r.putFrame(frame)

		if len(extra) > 0 {
			r.active = r.active[:top]

			return r.apply(r.runBody(next, slots), extra)
		}

		def, frame = next, slots
		r.active[top] = def
	}
}

// runRecursive runs f with a fresh run, and gives its outcome: a value, an error, a timeout or a host limit. The run ends with a timeout once late is set.
func runRecursive(p *Program, late *atomic.Bool, f func(r *recRun) Value) (out Outcome) {
	r := &recRun{
		late: late,
		values: make([]Value, len(p.Defs)),
		busy: make([]bool, len(p.Defs)),
	}

	defer func() {
		if counting {
			totalSteps.Add(r.steps)
		}

		if p := recover(); p != nil {
			stop, ok := p.(stopRun)
			if !ok {
				panic(p)
			}

			out = stop.o
			out.At = r.at()
		}
	}()

	v := f(r)

	return {
		Status: "value",
		Value: v,
		Steps: r.steps,
	}
}
