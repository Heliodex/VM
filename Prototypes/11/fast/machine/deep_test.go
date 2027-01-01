package machine

import (
	"fmt"
	"runtime/debug"
	"slices"
	"strconv"
	"testing"
)

// No depth of a program or a value may crash the machine (../../SPEC.md section 7). These give Go's stack far less than a recursion this deep would take, so that one that is left kills the test.
const deepness = 100_000

func shallowStack(t *testing.T) {
	old := debug.SetMaxStack(4 << 20)

	t.Cleanup(func() {
		debug.SetMaxStack(old)
	})
}

// brief is what a result of TestDeepProgram is: an integer, or the kind of what it is.
func brief(v Value) string {
	switch x := v.(type) {
	case Small:
		return strconv.FormatInt(int64(x), 10)
	case *Fn:
		return "<fn>"
	}

	return ""
}

// Programs nested deeply in each form and in each part that can hold one: they are read, checked, run and written again. open goes before the inner form and end after it.
func TestDeepProgram(t *testing.T) {
	shallowStack(t)

	arg := []byte{byte(OpLocal), 0}
	one := []byte{byte(OpLit), constPos, 1}
	zero := []byte{byte(OpLit), constPos, 0}

	for _, c := range []struct {
		name string
		open, end []byte
		want string
	}{
		{
			name: "field",
			open: {byte(OpField), 0, byte(OpMake), 1},
			end: nil,
			want: "7",
		},
		{
			name: "field of field",
			open: {byte(OpMake), 1},
			end: nil,
			want: "",
		},
		{
			name: "if condition",
			open: {byte(OpIf)},
			end: slices.Concat(one, zero),
			want: "",
		},
		{
			name: "if branch",
			open: slices.Concat([]byte{byte(OpIf)}, one),
			end: zero,
			want: "7",
		},
		{
			name: "let value",
			open: {byte(OpLet)},
			end: {byte(OpLocal), 1},
			want: "7",
		},
		{
			name: "let body",
			open: slices.Concat([]byte{byte(OpLet)}, zero),
			end: nil,
			want: "7",
		},
		{
			name: "prim",
			open: {byte(OpPrim), 0},
			end: zero,
			want: "7",
		},
		{
			name: "call argument",
			open: {byte(OpCall), 1, byte(OpGlobal), 1},
			end: nil,
			want: "7",
		},
		{
			name: "call function",
			open: {byte(OpCall), 0},
			end: nil,
			want: "<fn>",
		},
		{
			name: "switch subject",
			open: {byte(OpSwitch)},
			end: slices.Concat([]byte{0}, zero),
			want: "0",
		},
		{
			name: "switch case",
			open: slices.Concat([]byte{byte(OpSwitch)}, zero, []byte{1, 0}),
			end: zero,
			want: "7",
		},
		{
			name: "switch default",
			open: slices.Concat([]byte{byte(OpSwitch)}, zero, []byte{0}),
			end: nil,
			want: "7",
		},
		{
			name: "fall",
			open: slices.Concat([]byte{byte(OpSwitch)}, zero, []byte{1, 0}),
			end: {byte(OpFall)},
			want: "",
		},
		{
			name: "lookup found",
			open: slices.Concat([]byte{byte(OpLookup), byte(OpPrim), 8, byte(OpPrim), 7}, zero, zero, zero),
			end: zero,
			want: "7",
		},
		{
			name: "lookup key",
			open: slices.Concat([]byte{byte(OpLookup), byte(OpPrim), 7}),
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
			b = append(b, byte(OpGlobal), 1)
		default:
			b = append(b, arg...)
		}

		for range deepness {
			b = append(b, c.end...)
		}

		b = append(b, 1, byte(OpLocal), 0, 0)
		// A run lets the stack grow, so it is made shallow again for each.
		shallowStack(t)

		p, err := DecodeProgram(b)

		if c.name == "fall" {
			// The fall ends up in the default, which is not a fall point.
			b = slices.Concat([]byte{programHeader, 1, 1}, slices.Repeat(c.open, deepness), []byte{byte(OpFall)}, slices.Repeat(arg, deepness), []byte{0})
			p, err = DecodeProgram(b)
		}

		if err != nil {
			t.Fatal(c.name, ": ", err)
		}

		again := EncodeProgram(p)
		if !slices.Equal(again, b) {
			t.Fatal(c.name, ": written as other bytes")
		}

		switch out := Run(p, nil, Small(7)); {
		case c.want == "" && c.name != "fall" && c.name != "if condition" && c.name != "field of field":
			t.Fatal(c.name, ": no result is expected")
		case out.Status != "value":
			t.Fatal(c.name, ": ", out.Status, " ", out.Message)
		case c.want != "" && brief(out.Value) != c.want:
			t.Fatal(c.name, ": ", brief(out.Value))
		}

		// Cut short, it is refused, not a crash.
		if _, err := DecodeProgram(b[:len(b)/2]); err == nil {
			t.Fatal(c.name, ": half a program is read")
		}
	}
}


// Values and forms a million deep: comparing them and taking them as keys crash nothing.
func TestMillionDeep(t *testing.T) {
	const depth = 1_000_000

	t.Parallel()

	// Deep in the heads of its lists and in the values of its constructors.
	deep := func(last Value) Value {
		v := last

		for i := range depth {
			if i%2 == 0 {
				v = &Pair{v, Nil}
			} else {
				v = BlockOf(Small(1), v)
			}
		}

		return v
	}
	a, b, c := deep(Small(1)), deep(Small(1)), deep(Small(2))

	if same, msg := equal(a, b); !same || msg != "" {
		t.Error("not equal", msg)
	}

	if same, _ := equal(a, c); same {
		t.Error("equal")
	}

	if !isKey(a) || before(a, b) || before(b, a) || !before(a, c) {
		t.Error("keys")
	}

	var nested Value = Small(1)

	for range depth {
		nested = (*Map)(nil).Put(Small(0), nested)
	}

	if same, msg := equal(nested, nested); !same {
		t.Error("maps", msg)
	}

	// A body of forms as deep: the sum of a million ones.
	body := lit(Small(0))

	for range depth {
		body = op(0, body, lit(Small(1)))
	}

	d := table(1)
	d[0].body = body

	if out := runTable(t, d, Nil); out.Status != "value" || fmt.Sprint(out.Value) != fmt.Sprint(depth) {
		t.Error(out.Status, out.Message, out.Value)
	}
}

// before is whether the key a comes before the key b.
func before(a, b Value) bool {
	c, _ := order(a, b)

	return c < 0
}
