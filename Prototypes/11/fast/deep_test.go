package fast

import (
	"runtime/debug"
	"strings"
	"testing"

	"proto11/fast/machine"
)

// No depth of what the compiler gives may crash the tools that read it. These give Go's stack far less than a recursion this deep would take, so that one that is left kills the test.
const deepness = 100_000

// A chain of files is followed, however long, and an error says which led to it.
func TestUseChain(t *testing.T) {
	stages, err := SeedStages()
	if err != nil {
		t.Fatal(err)
	}

	load := func(path string) (string, bool) {
		text, ok := map[string]string{"a.l3": "use b\n", "b.l3": "use c\nuse d\n", "c.l3": ""}[path]

		return text, ok
	}
	_, err = Compile(stages, load, "a.l3")

	if err == nil || !strings.HasPrefix(err.Error(), "a.l3: b.l3: cannot find d.l3") {
		t.Fatal(err)
	}
}

func shallowStack(t *testing.T) {
	old := debug.SetMaxStack(4 << 20)

	t.Cleanup(func() {
		debug.SetMaxStack(old)
	})
}

// The linker reads what the compiler gives, which is as deep as the source.
func TestDeepModule(t *testing.T) {
	shallowStack(t)

	body := ctor(fmArg, machine.Small(0))

	for i := range deepness {
		switch i % 5 {
		case 0:
			body = ctor(fmMake, machine.ListOf(body))
		case 1:
			body = ctor(fmField, machine.Small(0), body)
		case 2:
			body = ctor(fmSwitch, ctor(fmLit, machine.Small(1)), machine.ListOf(record(machine.Small(2), ctor(fmFall)), record(machine.Small(1), body)), ctor(fmLit, machine.Small(0)))
		case 3:
			body = ctor(fmLet, body, ctor(fmArg, machine.Small(1)))
		case 4:
			body = ctor(fmCall, ctor(fmGlobal, machine.Small(1)), machine.ListOf(body))
		}
	}

	p, _, err := link(record(machine.Small(0), machine.Small(2), machine.ListOf(
		record(machine.Small(0), machine.Small(1), machine.Small(0), body),
		record(machine.Small(1), machine.Small(1), machine.Small(0), ctor(fmArg, machine.Small(0))),
	)))
	if err != nil {
		t.Fatal(err)
	}

	if out := machine.Run(p, machine.Limits{}, machine.Small(7)); out.Status != "value" || out.Value != machine.Small(7) {
		t.Fatal(out.Status, out.Message)
	}

	machine.EncodeProgram(p)
}

// The type of a property's variable may be as deep as the source writes it.
func TestDeepType(t *testing.T) {
	shallowStack(t)

	v := ctor(1, machine.Bytes("Int"), machine.Nil)

	for range deepness {
		v = ctor(1, machine.Bytes("list"), machine.ListOf(v))
	}

	if got := readGenType(v); got.size <= maxTypeSize {
		t.Fatal(got.size)
	}
}

// Values nested deeply in each kind that the compiler gives are written for the cache and read back.
func TestDeepValue(t *testing.T) {
	shallowStack(t)

	var v machine.Value = machine.Small(1)

	for i := range deepness {
		switch i % 5 {
		case 0:
			v = machine.BlockOf(v, machine.Nil)
		case 1:
			v = machine.BlockOf(machine.Small(2), v)
		case 2:
			v = ctor(1, v)
		case 3:
			v = machine.BlockOf(v)
		case 4:
			v = machine.BlockOf(machine.Small(0), v, machine.Bytes("a"))
		}
	}

	b, err := encodeValue(v)
	if err != nil {
		t.Fatal(err)
	}

	back, err := decodeValue(b)
	if err != nil {
		t.Fatal(err)
	}

	if formatValue(v) != formatValue(back) {
		t.Fatal("read back another value")
	}

	for _, n := range []int{len(b) / 2, len(b) - 1} {
		if _, err := decodeValue(b[:n]); err == nil {
			t.Fatal("a value cut short is read")
		}
	}

	// A list and a chain of pairs that is no list are written in time that grows with their length.
	for _, end := range []machine.Value{machine.Nil, machine.Small(0)} {
		long := end

		for range deepness {
			long = machine.BlockOf(machine.Small(1), long)
		}

		if len(formatValue(long)) < 2*deepness {
			t.Fatal("too short")
		}
	}
}
