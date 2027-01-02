package machine

import (
	"fmt"
	"math"
	"runtime/debug"
	"sync/atomic"
)

// A run. A call is a call of Go, whose stack grows as it is needed, and the frames of the calls are kept in a stack of the run's own. A call in tail position does not call: the function that made it returns tail, and the call that waits for its value (invoke) goes on in the same frame, so a loop of any length uses the stack of one call.
//
// How much stack a run uses is counted, not measured: each call adds what its body may take (Def.deep), and a run that goes over Limits.Stack ends, before Go's own stack, which is let grow further than that, could overflow.

// Outcome is the result of a run (../../SPEC.md section 2). Status is "value", "error", or a resource limit: "timeout" for the time limit, and "host_limit" for a run whose stack goes over Limits.Stack.
type Outcome struct {
	Status string
	Value Value
	Message string
	// At is where a run that did not give a value was: the definitions whose bodies it was evaluating, the innermost first, each once.
	At []*Def
}

// Limits are what whoever starts a run may set for it. The zero Limits are no time limit and the usual stack.
type Limits struct {
	// Late ends the run with a timeout once it is set; nil sets no time limit.
	Late *atomic.Bool
	// Stack is the most bytes the run's stack may hold, DefaultStack when 0: the calls that wait for a value, their frames, and the extra arguments of calls. The values themselves are not counted.
	Stack int64
}

// DefaultStack is the usual limit of a run's stack.
const DefaultStack = 1 << 30

// What is counted for a call: of itself, of each level of forms that waits in it, and of each value in a frame. They are near what Go takes, which some forms pass and most do not; Go is let take 4 times the limit (room), and TestStackCounted holds what it takes to less.
const (
	callBytes = 192
	levelBytes = 96
	valueBytes = 16
)

// chunk is how many values of the frames are kept together.
const chunk = 1 << 12

type (
	// runState is one run: the flag that its time is over, its stacks, and what it has computed.
	runState struct {
		late *atomic.Bool
		// The frames are in chunks, which are never copied: chunk is the one in use, of number at, and used how much of it is; marks is how much was used of each chunk below it. A frame is a slice of a chunk as long as the slots that are there, which can grow to the slots its definition needs.
		chunks [][]Value
		chunk []Value
		marks []int
		at, used int
		// next and env are the definition and the frame of the call that tail stands for.
		next *Def
		env []Value
		// args holds the arguments of calls that have them all before their frame is made, the latest last.
		args []Value
		// extra are the arguments that calls were given beyond what their functions take, which what those give is applied to.
		extra []waiting
		// running are the definitions whose bodies are being evaluated, the outermost first.
		running []*Def
		// bytes is what is counted of the stack, and limit is Limits.Stack.
		bytes, limit int64
		// values are the top-level values computed so far, by their definition's number, and busy marks those being computed.
		values []Value
		busy []bool
	}

	// waiting are the arguments beyond what a function takes, and the depth in running of the call whose value they are for.
	waiting struct {
		depth int
		args []Value
	}

	// stopRun is the panic that ends a run with an outcome other than a value.
	stopRun struct {
		o Outcome
	}

	// tailCall is the type of tail.
	tailCall struct {
		_ byte
	}
)

// tail is what a form in tail position gives instead of a value when it has left a call to be made. No program sees it.
var tail Value = &tailCall{}

// Running is a run that gave a value, and may go on: the host that started it applies functions that the run gave to further values (../../SPEC.md section 2).
type Running struct {
	s *runState
}

// Run applies the program's entry to the input, and what that gives to the further arguments, if there are any.
func Run(p *Program, limits Limits, args ...Value) Outcome {
	_, o := Start(p, limits, args...)

	return o
}

// Start is Run, and gives too what Apply goes on with.
func Start(p *Program, limits Limits, args ...Value) (*Running, Outcome) {
	if limits.Stack == 0 {
		limits.Stack = DefaultStack
	}

	room(limits.Stack)

	s := &runState{
		late: limits.Late,
		limit: limits.Stack,
		chunks: {make([]Value, chunk)},
		values: make([]Value, len(p.Defs)),
		busy: make([]bool, len(p.Defs)),
	}
	s.chunk = s.chunks[0]
	r := &Running{
		s: s,
	}

	return r, r.Apply(p.Defs[p.Entry].fn, args...)
}

