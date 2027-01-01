package machine

import "math/big"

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

func isInt(v Value) bool {
	switch v.(type) {
	case *big.Int, Small:
		return true
	}

	return false
}

// sign is the sign of an integer: -1, 0 or 1.
func sign(v Value) int {
	switch x := v.(type) {
	case *big.Int:
		return x.Sign()
	case Small:
		switch {
		case x < 0:
			return -1
		case x > 0:
			return 1
		}

		return 0
	}

	panic("machine: sign of a value that is not an integer")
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

// add, sub and mul are exact. The fast path is on Small; an overflow goes to math/big.
func add(a, b Value) Value {
	if x, ok := a.(Small); ok {
		if y, ok := b.(Small); ok {
			if s := x + y; y >= 0 && s >= x || y < 0 && s < x {
				return s
			}
		}
	}

	return Integer((&big.Int{}).Add(asBig(a), asBig(b)))
}

func sub(a, b Value) Value {
	if x, ok := a.(Small); ok {
		if y, ok := b.(Small); ok {
			if d := x - y; y >= 0 && d <= x || y < 0 && d > x {
				return d
			}
		}
	}

	return Integer((&big.Int{}).Sub(asBig(a), asBig(b)))
}

func mul(a, b Value) Value {
	if x, ok := a.(Small); ok {
		if y, ok := b.(Small); ok {
			// Both fit in 32 bits, so the product fits in 64.
			if x >= -(1<<31) && x < 1<<31 && y >= -(1<<31) && y < 1<<31 {
				return x * y
			}
		}
	}

	return Integer((&big.Int{}).Mul(asBig(a), asBig(b)))
}

// compare is -1, 0 or 1 as a is less than, equal to or greater than b.
func compare(a, b Value) int {
	if x, ok := a.(Small); ok {
		if y, ok := b.(Small); ok {
			switch {
			case x < y:
				return -1
			case x > y:
				return 1
			}

			return 0
		}
	}

	return asBig(a).Cmp(asBig(b))
}

// floorDivMod rounds the quotient down, and gives the remainder the sign of the divisor, so a = b*div + mod. The divisor must not be zero.
func floorDivMod(a, b Value) (Value, Value) {
	if x, ok := a.(Small); ok {
		if y, ok := b.(Small); ok && !(x == -1<<63 && y == -1) {
			q := x / y
			r := x % y

			if r != 0 && r < 0 != (y < 0) {
				q--
				r += y
			}

			return q, r
		}
	}

	y := asBig(b)
	q, r := (&big.Int{}).QuoRem(asBig(a), y, &big.Int{})

	if r.Sign() != 0 && r.Sign() < 0 != (y.Sign() < 0) {
		q.Sub(q, big.NewInt(1))
		r.Add(r, y)
	}

	return Integer(q), Integer(r)
}

// A Small outside 0 to 255 takes an allocation to be made a Value, and counters and positions are mostly not far outside it. Those from -boxLow to boxHigh are made once, for all runs.
const (
	boxLow = 256
	boxHigh = 4096
)

var boxed = func() (t [boxLow + boxHigh]Value) {
	for i := range t {
		t[i] = Small(i - boxLow)
	}

	return t
}()

// box is x as a Value.
func box(x Small) Value {
	if i := uint64(x + boxLow); i < uint64(len(boxed)) {
		return boxed[i]
	}

	return x
}
