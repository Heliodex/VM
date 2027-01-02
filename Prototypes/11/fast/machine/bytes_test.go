package machine

import (
	"strings"
	"math/big"
	"testing"
)

func TestBytesKeyed(t *testing.T) {
	t.Parallel()

	v := BlockOf(Bytes(""), Bytes("\x00é"), Bytes(strings.Repeat("x", 300)))

	if same, _ := equal(v, v); !same || !isKey(v) {
		t.Errorf("%v is no key", v)
	}

	m := (*Map)(nil).Put(Bytes("b"), Small(2)).Put(Bytes("a"), Small(1))

	if got, ok := m.Get(Bytes("b")); !ok || got != Small(2) {
		t.Errorf("get: %v %v", got, ok)
	}
}

// The primitives on bytes (../SPEC.md section 5), and bytes as keys, in equality and in the binary format.
func TestBytesPrimitives(t *testing.T) {
	t.Parallel()

	list := func(items ...Value) Value {
		return ListOf(items...)
	}

	for _, c := range []struct {
		name string
		op int
		args []Value
		want Value
		fail string
	}{
		{
			name: "length",
			op: primLength,
			args: {Bytes("abc")},
			want: Small(3),
			fail: "",
		},
		{
			name: "length of none",
			op: primLength,
			args: {Bytes("")},
			want: Small(0),
			fail: "",
		},
		{
			name: "length of a list",
			op: primLength,
			args: {Nil},
			want: nil,
			fail: "not bytes",
		},
		{
			name: "at",
			op: primAt,
			args: {Bytes("a\xff"), Small(1)},
			want: Small(255),
			fail: "",
		},
		{
			name: "at the end",
			op: primAt,
			args: {Bytes("a"), Small(1)},
			want: nil,
			fail: "do not have",
		},
		{
			name: "at before",
			op: primAt,
			args: {Bytes("a"), Small(-1)},
			want: nil,
			fail: "do not have",
		},
		{
			name: "at a huge number",
			op: primAt,
			args: {Bytes("a"), Integer((&big.Int{}).Lsh(big.NewInt(1), 124))},
			want: nil,
			fail: "do not have",
		},
		{
			name: "at bytes",
			op: primAt,
			args: {Bytes("a"), Bytes("a")},
			want: nil,
			fail: "not an integer",
		},
		{
			name: "slice",
			op: primSlice,
			args: {Bytes("abc"), Small(1), Small(3)},
			want: Bytes("bc"),
			fail: "",
		},
		{
			name: "empty slice",
			op: primSlice,
			args: {Bytes("abc"), Small(3), Small(3)},
			want: Bytes(""),
			fail: "",
		},
		{
			name: "slice backwards",
			op: primSlice,
			args: {Bytes("abc"), Small(2), Small(1)},
			want: nil,
			fail: "do not have",
		},
		{
			name: "slice past",
			op: primSlice,
			args: {Bytes("abc"), Small(0), Small(4)},
			want: nil,
			fail: "do not have",
		},
		{
			name: "slice to no integer",
			op: primSlice,
			args: {Bytes("abc"), Small(0), Nil},
			want: nil,
			fail: "not an integer",
		},
		{
			name: "join",
			op: primJoin,
			args: {list(Bytes("ab"), Bytes(""), Bytes("c"))},
			want: Bytes("abc"),
			fail: "",
		},
		{
			name: "join none",
			op: primJoin,
			args: {Nil},
			want: Bytes(""),
			fail: "",
		},
		{
			name: "join integers",
			op: primJoin,
			args: {list(Small(1))},
			want: nil,
			fail: "not bytes",
		},
		{
			name: "join no list",
			op: primJoin,
			args: {Bytes("a")},
			want: nil,
			fail: "not a list",
		},
		{
			name: "pack",
			op: primPack,
			args: {list(Small(0), Small(97), Small(255))},
			want: Bytes("\x00a\xff"),
			fail: "",
		},
		{
			name: "pack none",
			op: primPack,
			args: {Nil},
			want: Bytes(""),
			fail: "",
		},
		{
			name: "pack 256",
			op: primPack,
			args: {list(Small(256))},
			want: nil,
			fail: "no byte",
		},
		{
			name: "pack -1",
			op: primPack,
			args: {list(Small(-1))},
			want: nil,
			fail: "no byte",
		},
		{
			name: "pack no list",
			op: primPack,
			args: {Small(1)},
			want: nil,
			fail: "not a list",
		},
		{
			name: "lt",
			op: primLt,
			args: {Bytes("\x01\xff"), Bytes("\x02")},
			want: Small(1),
			fail: "",
		},
		{
			name: "a shorter beginning",
			op: primLt,
			args: {Bytes("a"), Bytes("ab")},
			want: Small(1),
			fail: "",
		},
		{
			name: "integers before bytes",
			op: primLt,
			args: {Small(5), Bytes("")},
			want: Small(1),
			fail: "",
		},
		{
			name: "bytes before blocks",
			op: primLt,
			args: {Bytes("z"), Nil},
			want: Small(1),
			fail: "",
		},
		{
			name: "blocks not before bytes",
			op: primLt,
			args: {Nil, Bytes("z")},
			want: Small(0),
			fail: "",
		},
		{
			name: "inside blocks",
			op: primLt,
			args: {list(Bytes("a"), Small(2)), list(Bytes("a"), Small(3))},
			want: Small(1),
			fail: "",
		},
		{
			name: "eq",
			op: primEq,
			args: {list(Bytes("a")), list(Bytes("a"))},
			want: Small(1),
			fail: "",
		},
		{
			name: "not eq",
			op: primEq,
			args: {Bytes("a"), Bytes("b")},
			want: Small(0),
			fail: "",
		},
		{
			name: "not a block",
			op: primEq,
			args: {Bytes(""), Nil},
			want: Small(0),
			fail: "",
		},
	} {
		if got, msg := prim(c.op, c.args); c.fail == "" && (msg != "" || got != c.want && show(got) != show(c.want)) || c.fail != "" && !strings.Contains(msg, c.fail) {
			t.Errorf("%s: %v %q", c.name, got, msg)
		}
	}
}

// prim applies primitive n to as many values as its arity.
func prim(n int, vals []Value) (Value, string) {
	var all [maxArity]Value

	copy(all[:], vals)

	return primitives[n].apply(all[0], all[1], all[2])
}
