package fast

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// runOnText is what a program writes on a text, within a minute. The source defines out : Str -> Str (filtering).
func runOnText(t *testing.T, source, input string) string {
	t.Helper()

	c, err := compileL3(t, files(map[string]string{"a.l3": filtering(source)}), "a.l3")
	if err != nil {
		t.Fatalf("%v\n%s", err, source)
	}

	late, stop := startClock(time.Minute)

	defer stop()

	o, text, failed, err := c.onText(input, late)
	if err != nil || o.Status != "value" || failed {
		t.Fatal(err, o.Status, o.Message, failed)
	}

	return text
}

// str.chars and str.of undo each other at every length about the runs that of encodes in, and of refuses a number that is no code point wherever it is.
func TestStrCharsAndOf(t *testing.T) {
	t.Parallel()

	var source strings.Builder

	source.WriteString("use list\nuse option\nuse str\n\nupTo : Int -> [Int] -> [Int]\nupTo n done = if n == 0 then done else upTo (n - 1) (option.or_else 0 (list.nth (n % 5) ['a', 'é', '€', '😀', '\\0']) :: done)\n\nturns : Int -> Bool\nturns n =\n\tlet codes = upTo n []\n\tmatch str.of codes\n\t\tSome s => str.chars s == codes and str.length s == n\n\t\tNone => False\n\n")

	for _, n := range []int{0, 1, 254, 255, 256, 510, 511, 1_000} {
		fmt.Fprintf(&source, "test turns %d\ntest str.of (upTo %d [55296]) == None and str.of (-1 :: upTo %d []) == None\n", n, n, n)
	}

	c, err := compileL3(t, files(map[string]string{"a.l3": source.String()}), "a.l3")
	if err != nil {
		t.Fatalf("%v\n%s", err, source.String())
	}

	for i, test := range c.Tests {
		if o, _, _ := c.RunTest(i); !Passed(o) {
			t.Errorf("line %d: %s %s", test.Line, o.Status, o.Message)
		}
	}
}

// < on Strs orders by code points, as map keys are ordered, so map.entries gives keys in the order < says. The strings include a prefix, the empty one, and code points that UTF-16 would order differently.
func TestStrOrderAgreesWithKeys(t *testing.T) {
	t.Parallel()

	words := []string{"b", "a", "ab", "", "aa", "B", "é", "～", "😀"}
	// Go compares UTF-8 by bytes, which is the order of the code points.
	sorted := slices.Sorted(slices.Values(words))
	quote := func(items []string) string {
		return `["` + strings.Join(items, `", "`) + `"]`
	}
	source := "use list\nuse map\n\nwords : [Str]\nwords = " + quote(words) + "\n\ntest list.map (\\(k, _) -> k) (map.entries (list.fold (\\m w -> map.put m w 0) map.empty words)) == " + quote(sorted) + "\n"

	for _, a := range words {
		less := make([]string, len(words))

		for i, b := range words {
			less[i] = "False"

			if a < b {
				less[i] = "True"
			}
		}

		source += fmt.Sprintf("test list.map (\\b -> \"%s\" < b) words == [%s]\n", a, strings.Join(less, ", "))
	}

	c, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
	if err != nil {
		t.Fatalf("%v\n%s", err, source)
	}

	for i, test := range c.Tests {
		if o, _, _ := c.RunTest(i); !Passed(o) {
			t.Errorf("line %d: %s %s", test.Line, o.Status, o.Message)
		}
	}
}

