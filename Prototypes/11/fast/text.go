package fast

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// pipeSource is the text of a source file or an expression, as a Str, as the stages read it (../../10/SPEC.md). The text must be UTF-8. A byte that does not belong to a valid character is an error, with its offset; so is a surrogate, which UTF-8 does not allow.
func pipeSource(s string) (Value, error) {
	items := make([]Value, 0, len(s))

	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			return nil, fmt.Errorf("the source is not UTF-8: the byte at offset %d is not part of a character", i)
		}

		items = append(items, Small(r))
		i += size
	}

	return strOf(pipeList(items)), nil
}

// pipeText is the text of a Str, as UTF-8, for messages and names. A value that is not a Str has no text, and an item that is not a codepoint is written as "?".
func pipeText(v Value) string {
	var b strings.Builder

	v, _ = codesOf(v)

	for {
		c, ok := v.(*Cell)
		if !ok {
			break
		}

		s, ok := c.Head.(Small)
		if !ok || s < 0 || s > utf8.MaxRune || s >= 0xd800 && s <= 0xdfff {
			b.WriteString("?")
		} else {
			b.WriteRune(rune(s))
		}

		v = c.Tail
	}

	return b.String()
}

// StringValue is UTF-8 text as a Str.
func StringValue(text []byte) (Value, error) {
	if !utf8.Valid(text) {
		return nil, errors.New("the text is not valid UTF-8")
	}

	v := NIL

	for len(text) > 0 {
		r, size := utf8.DecodeLastRune(text)
		text = text[:len(text)-size]
		v = &Cell{
			Head: Small(r),
			Tail: v,
		}
	}

	return strOf(v), nil
}

// codepoints gives a list of code points as text.
func codepoints(v Value) (string, bool) {
	var b strings.Builder

	for v != NIL {
		c, ok := v.(*Cell)
		if !ok {
			return "", false
		}

		n, ok := c.Head.(Small)
		if !ok || n < 0 || n > unicode.MaxRune || !utf8.ValidRune(rune(n)) {
			return "", false
		}

		b.WriteRune(rune(n))

		v = c.Tail
	}

	return b.String(), true
}

// quoted gives a Str as quoted text, a literal that reads back as it: ", \\, newline, tab, carriage return and NUL are escaped, and every other character is written as it is. It is false for a value that is not a Str, and for one that holds a number that is no code point.
func quoted(v Value) (string, bool) {
	codes, ok := codesOf(v)
	if !ok {
		return "", false
	}

	s, ok := codepoints(codes)
	if !ok {
		return "", false
	}

	var b strings.Builder

	b.WriteByte('"')

	for _, r := range s {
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
