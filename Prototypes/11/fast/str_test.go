package fast

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
)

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
	if got := textOf(o.Value); got != want {
		t.Errorf("%q, not %q", got, want)
	}
}

// str.split, which searches the bytes, splits as Go does at separators of every width.
func TestStrSplit(t *testing.T) {
	const text string = "a€é😀b€€è😁₭a\néé" + "😀"

	t.Parallel()

	stages, err := SeedStages()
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

	c, err := Compile(stages, files({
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

		if got := textOf(o.Value); got != strings.Join(want, "/") {
			t.Errorf("%q: %q, not %q", s, got, strings.Join(want, "/"))
		}
	}
}
