package fast

import "testing"

// A map with keys of every kind survives the binary format.
func TestKeyEncoding(t *testing.T) {
	t.Parallel()

	keys := []Value{
		Small(-3),
		Small(7),
		NIL,
		&Cell{
			Head: Small(1),
			Tail: NIL,
		},
		&Con{
			Tag:     2,
			Payload: NIL,
		},
	}

	var m *Map

	for i := range keys {
		m = m.Put(keys[len(keys)-1-i], Small(i))
	}

	b, err := EncodeValue(m)
	if err != nil {
		t.Fatal(err)
	}

	back, err := DecodeValue(b)
	if err != nil {
		t.Fatal(err)
	}

	if same, msg := deepEqual(back, m); !same {
		t.Fatal("not the same map", msg)
	}
}