// room lets Go's stack grow to what a run with this limit may need of it. Go doubles a stack to grow it, and refuses a size past its maximum, so the maximum is set well above. It is never set lower than it was.
func room(limit int64) {
	want := math.MaxInt
	if limit < math.MaxInt/4 {
		want = int(4 * limit)
	}

	if was := debug.SetMaxStack(want); was > want {
		debug.SetMaxStack(was)
	}
}

// Apply applies a function that the run gave to the arguments, of which there is at least one. The top-level values computed so far are kept. A run that did not give a value is over: Apply is not to be called again.
func (r *Running) Apply(fn Value, args ...Value) (out Outcome) {
	s := r.s

	defer func() {
		if p := recover(); p != nil {
			stop, ok := p.(stopRun)
			if !ok {
				panic(p)
			}

			out = stop.o
			out.At = s.where()
		}
	}()

	return {
		Status: "value",
		Value: s.apply(fn, args),
	}
}

// where is the definitions that are running, the innermost first, each once.
func (s *runState) where() (out []*Def) {
	seen := map[*Def]bool{}

	for i := len(s.running) - 1; i >= 0; i-- {
		if d := s.running[i]; !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}

	return out
}

//go:noinline
func (s *runState) fail(msg string) {
	panic(stopRun{
		o: {
			Status: "error",
			Message: msg,
		},
	})
}

// enter is the entry of a function or of a top-level value: the run ends if its time is over, or if there is no room for what the body may take.
func (s *runState) enter(def *Def) {
	s.bytes += def.deep

	if s.late != nil && s.late.Load() || s.bytes+def.reach > s.limit {
		s.stop()
	}
}

// stop ends a run that enter refused. It and what else ends a run are not put in place in their callers, whose frames of Go would grow by the outcome, in every call that waits.
//
//go:noinline
func (s *runState) stop() {
	if s.late != nil && s.late.Load() {
		panic(stopRun{
			o: {
				Status: "timeout",
			},
		})
	}

	panic(stopRun{
		o: {
			Status: "host_limit",
			Message: fmt.Sprintf("the run's stack is over its limit of %d MB; -stack-mb changes the limit", s.limit>>20),
		},
	})
}

// frame is a new frame for a call of def, with its arguments' slots, which the caller writes.
func (s *runState) frame(def *Def) []Value {
	end := s.used + def.slots
	if end > len(s.chunk) {
		s.grow(def.slots)
		end = def.slots
	}

	f := s.chunk[s.used : s.used+def.Arity : end]
	s.used = end

	return f
}

// grow goes on to the next chunk, which has room for n values. No frame is in it.
func (s *runState) grow(n int) {
	s.marks = append(s.marks, s.used)
	s.at++

	if s.at == len(s.chunks) {
		s.chunks = append(s.chunks, nil)
	}

	if len(s.chunks[s.at]) < n {
		s.chunks[s.at] = make([]Value, max(n, chunk))
	}

	s.chunk, s.used = s.chunks[s.at], 0
}

// drop takes the top frame off, which has room for n values, and keeps no value alive.
func (s *runState) drop(n int) {
	end := s.used
	s.used = end - n
	clear(s.chunk[s.used:end])

	// The first frame of a chunk was the one that went on to it.
	if s.used == 0 && n > 0 && s.at > 0 {
		s.at--
		s.chunk, s.used = s.chunks[s.at], s.marks[s.at]
		s.marks = s.marks[:s.at]
	}
}

// replace is the frame of a call of def in tail position, which takes the place of the caller's frame, env, the top one. The arguments have their values by now, and the caller writes them. It is what tail stands for.
func (s *runState) replace(env []Value, def *Def) []Value {
	// A frame that has as many slots as the next one needs, as that of a loop has, is used again as it is.
	if cap(env) == def.slots {
		clear(env[def.Arity:def.slots])

		s.next, s.env = def, env[:def.Arity]

		return s.env
	}

	s.drop(cap(env))

	s.next, s.env = def, s.frame(def)

	return s.env
}

