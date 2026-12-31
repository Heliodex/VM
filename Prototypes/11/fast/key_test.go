package fast

import (
	"strings"
	"testing"
)

func TestFunctionKey(t *testing.T) {
	t.Parallel()

	c, err := NewCompiler(testStages(t), func(string) (string, bool) {
		return source("", "fn x\n\t(mapPut mapEmpty (fn y\n\t\ty) x)"), true
	}).Compile("main.l2")
	if err != nil {
		t.Fatal(err)
	}

	if o := Run(c.Program, Small(1), Unlimited); o.Status != "error" || !strings.Contains(o.Message, "map key") {
		t.Fatal(o.Status, o.Message)
	}
}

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
			Tag: 2,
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

// Keys that are data: strings, pairs and constructors, kept apart and found again, in one order.
func TestKeys(t *testing.T) {
	t.Parallel()

	v, err := build(t, {
		"main.l2": source("", "fn x\n\tlet m = (mapPut (mapPut (mapPut mapEmpty \"ab\" 1) \"a\" 2) \"ab\" 30)\n\tlet p = (mapPut mapEmpty ⟨x (Ok \"k\")⟩ 10)\n\t(+ (mapGet m \"ab\" 0) (+ (mapGet m \"a\" 0) (+ (mapGet m \"b\" 0) (mapGet p ⟨1 (Ok \"k\")⟩ 0))))"),
	})
	if err != nil {
		t.Fatal(err)
	}

	if v != Small(42) {
		t.Fatal(v)
	}
}
