package fast

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"slices"

	"proto11/fast/machine"
)

type (
	valueReader struct {
		s []byte
		p int
	}

	// openBlock is a block whose items are being read.
	openBlock struct {
		items []machine.Value
		have int
	}
)

// The format the cache keeps the compiler's values in, which is no part of the machine. A value is a tag byte and:
//
//	small: a signed varint
//	positive and negative: a count and the bytes of the magnitude, for an integer that is no Small
//	bytes: a count and the bytes
//	block: a count and the items
//
// A count is an unsigned varint. Functions and maps have no form: the compiler gives none.
const (
	tagSmall = iota
	tagPositive
	tagNegative
	tagBytes
	tagBlock
)

var errCut = errors.New("the bytes end before the value is complete")

// encodeValue writes a value. What is still to be written is kept in a slice, not on Go's stack, so a value of any depth can be written.
func encodeValue(v machine.Value) ([]byte, error) {
	var out []byte

	for todo := []machine.Value{v}; len(todo) > 0; {
		v, todo = todo[len(todo)-1], todo[:len(todo)-1]

		switch x := v.(type) {
		case machine.Small:
			out = binary.AppendVarint(append(out, tagSmall), int64(x))
		case *big.Int:
			tag := byte(tagPositive)

			if x.Sign() < 0 {
				tag = tagNegative
			}

			b := x.Bytes()
			out = append(binary.AppendUvarint(append(out, tag), uint64(len(b))), b...)
		case machine.Bytes:
			out = append(binary.AppendUvarint(append(out, tagBytes), uint64(len(x))), x...)
		default:
			items, ok := machine.Items(x)
			if !ok {
				return nil, fmt.Errorf("a %T has no form in the cache", x)
			}

			out = binary.AppendUvarint(append(out, tagBlock), uint64(len(items)))

			for _, item := range slices.Backward(items) {
				todo = append(todo, item)
			}
		}
	}

	return out, nil
}

// count reads how many bytes or items follow, each a byte at least, with others still to come after them.
func (r *valueReader) count(others int) (int, error) {
	n, size := binary.Uvarint(r.s[r.p:])
	r.p += max(size, 0)

	if size <= 0 || n > uint64(max(len(r.s)-r.p-others, 0)) {
		return 0, errCut
	}

	return int(n), nil
}

// decodeValue reads bytes that must be exactly one value. The blocks being read are kept in a slice, not on Go's stack, so a value of any depth can be read.
func decodeValue(s []byte) (machine.Value, error) {
	r := valueReader{
		s: s,
	}

	var open []openBlock

	// wanted is how many values are still to begin. Each takes a byte at least, so no count makes room for more than the bytes can hold.
	wanted := 1

	for {
		if r.p >= len(s) {
			return nil, errCut
		}

		tag := s[r.p]
		r.p++

		var v machine.Value

		wanted--

		switch tag {
		case tagSmall:
			n, size := binary.Varint(s[r.p:])
			if size <= 0 {
				return nil, errCut
			}

			r.p += size
			v = machine.Small(n)
		case tagBlock, tagBytes, tagNegative, tagPositive:
			n, err := r.count(wanted)
			if err != nil {
				return nil, err
			}

			if tag == tagBlock {
				if n > 0 {
					open = append(open, {
						items: make([]machine.Value, n),
					})
					wanted += n

					continue
				}

				v = machine.Nil

				break
			}

			b := s[r.p : r.p+n]
			r.p += n

			if tag == tagBytes {
				v = machine.Bytes(b)
				break
			}

			x := (&big.Int{}).SetBytes(b)

			if tag == tagNegative {
				x.Neg(x)
			}

			v = machine.Integer(x)
		default:
			return nil, fmt.Errorf("tag %d is not a value", tag)
		}

		// A value that is complete is an item of the block around it, which may complete that.
		for {
			if len(open) == 0 {
				if r.p < len(s) {
					return nil, errors.New("there are bytes after the value")
				}

				return v, nil
			}

			top := &open[len(open)-1]
			top.items[top.have] = v
			top.have++

			if top.have < len(top.items) {
				break
			}

			v = machine.BlockOf(top.items...)
			open = open[:len(open)-1]
		}
	}
}
