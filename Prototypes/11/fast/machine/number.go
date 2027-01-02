package machine

import "math/big"

// appendMagnitude appends the magnitude of x, whatever its sign.
func appendMagnitude(out []byte, x *big.Int) []byte {
	b := x.Bytes()
	bits := x.BitLen()

	for from := 0; ; from += 7 {
		var g byte

		if at, shift := len(b)-1-from/8, from%8; at >= 0 {
			g = b[at] >> shift

			if shift > 1 && at > 0 {
				g |= b[at-1] << (8 - shift)
			}
		}

		if g &= 127; from+7 >= bits {
			return append(out, g)
		}

		out = append(out, g|128)
	}
}

// Magnitudes (../../SPEC.md section 8.1): groups of 7 bits, the least significant first, the top bit set on every byte but the last. Reading and writing one take time that grows with its length.

// bigOf is the number of 7-bit groups.
func bigOf(groups []byte) *big.Int {
	// The bytes of a big.Int come with the most significant first.
	out := make([]byte, (7*len(groups)+7)/8)

	for i, g := range groups {
		at, shift := len(out)-1-7*i/8, 7*i%8
		out[at] |= g << shift

		if shift > 1 {
			out[at-1] |= g >> (8 - shift)
		}
	}

	return (&big.Int{}).SetBytes(out)
}
