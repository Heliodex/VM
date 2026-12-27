package fast

// Jets for four list helpers that the corpus runs most (fast/gen/gen.luau, section 10). Each walks its list as the body does, counting the arm each step takes, and gives up on anything the body would treat as an error, so the body runs and gives the error (the rule of decision 11). Each arm's cost is the steps of that arm, counting the entry (fitted to the reference; listjets_test.go checks it on every case).
//
// lenOf (the checker's length, check:lenOf@55):
//
//	if (= (@ l) 1) 0 (+ 1 (lenOf (tl l))): a nil ends the count; a cell adds one and goes on with its tail; any other value adds one, since its tail is nil (tl gives nil for a value that is not a cell), and nil then ends it.

import "slices"

const (
	lenNil = iota
	lenCell
	lenOther
	lenArms
)

// The name environment's lookup and insertion (check:envKid@292 and check:envPut@302). A node is a list of (key . child) pairs. The body refuses a key that is not an integer (the comparison is an error), so the walks give up there, and a value that is not a cell is a list that ends (head gives Err, not an error).

const (
	ekNone = iota // the list ends (or is not a cell): the empty node
	ekFound // the key is found: its child
	ekNext // the key is not this pair's: on to the next
	ekArms
)

const (
	epNone = iota // the list ends: the new pair goes at the end
	epFound // the key is found: the new pair replaces it, and the rest of the list is kept
	epNext // the key is not this pair's: it is kept, and the walk goes on
	epArms
)

var (
	// costEnvKid is the cost of each arm of envKid, in steps, counting its entry.
	costEnvKid = [ekArms]int64{61, 23, 35}

	// costEnvPut is the cost of each arm of envPut, in steps, counting its entry.
	costEnvPut = [epArms]int64{63, 37, 39}

	// costLenOf is the cost of each arm of lenOf, in steps, counting its entry.
	costLenOf = [lenArms]int64{7, 25, 66}
)

// armsCostN is the cost of the arms of a walk, with the costs of each arm.
func armsCostN(w, costs []int64) (total int64) {
	for i := range w {
		total += w[i] * costs[i]
	}

	return
}

// envKidWalk is envKid: the child of the key, or the empty node, and the arms its walk takes.
func envKidWalk(kids, b Value, w *[ekArms]int64) (Value, bool) {
	for {
		c, ok := kids.(*Cell)
		if !ok {
			w[ekNone]++

			return &Con{
				Tag: 0,
				Payload: &Cell{
					Head: NIL,
					Tail: NIL,
				},
			}, true
		}

		p, ok := c.Head.(*Cell)
		if !ok || !isInt(p.Head) || !isInt(b) {
			return nil, false
		}

		if compare(p.Head, b) == 0 {
			w[ekFound]++

			return p.Tail, true
		}

		w[ekNext]++
		kids = c.Tail
	}
}

// lenOfWalk is lenOf: the length, and the arms its walk takes.
func lenOfWalk(l Value, w *[lenArms]int64) (Value, bool) {
	var n int64

	for {
		switch v := l.(type) {
		case NilT:
			w[lenNil]++

			return Small(n), true
		case *Cell:
			w[lenCell]++
			n++
			l = v.Tail
		default:
			// A value that is not a list: one more, and the tail of it is nil, which ends the count (its own entry is the nil arm).
			w[lenOther]++
			w[lenNil]++

			return Small(n + 1), true
		}
	}
}

// rebuildBefore puts the pairs before the key in front of the rest: the rest is shared.
func rebuildBefore(before []Value, rest Value) Value {
	out := rest

	for _, b := range slices.Backward(before) {
		out = &Cell{
			Head: b,
			Tail: out,
		}
	}

	return out
}

// envPutWalk is envPut: the list with the pair (b . child) put in, and the arms its walk takes. The pairs before the key are rebuilt, and the rest is shared, as the body builds it.
func envPutWalk(kids, b, child Value, w *[epArms]int64) (Value, bool) {
	var before []Value

	for {
		c, ok := kids.(*Cell)

		// The pair being put in.
		pair := &Cell{
			Head: b,
			Tail: child,
		}

		if !ok {
			w[epNone]++

			return rebuildBefore(before, &Cell{
				Head: pair,
				Tail: NIL,
			}), true
		}

		p, ok := c.Head.(*Cell)
		if !ok || !isInt(p.Head) || !isInt(b) {
			return nil, false
		}

		if compare(p.Head, b) == 0 {
			w[epFound]++

			return rebuildBefore(before, &Cell{
				Head: pair,
				Tail: c.Tail,
			}), true
		}

		w[epNext]++

		before = append(before, c.Head)
		kids = c.Tail
	}
}

func init() {
	// check:lenOf@55: arity 1.
	register("3b4dfddda8b88551ed372239805d957727a1d0c1eee7ecc0ce2be8042e594878", func(args []Value) (Value, int64, bool) {
		var w [lenArms]int64

		res, ok := lenOfWalk(args[0], &w)
		if !ok {
			return nil, 0, false
		}

		return res, armsCostN(w[:], costLenOf[:]), true
	})

	// check:envKid@292: arity 2, (kids, b).
	register("54e4289f782ecc8177dbf10a05bc1131c263b3a7040892ba0e28c9817164e6c1", func(args []Value) (Value, int64, bool) {
		var w [ekArms]int64

		res, ok := envKidWalk(args[0], args[1], &w)
		if !ok {
			return nil, 0, false
		}

		return res, armsCostN(w[:], costEnvKid[:]), true
	})

	// check:envPut@302: arity 3, (kids, b, child).
	register("4aa09bfafce14eb662abb331a7d9ddd9915de08d4fe458211861e7e2d2fb9185", func(args []Value) (Value, int64, bool) {
		var w [epArms]int64

		res, ok := envPutWalk(args[0], args[1], args[2], &w)
		if !ok {
			return nil, 0, false
		}

		return res, armsCostN(w[:], costEnvPut[:]), true
	})
}
