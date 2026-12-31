package fast

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"proto11/fast/machine"
)

// The tools' side of Str: L3 keeps one as bytes that are valid UTF-8 (../l3/SPEC.md), which the machine does not know, so text is checked here on its way in.

// strOf is UTF-8 text as a Str. A byte that does not belong to a valid character is an error, with its offset; so is a surrogate, which UTF-8 does not allow.
func strOf(s string) (machine.Value, error) {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			return nil, fmt.Errorf("the source is not UTF-8: the byte at offset %d is not part of a character", i)
		}

		i += size
	}

	return machine.Bytes(s), nil
}

// quoted gives valid UTF-8 as quoted text, an L3 literal that reads back as it: ", \\, newline, tab, carriage return and NUL are escaped, and every other character is written as it is.
func quoted(s string) string {
	var b strings.Builder

	b.WriteByte('"')

	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		case 0:
			b.WriteString(`\0`)
		default:
			b.WriteRune(r)
		}
	}

	b.WriteByte('"')

	return b.String()
}
