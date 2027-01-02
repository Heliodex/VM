package machine

import (
	"cmp"
	"math/big"
)

const (
	boxHigh = 4_096
	// A Small outside 0 to 255 takes an allocation to be made a Value, and counters and positions are mostly not far outside it. Those from -boxLow to boxHigh are made once, for all runs.
	boxLow = 256
)

var boxed = func() (t [boxLow + boxHigh]Value) {
	for i := range t {
		t[i] = Small(i - boxLow)
	}

	return t
}()

// Integers: a Small while it fits, and a *big.Int otherwise.

// Bool is the integer 1 for true, and 0 for false.
func Bool(b bool) Value {
	if b {
		return Small(1)
	}

	return Small(0)
}

// Integer is b as a Value: a Small when it fits in int64, so the representation is unique. b is not to be changed afterwards.
func Integer(b *big.Int) Value {
	if b.IsInt64() {
		return Small(b.Int64())
	}

	return b
}

// asBig is an integer as a *big.Int, which is only to be read: it may be the value itself.
func asBig(v Value) *big.Int {
	switch x := v.(type) {
	case *big.Int:
		return x
	case Small:
		return big.NewInt(int64(x))
	}

	panic("machine: an integer is wanted")
}

// box is x as a Value.
func box(x Small) Value {
	if i := uint64(x + boxLow); i < uint64(len(boxed)) {
		return boxed[i]
	}

	return x
}

// compare is -1, 0 or 1 as a is less than, equal to or greater than b.
func compare(a, b Value) int {
	if x, ok := a.(Small); ok {
		if y, ok := b.(Small); ok {
			return cmp.Compare(x, y)
		}
	}

	return asBig(a).Cmp(asBig(b))
}

func isInt(v Value) bool {
	switch v.(type) {
	case *big.Int, Small:
		return true
	}

	return false
}

// small is add to mod of two integers that fit in an int64, and false when the result may not, or there is none.
func small(op int, x, y Small) (Small, bool) {
	switch op {
	case primAdd:
		r := x + y

		return r, y >= 0 && r >= x || y < 0 && r < x
	case primSub:
		r := x - y

		return r, y >= 0 && r <= x || y < 0 && r > x
	case primMul:
		// Both fit in 32 bits, so the product fits in 64.
		return x * y, x >= -(1<<31) && x < 1<<31 && y >= -(1<<31) && y < 1<<31
	}

	// Division by zero is an error, and by -1 may not fit.
	if y == 0 || y == -1 {
		return 0, false
	}

	// The quotient is rounded down, and the remainder has the sign of the divisor.
	r := x % y
	less := r != 0 && r < 0 != (y < 0)

	if op == primMod {
		if less {
			r += y
		}

		return r, true
	}

	q := x / y

	if less {
		q--
	}

	return q, true
}

// calculate is add to mod of two integers, exactly, or the message when there is no result.
func calculate(op int, a, b Value) (Value, string) {
	if x, ok := a.(Small); ok {
		if y, ok := b.(Small); ok {
			if r, ok := small(op, x, y); ok {
				return r, ""
			}
		}
	}

	x, y, z := asBig(a), asBig(b), &big.Int{}

	switch op {
	case primAdd:
		return Integer(z.Add(x, y)), ""
	case primSub:
		return Integer(z.Sub(x, y)), ""
	case primMul:
		return Integer(z.Mul(x, y)), ""
	}

	if y.Sign() == 0 {
		if op == primMod {
			return nil, "modulus by zero"
		}

		return nil, "division by zero"
	}

	q, r := z.QuoRem(x, y, &big.Int{})
	if r.Sign() != 0 && r.Sign() != y.Sign() {
		q.Sub(q, big.NewInt(1))
		r.Add(r, y)
	}

	if op == primMod {
		return Integer(r), ""
	}

	return Integer(q), ""
}
