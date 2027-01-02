package machine

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
)

// The programs of ../SPEC.md section 8.4 are read, give what it says, and are written as the same bytes.
func TestSpecExamples(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name, hex string
		in, want Value
	}{
		{
			name: "sum",
			hex: "00 01 01 04 06 06 01 00 07 00 00 00 00 06 00 08 00 01 00 03 01 02 00 08 01 01 00 00",
			in: ListOf(Small(1), Small(2), Small(3)),
			want: Small(6),
		},
		{
			name: "switch",
			hex: "00 01 01 09 01 00 08 00 01 00 06 02 08 01 01 00 00 00 02 00 00 00 00",
			in: BlockOf(Small(0), Small(21)),
			want: Small(42),
		},
		{
			name: "lookup",
			hex: "00 01 01 05 06 08 06 07 00 02 01 61 00 00 04 0b 01 01 00 02 01 61 06 00 01 02 00 00 01 00 00 00 00",
			in: Nil,
			want: Small(5),
		},
		{
			name: "remove",
			hex: "00 01 01 06 09 06 0f 06 08 06 07 00 02 01 61 00 00 04 01 00 00",
			in: Bytes("a"),
			want: Nil,
		},
	} {
		b, err := hex.DecodeString(strings.ReplaceAll(c.hex, " ", ""))
		if err != nil {
			t.Fatal(err)
		}

		p, err := DecodeProgram(b)
		if err != nil {
			t.Fatal(c.name, err)
		}

		if o := Run(p, Limits{}, c.in); o.Status != "value" || o.Value != c.want {
			t.Errorf("%s: %s %v %s", c.name, o.Status, o.Value, o.Message)
		}

		if again := EncodeProgram(p); !bytes.Equal(again, b) {
			t.Errorf("%s: written as % x", c.name, again)
		}
	}
}

// What SPEC.md section 8.3 has a reader refuse.
func TestSpecRefusals(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		hex, want string
	}{
		"constant": {
			hex: "00 01 01 00 03 00 00",
			want: "not a constant",
		},
		"cut short": {
			hex: "00 01 01 01",
			want: "end before",
		},
		"entry": {
			hex: "00 01 01 01 00 01",
			want: "entry",
		},
		"entry's arity": {
			hex: "00 01 02 01 00 00",
			want: "entry",
		},
		"fall": {
			hex: "00 01 01 0a 00",
			want: "not at a fall point",
		},
		"first byte": {
			hex: "02 01 01 01 00 00",
			want: "not a program",
		},
		"form": {
			hex: "00 01 01 0c 00",
			want: "not a form",
		},
		"global": {
			hex: "00 01 01 02 01 00",
			want: "does not exist",
		},
		"labels": {
			hex: "00 01 01 09 02 01 01 01 00 01 00 01 00 01 00 00",
			want: "increasing",
		},
		"negative zero": {
			hex: "00 01 01 00 01 00 00",
			want: "negative zero",
		},
		"not shortest": {
			hex: "00 01 01 01 80 00 00",
			want: "shortest form",
		},
		"past the entry": {
			hex: "00 01 01 01 00 00 00",
			want: "after the program",
		},
		"primitive": {
			hex: "00 01 01 06 10 00",
			want: "does not exist",
		},
		"slot": {
			hex: "00 01 01 01 01 00",
			want: "no slot",
		},
		"slot after a let": {
			hex: "00 01 01 07 02 05 01 00 01 00 01 01 00",
			want: "no slot",
		},
		"slot where none found": {
			hex: "00 01 01 0b 06 07 01 00 01 00 01 01 00",
			want: "no slot",
		},
	} {
		b, err := hex.DecodeString(strings.ReplaceAll(c.hex, " ", ""))
		if err != nil {
			t.Fatal(err)
		}

		if _, err := DecodeProgram(b); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %q", name, err, c.want)
		}
	}
}
