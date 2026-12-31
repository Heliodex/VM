package fast

import "unsafe"

// Bytes made while running, mostly slices, are put into a Value without an allocation each. A Value holds a Bytes by a pointer to a copy of its header, which Go would allocate one at a time. Here the copies are taken from arrays of boxChunk, which is one allocation for all of them.
//
// An array lives while any Value in it does, and keeps the bytes of all of them alive.
type (
	boxes struct {
		free []Bytes
		ints []Small
	}

	// face is how Go lays out an interface value.
	face struct {
		_, data unsafe.Pointer
	}
)

const boxChunk = 16

// emptyBytes is the bytes of none, which keeps no other bytes alive.
var emptyBytes Value = Bytes("")

// emptyInt gives the type of a boxed Small.
var emptyInt Value = Small(0)

// box is s as a Value. A nil boxes allocates each.
func (b *boxes) box(s Bytes) Value {
	if len(s) == 0 {
		return emptyBytes
	}

	if b == nil {
		return s
	}

	if len(b.free) == 0 {
		b.free = make([]Bytes, boxChunk)
	}

	p := &b.free[0]
	*p = s
	b.free = b.free[1:]
	// The type of an interface is taken from a Bytes that is boxed already, and only what it points to is changed.
	v := emptyBytes
	(*face)(unsafe.Pointer(&v)).data = unsafe.Pointer(p)

	return v
}

// small is n as a Value. Go allocates none for 0 to 255.
func (b *boxes) small(n Small) Value {
	if b == nil || uint64(n) < 256 {
		return n
	}

	if len(b.ints) == 0 {
		b.ints = make([]Small, boxChunk)
	}

	p := &b.ints[0]
	*p = n
	b.ints = b.ints[1:]
	v := emptyInt
	(*face)(unsafe.Pointer(&v)).data = unsafe.Pointer(p)

	return v
}
