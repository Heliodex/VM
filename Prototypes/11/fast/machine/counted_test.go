package machine

import (
	"runtime"
	"testing"
)

// A run ends by what is counted of its stack, so that must not be much less than what Go's stack takes, whatever the shape of the recursion (run.go). Go allows the stack four times the limit. Each shape here recurses until 48 MB are counted, and Go's stack, which is a power of two, must then be at most 128 MB.
//
// It is not run beside others, as it reads how much stack there is in all.
func TestStackCounted(t *testing.T) {
	var (
		x = &Node{
			Op: OpLocal,
		}
		zero = &Node{
			Op: OpLit,
			Lit: Small(0),
		}
		one = &Node{
			Op: OpLit,
			Lit: Small(1),
		}
	)

	// second is the function of definition 1, which each case gives its place.
	second := &Node{
		Op: OpGlobal,
	}

	of := func(op int, parts ...*Node) *Node {
		return {
			Op: OpPrim,
			Prim: op,
			Kids: parts,
		}
	}
	form := func(op Op, parts ...*Node) *Node {
		return {
			Op: op,
			Kids: parts,
		}
	}

	// Each is the body of f x but for the test of x, given f and the call f (x - 1).
	for name, shape := range map[string]func(f, call *Node) *Node{
		"a sum": func(_, call *Node) *Node {
			return of(primAdd, zero, call)
		},
		"a block": func(_, call *Node) *Node {
			return form(OpMake, zero, call)
		},
		"a function not named": func(f, _ *Node) *Node {
			return of(primAdd, zero, form(OpCall, form(OpIf, one, f, f), of(primSub, x, one)))
		},
		"more arguments than it takes": func(f, _ *Node) *Node {
			return of(primAdd, zero, form(OpCall, second, x, of(primSub, x, one)))
		},
		"a switch": func(_, call *Node) *Node {
			return {
				Op: OpSwitch,
				Kids: {call, zero, zero},
				Labels: {5},
			}
		},
		"a map": func(_, call *Node) *Node {
			return of(primPut, of(primEmpty), zero, call)
		},
	} {
		// 0 is f, and 1 gives it, so that a call of 1 with two arguments has one more than it takes.
		defs := []*Def{NewDef(0, 1), NewDef(1, 1)}
		f := &Node{
			Op: OpGlobal,
			Def: defs[0],
		}
		second.Def = defs[1]
		body := shape(f, form(OpCall, f, of(primSub, x, one)))

		if err := defs[1].SetBody(f); err != nil {
			t.Fatal(err)
		}

		if err := defs[0].SetBody(form(OpIf, of(primEq, x, zero), zero, body)); err != nil {
			t.Fatal(err)
		}

		var before, after runtime.MemStats

		done := make(chan Outcome)
		depth := (48 << 20) / defs[0].deep

		runtime.GC()
		runtime.ReadMemStats(&before)

		go func() {
			o := Run(&Program{
				Defs: defs,
			}, Limits{}, Small(depth))

			runtime.ReadMemStats(&after)

			done <- o
		}()

		if o := <-done; o.Status != "value" && o.Status != "error" {
			t.Error(name, ": ", o.Status, " ", o.Message)
		}

		if grown := int64(after.StackInuse) - int64(before.StackInuse); grown > 129<<20 {
			t.Error(name, ": ", grown>>20, " MB of Go's stack for 48 MB counted")
		}
	}
}

// A frame may be longer than the frames are kept in at a time, and calls, in tail position or not, go between such frames and short ones.
func TestLongFrames(t *testing.T) {
	t.Parallel()

	const slots = 3 * chunk

	// long n = let n … let n (if n == 0 then 0 else 1 + short (n - 1)), and short n = long n.
	long, short := NewDef(0, 1), NewDef(1, 1)
	x := &Node{
		Op: OpLocal,
		Index: slots,
	}
	one := &Node{
		Op: OpLit,
		Lit: Small(1),
	}
	zero := &Node{
		Op: OpLit,
		Lit: Small(0),
	}
	less := &Node{
		Op: OpPrim,
		Prim: primSub,
		Kids: {x, one},
	}
	body := &Node{
		Op: OpIf,
		Kids: {
			{
				Op: OpPrim,
				Prim: primEq,
				Kids: {x, zero},
			},
			zero,
			{
				Op: OpPrim,
				Prim: primAdd,
				Kids: {
					one,
					{
						Op: OpCall,
						Kids: {
							{
								Op: OpGlobal,
								Def: short,
							},
							less,
						},
					},
				},
			},
		},
	}

	for i := slots - 1; i >= 0; i-- {
		body = &Node{
			Op: OpLet,
			Kids: {
				{
					Op: OpLocal,
					Index: i,
				},
				body,
			},
		}
	}

	err := long.SetBody(body)
	if err != nil {
		t.Fatal(err)
	}

	err = short.SetBody(&Node{
		Op: OpCall,
		Kids: {
			{
				Op: OpGlobal,
				Def: long,
			},
			{
				Op: OpLocal,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if o := Run(&Program{
		Defs: {long, short},
		Entry: 1,
	}, Limits{}, Small(20)); o.Status != "value" || o.Value != Small(20) {
		t.Error(o.Status, o.Message, o.Value)
	}
}
