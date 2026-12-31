package machine

import (
	"bytes"
	"math/big"
	"math/rand/v2"
	"testing"
)

// Magnitudes of every length about a byte's and a word's are the groups of 7 bits that SPEC.md section 8.1 says, and are read back.
func TestMagnitudes(t *testing.T) {
	t.Parallel()

	r := rand.New(rand.NewPCG(5, 6))

	for bits := range 200 {
		x := &big.Int{}

		if bits > 0 {
			x.SetBit(x, bits-1, 1)

			for i := range bits - 1 {
				x.SetBit(x, i, uint(r.IntN(2)))
			}
		}

		// The same, one group at a time.
		var want []byte

		for rest := (&big.Int{}).Set(x); ; {
			g := byte(rest.Bit(0) | rest.Bit(1)<<1 | rest.Bit(2)<<2 | rest.Bit(3)<<3 | rest.Bit(4)<<4 | rest.Bit(5)<<5 | rest.Bit(6)<<6)

			if rest.Rsh(rest, 7); rest.Sign() == 0 {
				want = append(want, g)
				break
			}

			want = append(want, g|128)
		}

		got := appendMagnitude(nil, x)
		if !bytes.Equal(got, want) {
			t.Fatalf("%v is written % x, not % x", x, got, want)
		}

		groups := make([]byte, len(got))

		for i, b := range got {
			groups[i] = b & 127
		}

		if back := bigOf(groups); back.Cmp(x) != 0 {
			t.Fatalf("%v read back as %v", x, back)
		}
	}
}
