package fast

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
		in, want  Value
	}{
		{"sum", "00 01 01 04 06 06 01 00 07 00 00 00 00 06 00 08 00 01 00 03 01 02 00 08 01 01 00 00", listOf([]Value{Small(1), Small(2), Small(3)}), Small(6)},
		{"switch", "00 01 01 09 08 00 01 00 01 00 06 02 08 01 01 00 00 00 02 00 00 00 00", block([]Value{Small(0), Small(21)}), Small(42)},
		{"lookup", "00 01 01 05 06 08 06 07 00 02 01 61 00 00 04 0b 01 01 00 02 01 61 06 00 01 02 00 00 01 00 00 00 00", NIL, Small(5)},
	} {
		b, err := hex.DecodeString(strings.ReplaceAll(c.hex, " ", ""))
		if err != nil {
			t.Fatal(err)
		}

		p, err := DecodeProgram(b)
		if err != nil {
			t.Fatal(c.name, err)
		}

		if o := Run(p, c.in); o.Status != "value" || o.Value != c.want {
			t.Errorf("%s: %s %v %s", c.name, o.Status, o.Value, o.Message)
		}

		if again, err := EncodeProgram(p); err != nil || !bytes.Equal(again, b) {
			t.Errorf("%s: written as % x, %v", c.name, again, err)
		}
	}
}

// What SPEC.md section 8.3 has a reader refuse.
func TestSpecRefusals(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct{ hex, want string }{
		"first byte":            {"02 01 01 01 00 00", "not a program"},
		"form":                  {"00 01 01 0c 00", "not a form"},
		"constant":              {"00 01 01 00 03 00 00", "not a constant"},
		"primitive":             {"00 01 01 06 0f 00", "does not exist"},
		"not shortest":          {"00 01 01 01 80 00 00", "shortest form"},
		"negative zero":         {"00 01 01 00 01 00 00", "negative zero"},
		"cut short":             {"00 01 01 01", "end before"},
		"past the entry":        {"00 01 01 01 00 00 00", "after the program"},
		"global":                {"00 01 01 02 01 00", "does not exist"},
		"entry":                 {"00 01 01 01 00 01", "entry"},
		"entry's arity":         {"00 01 02 01 00 00", "entry"},
		"labels":                {"00 01 01 09 01 00 02 01 01 00 01 01 00 01 00 00", "increasing"},
		"fall":                  {"00 01 01 0a 00", "not at a fall point"},
		"slot":                  {"00 01 01 01 01 00", "no slot"},
		"slot after a let":      {"00 01 01 07 02 05 01 00 01 00 01 01 00", "no slot"},
		"slot where none found": {"00 01 01 0b 06 07 01 00 01 00 01 01 00", "no slot"},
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