// invoke evaluates the body of def in its frame, which is the top one, and then the calls that it leaves. The extra arguments that wait for this call are applied to what it gives.
//
// Every call that waits for a value has a frame of Go of this function, so it keeps nothing but s while the body runs: its depth and its definition are read again from running afterwards.
func (s *runState) invoke(def *Def, frame []Value) Value {
	s.running = append(s.running, def)

	s.enter(def)

	v := def.code(s, frame)

	for {
		if _, left := v.(*tailCall); left {
			depth := len(s.running) - 1
			s.bytes -= s.running[depth].deep
			def, frame = s.next, s.env
			s.running[depth] = def

			s.enter(def)

			v = def.code(s, frame)

			continue
		}

		if n := len(s.extra); n > 0 && s.extra[n-1].depth == len(s.running)-1 {
			v = s.applyExtra(v)

			continue
		}

		depth := len(s.running) - 1
		def = s.running[depth]
		s.bytes -= def.deep
		s.running = s.running[:depth]

		s.drop(def.slots)

		return v
	}
}

// applyExtra applies v, which the innermost call gave, to the extra arguments that wait for it. It is the call of what v is, in the place of that call.
//
//go:noinline
func (s *runState) applyExtra(v Value) Value {
	depth := len(s.running) - 1
	def := s.running[depth]
	last := len(s.extra) - 1
	args := s.extra[last].args
	s.extra[last] = {}
	s.extra = s.extra[:last]
	s.bytes -= int64(len(args)) * valueBytes

	fn, have, partial := s.called(v, args)
	if fn == nil {
		return partial
	}

	// The function that gave v is done with, so it is not where an error of this call is.
	s.drop(def.slots)
	s.next, s.env = fn, s.frame(fn)
	s.fill(s.env, have, args, depth)

	return tail
}

// called is the function that a call of fv with n arguments would enter, and the arguments it holds. It gives no definition when there are too few arguments, and then the value of the call.
func (s *runState) called(fv Value, args []Value) (def *Def, have []Value, partial Value) {
	f, ok := fv.(*Fn)
	if !ok {
		s.fail("a call of a value that is not a function")
	}

	def, have = f.Def, f.Args

	if len(have)+len(args) >= def.Arity {
		return def, have, nil
	}

	return nil, nil, &Fn{
		Def: def,
		Args: append(append(make([]Value, 0, len(have)+len(args)), have...), args...),
	}
}

// fill writes the arguments into a frame, and keeps those that are left over, for the value of the call at depth.
func (s *runState) fill(frame, have, args []Value, depth int) {
	from := len(frame) - len(have)

	copy(frame, have)
	copy(frame[len(have):], args[:from])

	if len(args) > from {
		s.extra = append(s.extra, waiting{
			depth: depth,
			args: append([]Value(nil), args[from:]...),
		})
		s.bytes += int64(len(args)-from) * valueBytes
	}
}

// apply applies fv to the arguments (../../SPEC.md section 4.1). It does not keep args.
func (s *runState) apply(fv Value, args []Value) Value {
	def, have, partial := s.called(fv, args)
	if def == nil {
		return partial
	}

	frame := s.frame(def)

	s.fill(frame, have, args, len(s.running))

	return s.invoke(def, frame)
}

// tailApply is apply in tail position, where env is the caller's frame.
func (s *runState) tailApply(env []Value, fv Value, args []Value) Value {
	def, have, partial := s.called(fv, args)
	if def == nil {
		return partial
	}

	s.fill(s.replace(env, def), have, args, len(s.running)-1)

	return tail
}

// compute is a top-level value that is not yet known.
func (s *runState) compute(def *Def) Value {
	if s.busy[def.Index] {
		s.fail(fmt.Sprintf("the value of definition %d depends on itself", def.Index))
	}

	s.busy[def.Index] = true
	v := s.invoke(def, s.frame(def))
	s.values[def.Index] = v

	return v
}
