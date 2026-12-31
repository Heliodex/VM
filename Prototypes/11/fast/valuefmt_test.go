package fast

import (
	"math/big"
	"strings"
	"testing"

	"proto11/fast/machine"
)

// Each kind of value the cache keeps is read back as it was, and nothing else is read.
func TestValueFormat(t *testing.T) {
	t.Parallel()

	large := (&big.Int{}).Lsh(big.NewInt(1), 100)
	v := machine.BlockOf(
		machine.Small(0),
		machine.Small(-3),
		machine.Small(1<<62),
		machine.Integer(large),
		machine.Integer((&big.Int{}).Neg(large)),
		machine.Nil,
		machine.Bytes(""),
		machine.Bytes("\x00é"+strings.Repeat("x", 300)),
		machine.BlockOf(machine.Small(1)),
		machine.BlockOf(machine.Small(1), machine.Nil),
	)

	b, err := encodeValue(v)
	if err != nil {
		t.Fatal(err)
	}

	back, err := decodeValue(b)
	if err != nil || formatValue(back) != formatValue(v) {
		t.Fatalf("%s read back as %s, %v", formatValue(v), formatValue(back), err)
	}

	for n := range len(b) {
		if _, err := decodeValue(b[:n]); err == nil {
			t.Fatalf("%d of %d bytes are a value", n, len(b))
		}
	}

	// Counts that each claim all the bytes there are do not make room for them all.
	var claims []byte

	for range 100_000 {
		claims = append(claims, tagBlock, 0xa0, 0x8d, 0x06)
	}

	for name, b := range map[string][]byte{
		"no tag of a value": {99},
		"bytes after": {tagSmall, 0, 0},
		"a huge count": {tagBlock, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01},
		"claims": claims,
	} {
		if _, err := decodeValue(b); err == nil {
			t.Errorf("%s is read", name)
		}
	}

	for _, v := range []machine.Value{(*machine.Map)(nil), &machine.Fn{}} {
		if _, err := encodeValue(v); err == nil {
			t.Errorf("%T is written", v)
		}
	}
}

// No bytes crash the reader of the cache's values. Go test -fuzz FuzzValue tries more.
func FuzzValue(f *testing.F) {
	b, err := encodeValue(machine.BlockOf(machine.Small(1), machine.Bytes("a"), machine.ListOf(machine.Nil)))
	if err != nil {
		f.Fatal(err)
	}

	f.Add(b)
	f.Fuzz(func(t *testing.T, b []byte) {
		if v, err := decodeValue(b); err == nil {
			if _, err := encodeValue(v); err != nil {
				t.Fatal(err)
			}
		}
	})
}
