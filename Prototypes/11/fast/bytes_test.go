package fast

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// The primitives on bytes (../SPEC.md section 5), and bytes as keys, in equality and in the binary format.
func TestBytesPrimitives(t *testing.T) {
	t.Parallel()

	list := func(items ...Value) Value {
		return listOf(items)
	}

	for _, c := range []struct {
		name string
		op   int
		args []Value
		want Value
		fail string
	}{
		{"length", primLength, []Value{Bytes("abc")}, Small(3), ""},
		{"length of none", primLength, []Value{Bytes("")}, Small(0), ""},
		{"length of a list", primLength, []Value{NIL}, nil, "not bytes"},
		{"at", primAt, []Value{Bytes("a\xff"), Small(1)}, Small(255), ""},
		{"at the end", primAt, []Value{Bytes("a"), Small(1)}, nil, "do not have"},
		{"at before", primAt, []Value{Bytes("a"), Small(-1)}, nil, "do not have"},
		{"at a huge number", primAt, []Value{Bytes("a"), mul(Small(1<<62), Small(1<<62))}, nil, "do not have"},
		{"at bytes", primAt, []Value{Bytes("a"), Bytes("a")}, nil, "not an integer"},
		{"slice", primSlice, []Value{Bytes("abc"), Small(1), Small(3)}, Bytes("bc"), ""},
		{"empty slice", primSlice, []Value{Bytes("abc"), Small(3), Small(3)}, Bytes(""), ""},
		{"slice backwards", primSlice, []Value{Bytes("abc"), Small(2), Small(1)}, nil, "do not have"},
		{"slice past", primSlice, []Value{Bytes("abc"), Small(0), Small(4)}, nil, "do not have"},
		{"slice to no integer", primSlice, []Value{Bytes("abc"), Small(0), NIL}, nil, "not an integer"},
		{"join", primJoin, []Value{list(Bytes("ab"), Bytes(""), Bytes("c"))}, Bytes("abc"), ""},
		{"join none", primJoin, []Value{NIL}, Bytes(""), ""},
		{"join integers", primJoin, []Value{list(Small(1))}, nil, "not bytes"},
		{"join no list", primJoin, []Value{Bytes("a")}, nil, "not a list"},
		{"pack", primPack, []Value{list(Small(0), Small(97), Small(255))}, Bytes("\x00a\xff"), ""},
		{"pack none", primPack, []Value{NIL}, Bytes(""), ""},
		{"pack 256", primPack, []Value{list(Small(256))}, nil, "no byte"},
		{"pack -1", primPack, []Value{list(Small(-1))}, nil, "no byte"},
		{"pack no list", primPack, []Value{Small(1)}, nil, "not a list"},
		{"lt", primLess, []Value{Bytes("\x01\xff"), Bytes("\x02")}, Small(1), ""},
		{"a shorter beginning", primLess, []Value{Bytes("a"), Bytes("ab")}, Small(1), ""},
		{"integers before bytes", primLess, []Value{Small(5), Bytes("")}, Small(1), ""},
		{"bytes before blocks", primLess, []Value{Bytes("z"), NIL}, Small(1), ""},
		{"blocks not before bytes", primLess, []Value{NIL, Bytes("z")}, Small(0), ""},
		{"inside blocks", primLess, []Value{list(Bytes("a"), Small(2)), list(Bytes("a"), Small(3))}, Small(1), ""},
		{"eq", primEq, []Value{list(Bytes("a")), list(Bytes("a"))}, Small(1), ""},
		{"not eq", primEq, []Value{Bytes("a"), Bytes("b")}, Small(0), ""},
		{"not a block", primEq, []Value{Bytes(""), NIL}, Small(0), ""},
	} {
		got, msg := prim(c.op, c.args)
		if c.fail == "" && (msg != "" || got != c.want && FormatValue(got) != FormatValue(c.want)) || c.fail != "" && !strings.Contains(msg, c.fail) {
			t.Errorf("%s: %v %q", c.name, got, msg)
		}
	}
}

func TestBytesKeptAndKeyed(t *testing.T) {
	t.Parallel()

	v := block([]Value{Bytes(""), Bytes("\x00é"), Bytes(strings.Repeat("x", 300))})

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

// The library decodes and encodes UTF-8 as Go does, at every width of a character.
func TestStrCoding(t *testing.T) {
	t.Parallel()

	stages, err := L3Stages()
	if err != nil {
		t.Fatal(err)
	}

	edges := []rune{0, 1, 'a', 0x7f, 0x80, 0x7ff, 0x800, 0xd7ff, 0xe000, 0xfffd, 0xffff, 0x10000, 0x3ffff, 0x40000, 0x10ffff}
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
	t.Parallel()

	stages, err := L3Stages()
	if err != nil {
		t.Fatal(err)
	}

	// A separator of each width, each with another that shares its first byte or its last.
	separators := []rune{'a', 'é', 'è', '€', '₭', '😀', '😁'}
	text := "a€é😀b€€è😁₭a\néé" + "😀"

	var calls []string

	for _, r := range separators {
		calls = append(calls, fmt.Sprintf("str.join \"|\" (str.split %d s)", r))
	}

	// A number that is no code point splits nowhere.
	calls = append(calls, "str.join \"|\" (str.split (-1) s)", "str.join \"|\" (str.split 55296 s)")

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
