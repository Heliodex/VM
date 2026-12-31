package machine

import (
	"fmt"
	"reflect"
)

// The stacks of a run: what waits for a value (ks), in chunks, the parts already evaluated (vs), and the frames of bodies, which are used again.

type (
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
)

const (
	// The kinds of cont: an if, let, field or switch waiting for its first part; a call, primitive, make or lookup waiting for one of its parts; a body being evaluated; a call that was given more arguments than the function takes; a top-level value being computed.
	kFirst uint8 = iota
	kParts
	kBody
	kExtra
	kStore
)

const (
	// chunk is how many entries of the stack are kept together.
	chunk = 1 << 12
	// maxPooledFrame is the longest frame that is recycled; a longer one is left to the collector. maxPooled is the most frames of one length that are kept.
	maxPooledFrame = 32
	maxPooled = 1_024
)

var (
	contSize = int64(reflect.TypeFor[cont]().Size())
	valueSize = int64(reflect.TypeFor[Value]().Size())
)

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

// room ends the run if the stack holds more than its limit. It is looked at when a body is entered: every recursion does that, and what one body adds is bounded by the program's size.
func (s *runState) room() {
	if int64(len(s.under)*chunk+len(s.ks))*contSize+int64(len(s.vs))*valueSize+s.held > s.limit {
		panic(stopRun{
			o: {
				Status: "host_limit",
				Message: fmt.Sprintf("the run's stack is over its limit of %d MB; -stack-mb changes the limit", s.limit>>20),
			},
		})
	}
}

// at is the definitions whose bodies are on the stack, the innermost first, each once.
func (s *runState) at() (out []*Def) {
	ks := s.ks
	seen := map[*Def]bool{}

	for n := len(s.under); ; n-- {
		for i := len(ks) - 1; i >= 0; i-- {
			if d := ks[i].def; ks[i].kind == kBody && !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}

		if n == 0 {
			return out
		}

		ks = s.under[n-1]
	}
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

// putFrame gives a frame back to the pool. Its slots are cleared, so the pool keeps no value alive. A frame is given back once, when its body's mark leaves the stack and nothing refers to it any more.
func (s *runState) putFrame(f []Value) {
	if n := cap(f); n < maxPooledFrame && len(s.frames[n]) < maxPooled {
		f = f[:n]

		clear(f)

		s.frames[n] = append(s.frames[n], f)
	}
}

// makeFrame is the frame of a call of def with the arguments it has and those it is given, which are enough, and the arguments that are left over.
func (s *runState) makeFrame(def *Def, have, args []Value) (slots, extra []Value) {
	from := def.Arity - len(have)
	slots = s.getFrame(def.slots)[:def.Arity]

	copy(slots, have)
	copy(slots[len(have):], args[:from])

	if len(args) > from {
		extra = append([]Value(nil), args[from:]...)
	}

	return slots, extra
}
