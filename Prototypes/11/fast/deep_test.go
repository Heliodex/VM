package fast

import (
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

// No depth of a program or a value may crash the machine (../SPEC.md section 7). These give Go's stack far less than a recursion this deep would take, so that one that is left kills the test.
const deepness = 300_000

// A chain of files is followed, however long, and an error says which led to it.
func TestUseChain(t *testing.T) {
	stages, err := L3Stages()
	if err != nil {
		t.Fatal(err)
	}

	load := func(path string) (string, bool) {
		text, ok := map[string]string{"a.l3": "use b\n", "b.l3": "use c\nuse d\n", "c.l3": ""}[path]

		return text, ok
	}
	_, err = CompileL3(stages, load, "a.l3")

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

	body := ctor(fmArg, Small(0))

	for i := range deepness {
		switch i % 5 {
		case 0:
			body = ctor(fmMake, listOf({body}))
		case 1:
			body = ctor(fmField, Small(0), body)
		case 2:
			body = ctor(fmSwitch, ctor(fmLit, Small(1)), listOf({record(Small(2), ctor(fmFall)), record(Small(1), body)}), ctor(fmLit, Small(0)))
		case 3:
			body = ctor(fmLet, body, ctor(fmArg, Small(1)))
		case 4:
			body = ctor(fmCall, ctor(fmGlobal, Small(1)), listOf({body}))
		}
	}

	m, err := ModuleOf(record(Small(0), Small(2), listOf({
		record(Small(0), Small(1), Small(0), body),
		record(Small(1), Small(1), Small(0), ctor(fmArg, Small(0))),
	})))
	if err != nil {
		t.Fatal(err)
	}

	p, err := Link(m)
	if err != nil {
		t.Fatal(err)
	}

	if out := Run(p, Small(7)); out.Status != "value" || out.Value != Small(7) {
		t.Fatal(out.Status, out.Message)
	}

	if _, err := EncodeProgram(p); err != nil {
		t.Fatal(err)
	}
}

// Programs nested deeply in each form and in each part that can hold one: they are read, checked, run and written again. open goes before the inner form and end after it.
func TestDeepProgram(t *testing.T) {
	shallowStack(t)

	arg := []byte{fArg, 0}
	one := []byte{fLit, cPos, 1}
	zero := []byte{fLit, cPos, 0}

	for _, c := range []struct {
		name string
		open, end []byte
		want string
	}{
		{
			name: "field",
			open: {fField, 0, fMake, 1},
			end: nil,
			want: "7",
		},
		{
			name: "field of field",
			open: {fMake, 1},
			end: nil,
			want: "",
		},
		{
			name: "if condition",
			open: {fIf},
			end: slices.Concat(one, zero),
			want: "",
		},
		{
			name: "if branch",
			open: slices.Concat([]byte{fIf}, one),
			end: zero,
			want: "7",
		},
		{
			name: "let value",
			open: {fLet},
			end: {fArg, 1},
			want: "7",
		},
		{
			name: "let body",
			open: slices.Concat([]byte{fLet}, zero),
			end: nil,
			want: "7",
		},
		{
			name: "prim",
			open: {fPrim, 0},
			end: zero,
			want: "7",
		},
		{
			name: "call argument",
			open: {fCall, 1, fGlobal, 1},
			end: nil,
			want: "7",
		},
		{
			name: "call function",
			open: {fCall, 0},
			end: nil,
			want: "<fn>",
		},
		{
			name: "switch subject",
			open: {fSwitch},
			end: slices.Concat([]byte{0}, zero),
			want: "0",
		},
		{
			name: "switch case",
			open: slices.Concat([]byte{fSwitch}, zero, []byte{1, 0}),
			end: zero,
			want: "7",
		},
		{
			name: "switch default",
			open: slices.Concat([]byte{fSwitch}, zero, []byte{0}),
			end: nil,
			want: "7",
		},
		{
			name: "fall",
			open: slices.Concat([]byte{fSwitch}, zero, []byte{1, 0}),
			end: {fFall},
			want: "",
		},
		{
			name: "lookup found",
			open: slices.Concat([]byte{fLookup, fPrim, 8, fPrim, 7}, zero, zero, zero),
			end: zero,
			want: "7",
		},
		{
			name: "lookup key",
			open: slices.Concat([]byte{fLookup, fPrim, 7}),
			end: slices.Concat(zero, arg),
			want: "7",
		},
	} {
		// The body of the entry, and a definition that gives its argument back.
		b := []byte{programHeader, 2, 1}

		for range deepness {
			b = append(b, c.open...)
		}

		switch c.name {
		case "switch subject":
			b = append(b, zero...)
		case "call function":
			b = append(b, fGlobal, 1)
		default:
			b = append(b, arg...)
		}

		for range deepness {
			b = append(b, c.end...)
		}

		b = append(b, 1, fArg, 0, 0)
		p, err := DecodeProgram(b)

		if c.name == "fall" {
			// The fall ends up in the default, which is not a fall point.
			b = slices.Concat([]byte{programHeader, 1, 1}, slices.Repeat(c.open, deepness), []byte{fFall}, slices.Repeat(arg, deepness), []byte{0})
			p, err = DecodeProgram(b)
		}

		if err != nil {
			t.Fatal(c.name, ": ", err)
		}

		again, err := EncodeProgram(p)
		if err != nil || !slices.Equal(again, b) {
			t.Fatal(c.name, ": written as other bytes, ", err)
		}

		switch out := Run(p, Small(7)); {
		case c.want == "" && c.name != "fall" && c.name != "if condition" && c.name != "field of field":
			t.Fatal(c.name, ": no result is expected")
		case out.Status != "value":
			t.Fatal(c.name, ": ", out.Status, " ", out.Message)
		case c.want != "" && FormatValue(out.Value) != c.want:
			t.Fatal(c.name, ": ", FormatValue(out.Value)[:20])
		}

		// Cut short, it is refused, not a crash.
		if _, err := DecodeProgram(b[:len(b)/2]); err == nil {
			t.Fatal(c.name, ": half a program is read")
		}
	}
}

// The type of a property's variable may be as deep as the source writes it.
func TestDeepType(t *testing.T) {
	shallowStack(t)

	v := ctor(1, Bytes("Int"), NIL)

	for range deepness {
		v = ctor(1, Bytes("list"), listOf({v}))
	}

	if got := readGenType(v); got.size <= maxTypeSize {
		t.Fatal(got.size)
	}
}

// Values nested deeply in each kind are written, read and shown.
func TestDeepValue(t *testing.T) {
	shallowStack(t)

	var v Value = Small(1)

	for i := range deepness {
		switch i % 6 {
		case 0:
			v = &Cell{v, NIL}
		case 1:
			v = &Cell{Small(2), v}
		case 2:
			v = ctor(1, v)
		case 3:
			v = block({v})
		case 4:
			v = block({Small(0), v, Bytes("a")})
		case 5:
			v = (*Map)(nil).Put(Small(0), v).Put(Small(1), Small(2))
		}
	}

	b, err := EncodeValue(v)
	if err != nil {
		t.Fatal(err)
	}

	back, err := DecodeValue(b)
	if err != nil {
		t.Fatal(err)
	}

	if same, msg := deepEqual(v, back); !same {
		t.Fatal("read back another value ", msg)
	}

	if FormatValue(v) != FormatValue(back) {
		t.Fatal("shown as other text")
	}

	for _, n := range []int{len(b) / 2, len(b) - 1} {
		if _, err := DecodeValue(b[:n]); err == nil {
			t.Fatal("a value cut short is read")
		}
	}

	// A list and a chain of pairs that is no list are written in time that grows with their length.
	for _, end := range []Value{NIL, Small(0)} {
		long := end

		for range deepness {
			long = &Cell{Small(1), long}
		}

		if len(FormatValue(long)) < 2*deepness {
			t.Fatal("too short")
		}
	}

	// Counts that each claim all the bytes there are do not make room for them all.
	claims := []byte{valueHeader}

	for range 100_000 {
		claims = append(claims, vBlock, 0xa0, 0x8d, 0x06)
	}

	if _, err := DecodeValue(claims); err == nil {
		t.Fatal("read")
	}
}
