package fast

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// The tools' side of Str: L3 keeps one as bytes that are valid UTF-8 (../l3/SPEC.md), which the machine does not know, so text is checked here on its way in.

// pipeSource is the text of a source file or an expression, as a Str, as the stages read it. The text must be UTF-8. A byte that does not belong to a valid character is an error, with its offset; so is a surrogate, which UTF-8 does not allow.
func pipeSource(s string) (Value, error) {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			return nil, fmt.Errorf("the source is not UTF-8: the byte at offset %d is not part of a character", i)
		}

		i += size
	}

	return Bytes(s), nil
}

// pipeText is the text of a Str, for messages and names. A value that is not one has no text.
func pipeText(v Value) string {
	s, _ := v.(Bytes)

	return string(s)
}

// StringValue is UTF-8 text as a Str.
func StringValue(text []byte) (Value, error) {
	if !utf8.Valid(text) {
		return nil, errors.New("the text is not valid UTF-8")
	}

	return Bytes(text), nil
}

// quoted gives a Str as quoted text, a literal that reads back as it: ", \\, newline, tab, carriage return and NUL are escaped, and every other character is written as it is. It is false for a value that is not a Str.
func quoted(v Value) (string, bool) {
	s, ok := v.(Bytes)
	if !ok || !utf8.ValidString(string(s)) {
		return "", false
	}

	var b strings.Builder

	b.WriteByte('"')

	for _, r := range string(s) {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == 0:
			b.WriteString(`\0`)
		default:
			b.WriteRune(r)
		}
	}

	b.WriteByte('"')

	return b.String(), true
}
