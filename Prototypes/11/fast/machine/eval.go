package machine

import (
	"fmt"
	"sync/atomic"
)

// The evaluator. The machine keeps its own stack of what waits for a value (ks) beside a stack of the parts already evaluated (vs), so how deep a program recurses is bounded by StackLimit and not by Go's stack. The parts of a form are evaluated in the order written (../../SPEC.md section 3.2). Errors, running out of time and running out of stack end the run by a panic, which Run recovers.
//
// A call whose value is the value of the body that makes it finds that body's mark on top of the stack, and takes its place, so a loop of any length uses the stack of one call.
//
// A node that calls nothing and is not tall (Node.simple) is evaluated by Go's own recursion, as the function made of it (quick.go).
//
// A run may have a time limit, which is looked at when a function or a top-level value is entered: nothing else repeats.
type (
	// runState is one run: the flag that its time is over, its stacks, and what it has computed.
	runState struct {
		late *atomic.Bool
		vs []Value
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

	// stopRun is the panic that ends a run with an outcome other than a value.
	stopRun struct {
		o Outcome
	}
)

// partial gives the function of def with the arguments it has, when they are fewer than its arity.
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

// enter is the entry of a function or of a top-level value: the run ends if its time is over.
func (s *runState) enter() {
	if s.late != nil && s.late.Load() {
		panic(stopRun{
			o: {
				Status: "timeout",
			},
		})
	}
}

func (s *runState) fail(msg string) {
	panic(stopRun{
		o: {
			Status: "error",
			Message: msg,
		},
	})
}

// run applies fv to args, and evaluates everything that leads to, until the value is there. The stacks are empty when it starts.
func (s *runState) run(fv Value, args []Value) (v Value) {
	var (
		node *Node
		env []Value
		i, base int
		def, next *Def
		have, slots, extra []Value
		k *cont
	)

	goto call

descend:
	// The value of node in env is wanted.
	if node.simple() {
		v = node.eval(s, env)
		goto ascend
	}

	switch node.Op {
	case OpMake:
		if node.Lit != nil {
			v = node.Lit
			goto ascend
		}

		i = 0
		goto parts
	case OpCall, OpLookup, OpPrim:
		i = 0
		goto parts
	case OpField, OpIf, OpLet, OpSwitch:
		if first := node.Kids[0]; first.simple() {
			v = first.eval(s, env)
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

		env = s.getFrame(def.slots)[:0]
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

		node = def.body

		goto descend
	case OpFall:
		// Nothing of the case it gives up is left to do: a fall is the last thing its case does.
		env = env[:node.fallSlots]
		node = node.fall

		goto descend
	case OpLit:
		v = node.Lit
		goto ascend
	case OpLocal:
		v = env[node.Index]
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
		if kid.simple() {
			s.vs = append(s.vs, kid.eval(s, env))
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
		res, msg := prim(node.Prim, s.vs[base:])
		if msg != "" {
			s.fail(msg)
		}

		s.vs = s.vs[:base]
		v = res

		goto ascend
	}

	if node.Op == OpMake {
		v = BlockOf(s.vs[base:]...)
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

	node, env = next.body, slots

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