// The library decodes and encodes UTF-8 as Go does, at every width of a character.
func TestStrCoding(t *testing.T) {
	t.Parallel()

	stages, err := SeedStages()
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

	c, err := Compile(stages, files({
		"a.l3": filtering("use list\nuse option\nuse str\nout : Str -> Str\nout s = `{str.show_int (str.length s)} {str.join \",\" (list.map str.show_int (str.chars s))} {option.or_else \"\" (str.of (str.chars s))}{s .. s}`\n"),
	}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	var codes []string

	for _, r := range text {
		codes = append(codes, strconv.Itoa(int(r)))
	}

	o, got, _, err := c.onText(text, nil)
	if err != nil || o.Status != "value" {
		t.Fatal(err, o.Status, o.Message)
	}

	want := fmt.Sprintf("%d %s %s%s%s", len(codes), strings.Join(codes, ","), text, text, text)
	if got != want {
		t.Errorf("%q, not %q", got, want)
	}
}

// every is all the strings of the letters up to length long.
func every(letters []string, length int) []string {
	out := []string{""}
	last := out

	for range length {
		var next []string

		for _, s := range last {
			for _, c := range letters {
				next = append(next, s+c)
			}
		}

		out = append(out, next...)
		last = next
	}

	return out
}

// str.find, str.split and str.strip_prefix give what Go's strings does: for every short mark and text of two letters, where marks repeat themselves in every way, and for longer ones made at random from letters of several widths.
func TestStrMarks(t *testing.T) {
	t.Parallel()

	var pairs [][2]string

	for _, mark := range every([]string{"a", "b"}, 5) {
		for _, text := range every([]string{"a", "b"}, 8) {
			pairs = append(pairs, [2]string{mark, text})
		}
	}

	r := rand.New(rand.NewPCG(51, 52))
	made := func(letters []string, length int) string {
		var b strings.Builder

		for range length {
			b.WriteString(letters[r.IntN(len(letters))])
		}

		return b.String()
	}

	for range 3_000 {
		// A mark that is a repeated block, perhaps broken at one place, is what the two ways of searching differ on.
		letters := []string{"a", "b", "é", "è", "€", "😀"}[:2+r.IntN(5)]
		mark := strings.Repeat(made(letters, 1+r.IntN(4)), 1+r.IntN(5)) + made(letters, r.IntN(3))
		text := made(letters, r.IntN(20)) + strings.Repeat(mark[:r.IntN(len(mark)+1)], r.IntN(4)) + mark + made(letters, r.IntN(30))
		pairs = append(pairs, [2]string{mark, strings.ToValidUTF8(text, "a")})
	}

	var input, want []string

	for _, p := range pairs {
		mark, text := p[0], p[1]
		found, split, stripped := "-", text, "-"

		if before, after, ok := strings.Cut(text, mark); ok {
			found = before + "|" + after
		}

		if mark != "" {
			split = strings.Join(strings.Split(text, mark), "|")
		}

		if rest, ok := strings.CutPrefix(text, mark); ok {
			stripped = "+" + rest
		}

		input = append(input, mark+","+text)
		want = append(want, found+";"+split+";"+stripped)
	}

	got := runOnText(t, `use list
use option
use str

found : Str -> Str -> Str
found mark text =
	match str.find mark text
		Some (before, after) => before .. "|" .. after
		None => "-"

one : Str -> Str
one line =
	match str.split "," line
		[mark, text] =>
			let stripped = str.strip_prefix mark text |> option.map (\rest -> "+" .. rest) |> option.or_else "-"
			str.join ";" [found mark text, str.join "|" (str.split mark text), stripped]
		_ => "?"

out : Str -> Str
out input = str.join "\n" (list.map one (str.split "\n" input))
`, strings.Join(input, "\n"))

	lines := strings.Split(got, "\n")
	if len(lines) != len(want) {
		t.Fatalf("%d lines, not %d", len(lines), len(want))
	}

	for i, line := range lines {
		if line != want[i] {
			t.Fatalf("%q: %q, not %q", input[i], line, want[i])
		}
	}
}

// str.span and str.span_end cut where Go's strings finds the first code point that does not pass, from either end, at every width of a character.
func TestStrSpan(t *testing.T) {
	t.Parallel()

	var input, want []string

	for _, text := range every([]string{" ", "a", "é", "€", "😀"}, 5) {
		for _, c := range []rune{' ', 'é', '€', '😀'} {
			other := func(r rune) bool { return r != c }
			first := strings.IndexFunc(text, func(r rune) bool { return r != c })

			if first < 0 {
				first = len(text)
			}

			last := strings.LastIndexFunc(text, func(r rune) bool { return r != c })
			if last >= 0 {
				_, width := utf8.DecodeRuneInString(text[last:])
				last += width
			} else {
				last = 0
			}

			// And the other way about, with what passes all but c.
			head := strings.IndexFunc(text, func(r rune) bool { return !other(r) })
			if head < 0 {
				head = len(text)
			}

			input = append(input, string(c)+","+text)
			want = append(want, strings.Join([]string{text[:first], text[first:], text[:last], text[last:], text[:head], text[head:]}, "|"))
		}
	}

	got := runOnText(t, `use list
use str

one : Str -> Str
one line =
	match str.split "," line
		[c :. _, text] =>
			let (a, b) = str.span (\d -> d == c) text
			let (d, e) = str.span_end (\f -> f == c) text
			let (f, g) = str.span (\h -> h != c) text
			str.join "|" [a, b, d, e, f, g]
		_ => "?"

out : Str -> Str
out input = str.join "\n" (list.map one (str.split "\n" input))
`, strings.Join(input, "\n"))

	lines := strings.Split(got, "\n")
	if len(lines) != len(want) {
		t.Fatalf("%d lines, not %d", len(lines), len(want))
	}

	for i, line := range lines {
		if line != want[i] {
			t.Fatalf("%q: %q, not %q", input[i], line, want[i])
		}
	}
}

// The functions of str that search or walk take time in proportion to what they are given: on long inputs made to be bad for a search that starts again at each place, or a walk that copies, each is done in far less than the minute a quadratic one would take.
func TestStrLong(t *testing.T) {
	t.Parallel()

	const size = 200_000

	a := strings.Repeat("a", size)
	mark := strings.Repeat("a", size/4)

	for name, c := range map[string]struct {
		body, input, want string
	}{
		"find a mark that fails at its end": {
			body: `str.find (s .. "b") (s .. s .. s .. s) is None`,
			input: mark,
		},
		"find a mark that fails at its start": {
			body: `str.find ("b" .. s) (s .. s .. s .. s) is None`,
			input: mark,
		},
		"find a mark that repeats": {
			body: `str.find (s .. "b" .. s) (s .. s .. s .. "b" .. s) is Some _`,
			input: mark,
		},
		"split into many": {
			body: `list.length (str.split "a" s) > 1`,
			input: a,
		},
		"strip_prefix": {
			body: `str.strip_prefix s (s .. "b") == Some "b"`,
			input: a,
		},
		"span": {
			body: `str.span (\c -> c == 'a') s == (s, "")`,
			input: a,
		},
		"span_end": {
			body: `str.span_end (\c -> c == 'a') s == ("", s)`,
			input: a,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := runOnText(t, "use list\nuse str\nout : Str -> Str\nout s =\n\tlet all = list.length (str.lines s)\n\tif all == 1 and "+c.body+" then \"yes\" else \"no\"\n", c.input)
			if got != "yes" {
				t.Error(got)
			}
		})
	}
}

// str.lines splits at newlines, one at the end not starting another line.
func TestStrLines(t *testing.T) {
	t.Parallel()

	var calls, want []string

	// Each text is written as a literal, with its newlines escaped.
	for _, text := range every([]string{"a", "é", "\n"}, 5) {
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		if text == "" {
			lines = nil
		}

		want = append(want, fmt.Sprintf("%d:%s", len(lines), strings.Join(lines, "|")))
		calls = append(calls, `one (str.lines "`+strings.ReplaceAll(text, "\n", `\n`)+`")`)
	}

	got := runOnText(t, "use list\nuse str\none : [Str] -> Str\none found = `{str.show_int (list.length found)}:{str.join \"|\" found}`\nout : Str -> Str\nout _ = str.join \"/\" ["+strings.Join(calls, ", ")+"]\n", "")

	if got != strings.Join(want, "/") {
		t.Errorf("%q, not %q", got, strings.Join(want, "/"))
	}
}
