package fast

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestBytesKeptAndKeyed(t *testing.T) {
	t.Parallel()

	v := block({Bytes(""), Bytes("\x00é"), Bytes(strings.Repeat("x", 300))})

	b, err := EncodeValue(v)
	if err != nil {
		t.Fatal(err)
	}

	back, err := DecodeValue(b)
	if err != nil {
		t.Fatal(err)
	}

	if same, _ := deepEqual(v, back); !same || !isKey(v) {
		t.Errorf("%v read back as %v", v, back)
	}

	for n := 1; n < len(b); n++ {
		if _, err := DecodeValue(b[:n]); err == nil {
			t.Fatalf("%d of %d bytes are a value", n, len(b))
		}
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
		return listOf(items)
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
			args: {NIL},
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
			args: {Bytes("a"), mul(Small(1<<62), Small(1<<62))},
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
			args: {Bytes("abc"), Small(0), NIL},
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
			args: {NIL},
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
			args: {NIL},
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
			op: primLess,
			args: {Bytes("\x01\xff"), Bytes("\x02")},
			want: Small(1),
			fail: "",
		},
		{
			name: "a shorter beginning",
			op: primLess,
			args: {Bytes("a"), Bytes("ab")},
			want: Small(1),
			fail: "",
		},
		{
			name: "integers before bytes",
			op: primLess,
			args: {Small(5), Bytes("")},
			want: Small(1),
			fail: "",
		},
		{
			name: "bytes before blocks",
			op: primLess,
			args: {Bytes("z"), NIL},
			want: Small(1),
			fail: "",
		},
		{
			name: "blocks not before bytes",
			op: primLess,
			args: {NIL, Bytes("z")},
			want: Small(0),
			fail: "",
		},
		{
			name: "inside blocks",
			op: primLess,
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
			args: {Bytes(""), NIL},
			want: Small(0),
			fail: "",
		},
	} {
		if got, msg := prim(c.op, c.args, nil); c.fail == "" && (msg != "" || got != c.want && FormatValue(got) != FormatValue(c.want)) || c.fail != "" && !strings.Contains(msg, c.fail) {
			t.Errorf("%s: %v %q", c.name, got, msg)
		}
	}
}

// The library decodes and encodes UTF-8 as Go does, at every width of a character.
func TestStrCoding(t *testing.T) {
	t.Parallel()

	stages, err := L3Stages()
	if err != nil {
		t.Fatal(err)
	}

	edges := []rune{
		0,
		1,
		'a',
		0x7f,
		0x80,
		0x7ff,
		0x800,
		0xd7ff,
		0xe000,
		0xfffd,
		0xffff,
		0x1_0000,
		0x3_ffff,
		0x4_0000,
		0x10_ffff,
	}
	text := string(edges) + "é€😀 ab"

	for _, r := range edges {
		text += string(r) + string(r)
	}

	c, err := CompileL3(stages, files({
		"a.l3": "use list\nuse option\nuse str\npub main : Str -> Str\nmain s = `{str.show_int (str.length s)} {str.join \",\" (list.map str.show_int (str.chars s))} {option.or_else \"\" (str.of (str.chars s))}{s .. s}`\n",
	}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	var codes []string

	for _, r := range text {
		codes = append(codes, strconv.Itoa(int(r)))
	}

	o, err := c.Main([]byte(text))
	if err != nil || o.Status != "value" {
		t.Fatal(err, o.Status, o.Message)
	}

	want := fmt.Sprintf("%d %s %s%s%s", len(codes), strings.Join(codes, ","), text, text, text)
	if got := pipeText(o.Value); got != want {
		t.Errorf("%q, not %q", got, want)
	}
}

// str.split, which searches the bytes, splits as Go does at separators of every width.
func TestStrSplit(t *testing.T) {
	const text string = "a€é😀b€€è😁₭a\néé" + "😀"

	t.Parallel()

	stages, err := L3Stages()
	if err != nil {
		t.Fatal(err)
	}

	// A separator of each width, each with another that shares its first byte or its last.
	separators := []rune{'a', 'é', 'è', '€', '₭', '😀', '😁'}

	var calls []string

	for _, r := range separators {
		calls = append(calls, fmt.Sprintf(`str.join "|" (str.split %d s)`, r))
	}

	// A number that is no code point splits nowhere.
	calls = append(calls, `str.join "|" (str.split (-1) s)`, `str.join "|" (str.split 55296 s)`)

	c, err := CompileL3(stages, files({
		"a.l3": "use str\npub main : Str -> Str\nmain s = str.join \"/\" [" + strings.Join(calls, ", ") + "]\n",
	}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	for _, s := range []string{"", text, string(separators), "no separator", "é"} {
		o, err := c.Main([]byte(s))
		if err != nil || o.Status != "value" {
			t.Fatal(err, o.Status, o.Message)
		}

		var want []string

		for _, r := range separators {
			want = append(want, strings.Join(strings.Split(s, string(r)), "|"))
		}

		want = append(want, s, s)

		if got := pipeText(o.Value); got != strings.Join(want, "/") {
			t.Errorf("%q: %q, not %q", s, got, strings.Join(want, "/"))
		}
	}
}
