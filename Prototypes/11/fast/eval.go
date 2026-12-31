package fast

import (
	"fmt"
	"slices"
	"sync/atomic"
	"unsafe"
)

// The evaluator. The machine keeps its own stack of what waits for a value (ks) beside a stack of the parts already evaluated (vs), so how deep a program recurses is bounded by StackLimit and not by Go's stack. The parts of a form are evaluated in the order written (../SPEC.md section 3.2). Errors, running out of time and running out of stack end the run by a panic, which Run and RunBody recover.
//
// A call whose value is the value of the body that makes it finds that body's mark on top of the stack, and takes its place, so a loop of any length uses the stack of one call.
//
// A node that calls nothing and is not tall (Node.simple) is evaluated by Go's own recursion (quick), which is faster, and is bounded by the node's height.
//
// Steps are only counted when measuring (counters.go). A run may have a time limit, which is looked at when a function or a top-level value is entered: nothing else repeats.
type (
	// runState is one run: its steps, the flag that its time is over, its two stacks, and what it has computed.
	runState struct {
		steps int64
		late *atomic.Bool
		vs []Value
		// made holds the slices this run makes (box.go).
		made boxes
		// ks is the top of the stack of what waits, and under the chunks below it, each of chunk entries, so that a deep stack is never copied. ks is empty only when the whole stack is. spare is a chunk that was emptied, kept for the next time.
		ks, spare []cont
		under [][]cont
		// held is the bytes of the frames and extra arguments that the entries of ks hold, and limit is StackLimit.
		held, limit int64
		// frames is the pool of frames no body uses any more, by their length (see getFrame).
		frames [maxPooledFrame][][]Value
		// values are the top-level values computed so far, by their definition's number, and busy marks those being computed.
		values []Value
		busy []bool
	}

	// cont is something that waits for a value.
	cont struct {
		// env is the frame of node, the frame of a body (kBody), or the arguments still to apply (kExtra).
		env []Value
		node *Node
		// def is the definition of a body or of a top-level value.
		def *Def
		// next is the number of the part being evaluated (kParts).
		next int32
		kind uint8
	}

	// stopRun is the panic that ends a run with an outcome other than a value.
	stopRun struct {
		o Outcome
	}
)

const (
	// The kinds of cont: an if, let, field or switch waiting for its first part; a call or primitive waiting for one of its parts; a body being evaluated; a call that was given more arguments than the function takes; a top-level value being computed.
	kFirst uint8 = iota
	kParts
	kBody
	kExtra
	kStore
	// chunk is how many entries of the stack are kept together.
	chunk = 1 << 12
	// maxAt is the most functions a run that stops reports.
	maxAt = 4
	// maxPooledFrame is the longest frame that is recycled; a longer one is left to the collector. maxPooled is the most frames of one length that are kept.
	maxPooledFrame = 32
	maxPooled = 1_024
	// maxHeight is the tallest node that is evaluated by Go's recursion.
	maxHeight = 16
	contSize = int64(unsafe.Sizeof(cont{}))
	valueSize = int64(unsafe.Sizeof(Value(nil)))
)

// StackLimit is the most bytes the stack of a run may hold: what waits for a value, the parts evaluated, and the frames and extra arguments of the calls that wait. A run that goes over it ends with the status "host_limit". The values themselves are not counted.
var StackLimit int64 = 1 << 30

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
func (s *runState) at() (out []*Def) {
	ks := s.ks
	seen := map[int]bool{}

	for n := len(s.under); ; n-- {
		for i := len(ks) - 1; i >= 0 && len(out) < maxAt; i-- {
			if d := ks[i].def; ks[i].kind == kBody && d.Line > 0 && !seen[d.Line] {
				seen[d.Line] = true
				out = append(out, d)
			}
		}

		if n == 0 {
			return out
		}

		ks = s.under[n-1]
	}
}

