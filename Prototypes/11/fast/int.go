package fast

import "math/big"

// isInt reports whether v is an integer.
func isInt(v Value) bool {
	switch v.(type) {
	case *big.Int, Small:
		return true
	}

	return false
}

// norm gives a big.Int as a Value: a Small when it fits in int64, so the representation is unique.
func norm(b *big.Int) Value {
	if b.IsInt64() {
		return Small(b.Int64())
	}

	return b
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

	panic("fast: sign of a value that is not an integer")
}

// toBig is an integer as a *big.Int. It is a fresh value, so the caller may change it.
func toBig(v Value) *big.Int {
	switch x := v.(type) {
	case *big.Int:
		return (&big.Int{}).Set(x)
	case Small:
		return big.NewInt(int64(x))
	}

	panic("fast: toBig of a value that is not an integer")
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

	return norm((&big.Int{}).Add(toBig(a), toBig(b)))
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

	return toBig(a).Cmp(toBig(b))
}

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

	x := toBig(a)
	y := toBig(b)
	q, r := (&big.Int{}).QuoRem(x, y, &big.Int{})

	if r.Sign() != 0 && r.Sign() < 0 != (y.Sign() < 0) {
		q.Sub(q, big.NewInt(1))
		r.Add(r, y)
	}

	return norm(q), norm(r)
}

// divFloor and modFloor round the quotient down, and give the remainder the sign of the divisor, so a = b*div + mod. The divisor must not be zero.
func divFloor(a, b Value) Value {
	q, _ := floorDivMod(a, b)

	return q
}

func modFloor(a, b Value) Value {
	_, r := floorDivMod(a, b)

	return r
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

	return norm((&big.Int{}).Mul(toBig(a), toBig(b)))
}

func sub(a, b Value) Value {
	if x, ok := a.(Small); ok {
		if y, ok := b.(Small); ok {
			if d := x - y; y >= 0 && d <= x || y < 0 && d > x {
				return d
			}
		}
	}

	return norm((&big.Int{}).Sub(toBig(a), toBig(b)))
}
