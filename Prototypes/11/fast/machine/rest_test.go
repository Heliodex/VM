package machine

import (
	"strings"
	"testing"
)

// A slice that ends at the length of what it slices has a function of its own (quick.go), which gives what the primitives give.
func TestSliceToTheLength(t *testing.T) {
	t.Parallel()

	slot := &Node{
		Op: OpLocal,
		Index: 0,
	}
	d := NewDef(0, 2)
	err := d.SetBody(&Node{
		Op: OpPrim,
		Prim: primSlice,
		Kids: {
			slot,
			{
				Op: OpLocal,
				Index: 1,
			},
			{
				Op: OpPrim,
				Prim: primLength,
				Kids: {slot},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	entry := NewDef(1, 1)
	err = entry.SetBody(&Node{
		Op: OpCall,
		Kids: {
			{
				Op: OpGlobal,
				Def: d,
			},
			{
				Op: OpField,
				Index: 0,
				Kids: {slot},
			},
			{
				Op: OpField,
				Index: 1,
				Kids: {slot},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	p := &Program{
		Defs: {d, entry},
		Entry: 1,
	}

	for _, c := range []struct {
		of, from, want Value
		fail string
	}{
		{
			of: Bytes("abc"),
			from: Small(1),
			want: Bytes("bc"),
		},
		{
			of: Bytes("abc"),
			from: Small(3),
			want: Bytes(""),
		},
		{
			of: Bytes("abc"),
			from: Small(4),
			fail: "do not have",
		},
		{
			of: Bytes("abc"),
			from: Small(-1),
			fail: "do not have",
		},
		{
			of: Bytes("abc"),
			from: Nil,
			fail: "not an integer",
		},
		{
			of: Small(7),
			from: Nil,
			fail: "not bytes",
		},
	} {
		o := Run(p, Limits{}, BlockOf(c.of, c.from))

		if c.fail == "" {
			if o.Status != "value" || o.Value != c.want {
				t.Errorf("slice of %v from %v: %s %v %s", c.of, c.from, o.Status, o.Value, o.Message)
			}
		} else if o.Status != "error" || !strings.Contains(o.Message, c.fail) {
			t.Errorf("slice of %v from %v: %s %s, not an error with %q", c.of, c.from, o.Status, o.Message, c.fail)
		}
	}
}