// runMachine runs f with a fresh run, and gives its outcome: a value, an error, a timeout or a host limit. The run ends with a timeout once late is set.
func runMachine(p *Program, late *atomic.Bool, f func(r *runState) Value) (out Outcome) {
	r := &runState{
		late: late,
		limit: StackLimit,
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

// charge counts the step of a form or an entry, when measuring.
func (s *runState) charge() {
	if counting {
		s.steps++
	}
}

// enter is the entry of a function or of a top-level value: the run ends if its time is over.
func (s *runState) enter() {
	if s.late.Load() {
		panic(stopRun{
			o: {
				Status: "timeout",
				Steps: s.steps,
			},
		})
	}

	s.charge()
}

func (s *runState) fail(msg string) {
	panic(stopRun{
		o: fail(msg, s.steps),
	})
}

// argOf gives the value of an argument: its slot in the frame.
func (s *runState) argOf(node *Node, env []Value) Value {
	if node.Index < 0 || node.Index >= len(env) {
		s.fail(fmt.Sprintf("no slot %d in the frame", node.Index))
	}

	return env[node.Index]
}

// choose is the case of a switch for the subject's value, or its default.
func (s *runState) choose(node *Node, v Value) *Node {
	other := node.Kids[len(node.Kids)-1]
	x, ok := v.(Small)

	if !ok {
		if !isInt(v) {
			s.fail("switch needs an integer")
		}

		return other
	}

	if node.Table != nil {
		if x >= 0 && x < Small(len(node.Table)) && node.Table[x] != nil {
			return node.Table[x]
		}
	} else if i, found := slices.BinarySearch(node.Labels, int(x)); found {
		return node.Kids[i+1]
	}

	return other
}

// field is item i of a block.
func (s *runState) field(v Value, i int) Value {
	out, ok := item(v, i)
	if !ok {
		s.fail(fmt.Sprintf("field %d of a value that has no such field", i))
	}

	return out
}

// getFrame gives a frame of n slots, from the pool when there is one. Its slots are not cleared: the caller writes all of them.
func (s *runState) getFrame(n int) []Value {
	if n < maxPooledFrame {
		if p := s.frames[n]; len(p) > 0 {
			f := p[len(p)-1]
			s.frames[n] = p[:len(p)-1]

			return f
		}
	}

	return make([]Value, n)
}

// lookup is the value of a key in a map, and whether it has one (../SPEC.md section 3.4).
func (s *runState) lookup(m, key Value) (Value, bool) {
	table, ok := m.(*Map)
	if !ok {
		s.fail("a map operation on a value that is not a map")
	}

	if !isKey(key) {
		s.fail("a map key with a function or a map in it")
	}

	return table.Get(key)
}

func (s *runState) makeFrame(def *Def, have, args []Value) (slots, extra []Value) {
	from := def.Arity - len(have)
	slots = s.getFrame(max(def.Arity, def.Slots))[:def.Arity]

	copy(slots, have)
	copy(slots[len(have):], args[:from])

	if len(args) > from {
		extra = append([]Value(nil), args[from:]...)
	}

	return slots, extra
}

// pop takes the top of the stack off, and keeps nothing it referred to.
func (s *runState) pop() {
	n := len(s.ks) - 1
	s.ks[n] = {}
	s.ks = s.ks[:n]

	if n == 0 && len(s.under) > 0 {
		last := len(s.under) - 1
		s.spare, s.ks = s.ks, s.under[last]
		s.under[last] = nil
		s.under = s.under[:last]
	}
}

// push puts c on the stack.
func (s *runState) push(c cont) {
	if len(s.ks) == chunk {
		s.under = append(s.under, s.ks)

		if s.ks, s.spare = s.spare, nil; s.ks == nil {
			s.ks = make([]cont, 0, chunk)
		}
	}

	s.ks = append(s.ks, c)
}

// putFrame gives a frame back to the pool. Its slots are cleared, so the pool keeps no value alive. A frame is given back once, when its body's mark leaves the stack and nothing refers to it any more.
func (s *runState) putFrame(f []Value) {
	if n := cap(f); n < maxPooledFrame && len(s.frames[n]) < maxPooled {
		f = f[:n]

		clear(f)

		s.frames[n] = append(s.frames[n], f)
	}
}

// room ends the run if the stack holds more than its limit. It is looked at when a body is entered: every recursion does that, and what one body adds is bounded by the program's size.
func (s *runState) room() {
	if int64(len(s.under)*chunk+len(s.ks))*contSize+int64(len(s.vs))*valueSize+s.held > s.limit {
		panic(stopRun{
			o: {
				Status: "host_limit",
				Message: fmt.Sprintf("the run's stack is over its limit of %d MB; -stack-mb changes the limit", s.limit>>20),
				Steps: s.steps,
			},
		})
	}
}

// test is whether the condition of an if holds.
func (s *runState) test(v Value) bool {
	if x, ok := v.(Small); ok {
		return x != 0
	}

	if !isInt(v) {
		s.fail("if needs an integer condition")
	}

	return sign(v) != 0
}

// quick gives the value of a simple node, by Go's recursion.
func (s *runState) quick(node *Node, env []Value) Value {
	s.charge()

	switch node.Op {
	case OpLit:
		return node.Lit
	case OpArg:
		return s.argOf(node, env)
	case OpGlobal:
		// Only a function is simple: there is nothing to compute.
		return node.Def.fn
	case OpPrim:
		return s.primOn(node, env)
	case OpMake:
		if node.Lit != nil {
			return node.Lit
		}

		switch len(node.Kids) {
		case 0:
			return NIL
		case 2:
			return &Cell{
				Head: s.quick(node.Kids[0], env),
				Tail: s.quick(node.Kids[1], env),
			}
		}

		b := newBlock(len(node.Kids))

		for i, kid := range node.Kids {
			b.Fields[i] = s.quick(kid, env)
		}

		return b
	case OpField:
		// Most fields are read from a slot.
		var of Value

		if kid := node.Kids[0]; kid.Op == OpArg {
			s.charge()

			of = s.argOf(kid, env)
		} else {
			of = s.quick(kid, env)
		}

		return s.field(of, node.Index)
	case OpIf:
		if s.test(s.quick(node.Kids[0], env)) {
			return s.quick(node.Kids[1], env)
		}

		return s.quick(node.Kids[2], env)
	case OpSwitch:
		return s.quick(s.choose(node, s.quick(node.Kids[0], env)), env)
	case OpLet:
		v := s.quick(node.Kids[0], env)

		return s.quick(node.Kids[1], append(env, v))
	case OpLookup:
		m := s.quick(node.Kids[0], env)

		if v, ok := s.lookup(m, s.quick(node.Kids[1], env)); ok {
			return s.quick(node.Kids[2], append(env, v))
		}

		return s.quick(node.Kids[3], env)
	}

	panic("the form is not one the machine knows")
}

// primOn evaluates a simple primitive.
func (s *runState) primOn(node *Node, env []Value) Value {
	// A primitive has at most three arguments, and does not keep the slice, so they are held on Go's stack.
	var vals [3]Value

	for i, kid := range node.Kids {
		// Most arguments are read here without a call.
		switch kid.Op {
		case OpLit:
			s.charge()

			vals[i] = kid.Lit
		case OpArg:
			s.charge()

			vals[i] = s.argOf(kid, env)
		default:
			vals[i] = s.quick(kid, env)
		}
	}

	res, msg := prim(node.Tag, vals[:len(node.Kids)], &s.made)
	if msg != "" {
		s.fail(msg)
	}

	return res
}

// run evaluates node in env or, when node is nil, applies fv to args, and everything that leads to, until the value is there. The stacks are empty when it starts.
func (s *runState) run(node *Node, env []Value, fv Value, args []Value) (v Value) {
	var (
		i, base int
		def, next *Def
		have, slots, extra []Value
		k *cont
	)

	if node == nil {
		goto call
	}

descend:
	// The value of node in env is wanted.
	if node.simple {
		v = s.quick(node, env)
		goto ascend
	}

	s.charge()

	switch node.Op {
	case OpCall, OpLookup, OpMake, OpPrim:
		i = 0
		goto parts
	case OpField, OpIf, OpLet, OpSwitch:
		if first := node.Kids[0]; first.simple {
			v = s.quick(first, env)
			goto first
		}

		s.push({
			kind: kFirst,
			node: node,
			env: env,
		})

		node = node.Kids[0]

		goto descend
	case OpGlobal:
		def = node.Def

		if def.Arity > 0 {
			v = def.fn
			goto ascend
		}

		if v = s.values[def.Index]; v != nil {
			goto ascend
		}

		if s.busy[def.Index] {
			s.fail(fmt.Sprintf("the value of definition %d depends on itself", def.Index))
		}

		s.busy[def.Index] = true

		s.enter()

		env = s.getFrame(max(def.Arity, def.Slots))[:0]
		s.held += int64(cap(env)) * valueSize

		s.push({
			kind: kStore,
			def: def,
		})
		s.push({
			kind: kBody,
			def: def,
			env: env,
		})
		s.room()

		node = def.Body

		goto descend
	case OpFall:
		// Nothing of the case it gives up is left to do: a fall is the last thing its case does.
		env = env[:node.Index]
		node = node.Fall

		goto descend
	case OpLit:
		v = node.Lit
		goto ascend
	case OpArg:
		v = s.argOf(node, env)
		goto ascend
	}

	panic("the form is not one the machine knows")

first:
	// v is the first part of the if, let, field or switch node.
	switch node.Op {
	case OpIf:
		if s.test(v) {
			node = node.Kids[1]
		} else {
			node = node.Kids[2]
		}
	case OpLet:
		env = append(env, v)
		node = node.Kids[1]
	case OpSwitch:
		node = s.choose(node, v)
	default:
		v = s.field(v, node.Index)
		goto ascend
	}

	goto descend

parts:
	// The parts of the call, primitive, make or lookup node before i are on vs. Of a lookup they are the map and the key.
	for ; i < len(node.Kids) && (i < 2 || node.Op != OpLookup); i++ {
		kid := node.Kids[i]
		if kid.simple {
			s.vs = append(s.vs, s.quick(kid, env))
			continue
		}

		s.push({
			kind: kParts,
			node: node,
			env: env,
			next: int32(i),
		})

		node = kid

		goto descend
	}

	if node.Op == OpLookup {
		base = len(s.vs) - 2
		found, ok := s.lookup(s.vs[base], s.vs[base+1])
		s.vs = s.vs[:base]

		if ok {
			env = append(env, found)
			node = node.Kids[2]
		} else {
			node = node.Kids[3]
		}

		goto descend
	}

	base = len(s.vs) - len(node.Kids)

	if node.Op == OpPrim {
		res, msg := prim(node.Tag, s.vs[base:], &s.made)
		if msg != "" {
			s.fail(msg)
		}

		s.vs = s.vs[:base]
		v = res

		goto ascend
	}

	if node.Op == OpMake {
		v = block(s.vs[base:])
		s.vs = s.vs[:base]

		goto ascend
	}

	// The arguments are read before anything else is put on vs.
	fv, args = s.vs[base], s.vs[base+1:]
	s.vs = s.vs[:base]

call:
	// fv is applied to args.
	if f, ok := fv.(*Fn); ok {
		next, have = f.Def, f.Args
	} else {
		s.fail("a call of a value that is not a function")
	}

	if len(have)+len(args) < next.Arity {
		v = partial(next, have, args)
		goto ascend
	}

	slots, extra = s.makeFrame(next, have, args)

	s.enter()
	// A body whose mark is on top gives the value of this call as its own: this call takes its place.
	if n := len(s.ks); n > 0 && s.ks[n-1].kind == kBody {
		s.held -= int64(cap(s.ks[n-1].env)) * valueSize

		s.putFrame(s.ks[n-1].env)
		s.pop()
	}

	if extra != nil {
		s.held += int64(len(extra)) * valueSize

		s.push({
			kind: kExtra,
			env: extra,
		})
	}

	s.held += int64(cap(slots)) * valueSize

	s.push({
		kind: kBody,
		def: next,
		env: slots,
	})
	s.room()

	node, env = next.Body, slots

	goto descend

ascend:
	// v is what the top of ks waits for.
	if len(s.ks) == 0 {
		return v
	}

	k = &s.ks[len(s.ks)-1]

	switch k.kind {
	case kFirst:
		node, env = k.node, k.env

		s.pop()

		goto first
	case kParts:
		node, env, i = k.node, k.env, int(k.next)+1

		s.pop()

		s.vs = append(s.vs, v)

		goto parts
	case kBody:
		s.held -= int64(cap(k.env)) * valueSize

		s.putFrame(k.env)
		s.pop()

		goto ascend
	case kExtra:
		// The function's result is applied to the rest.
		fv, args = v, k.env
		s.held -= int64(len(args)) * valueSize

		s.pop()

		goto call
	default:
		s.values[k.def.Index] = v

		s.pop()

		goto ascend
	}
}

// apply applies fv to args: the value of the call.
func (s *runState) apply(fv Value, args []Value) Value {
	return s.run(nil, nil, fv, args)
}

// eval gives the value of node in env.
func (s *runState) eval(node *Node, env []Value) Value {
	return s.run(node, env, nil, nil)
}
