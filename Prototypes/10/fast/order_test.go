package fast

import (
	"slices"
	"strings"
	"testing"
)

// run compiles the files and runs main.l2 on an input, which is checked, and gives the result as text.
func runText(t *testing.T, files map[string]string, input string) string {
	t.Helper()

	c, err := compileFiles(t, files)
	if err != nil {
		t.Fatal(err)
	}

	in, err := c.Eval(input)
	if err != nil {
		t.Fatal(err)
	}

	out := Run(c.Program, in, Unlimited)
	if out.Status != "value" {
		t.Fatal(out.Status, out.Message)
	}

	return c.Format(out.Value)
}

// < on Strs orders by code points, as map keys are ordered, so mapEntries gives keys in the order < says. The strings include a prefix, the empty one, and code points that UTF-16 would order differently.
func TestStrOrderAgreesWithKeys(t *testing.T) {
	t.Parallel()

	words := []string{"", "a", "aa", "ab", "b", "B", "Z", "é", "e\u0301", "ω", "\uffff", "😀", "a b", "a\x00", "日本"}
	sorted := slices.Sorted(slices.Values(words))

	quote := func(items []string) string {
		return `["` + strings.ReplaceAll(strings.Join(items, `" "`), "\x00", `\0`) + `"]`
	}

	const program = `fn words
	letrec put = fn (l m)
		match l
			~ -> m
			cons w rest -> (put rest (mapPut m (str (chars w)) 0))
	letrec keys = fn l
		match l
			~ -> ~
			cons ⟨k _⟩ rest -> (cons k (keys rest))
	letrec ascending = fn l
		match l
			cons a (cons b rest) ->
				(if (< a b) (ascending (cons b rest)) 0)
			_ -> 1
	letrec every = fn (a l)
		match l
			~ -> ~
			cons b rest -> (cons (< a b) (every a rest))
	letrec table = fn l
		match l
			~ -> ~
			cons a rest -> (cons (every a words) (table rest))
	let ks = (keys (mapEntries (put words mapEmpty)))
	⟨ks (ascending ks) (table words)⟩`

	rows := make([]string, len(words))

	for i, a := range words {
		bits := make([]string, len(words))

		for j, b := range words {
			bits[j] = "0"

			// Go compares UTF-8 by bytes, which is the order of the code points.
			if a < b {
				bits[j] = "1"
			}
		}

		rows[i] = "[" + strings.Join(bits, " ") + "]"
	}

	got := runText(t, map[string]string{"main.l2": source("", program)}, quote(words))
	want := "⟨" + quote(sorted) + " ⟨1 [" + strings.Join(rows, " ") + "]⟩⟩"

	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestOrderAccepted(t *testing.T) {
	t.Parallel()

	const less = "fn (a b)\n\t(< a b)"

	for name, c := range map[string]struct {
		files map[string]string
		input, want string
	}{
		"a generic function at both types": {
			{"main.l2": source("", "let less = fn (a b)\n\t(< a b)\nfn x\n\t⟨(less x 2) (less \"b\" \"a\")⟩")},
			"1", "⟨1 0⟩",
		},
		"an imported function at both types": {
			{
				"less.l2": source("", less),
				"main.l2": source("less = less.l2", "fn x\n\t⟨(less x 2) (less \"a\" \"b\")⟩"),
			},
			"3", "⟨0 1⟩",
		},
		"an import of an import": {
			{
				"less.l2": source("", less),
				"gt.l2": source("less = less.l2", "fn (a b)\n\t(less b a)"),
				"main.l2": source("gt = gt.l2", "fn s\n\t⟨(gt s \"m\") (gt 1 0)⟩"),
			},
			`"z"`, "⟨1 1⟩",
		},
		"a comparison inside an imported pair": {
			{
				"ops.l2": source("", "let less = fn (a b)\n\t(< a b)\n⟨less 0⟩"),
				"main.l2": source("ops = ops.l2", "fn x\n\tlet f = (fst ops)\n\t⟨(f x \"b\") (f 2 1)⟩"),
			},
			`"a"`, "⟨1 0⟩",
		},
		"< as a value": {
			{"main.l2": source("", "let apply = fn (f a b)\n\t(f a b)\nfn s\n\t⟨(apply < s \"b\") (apply < 2 1)⟩")},
			`"a"`, "⟨1 0⟩",
		},
		"an input nothing else fixes is Int": {
			{"main.l2": source("", "fn p\n\t(< (fst p) (snd p))")},
			"⟨1 2⟩", "1",
		},
		"an input fixed as Str": {
			{"main.l2": source("", "fn s\n\t(< s \"b\")")},
			`"a"`, "1",
		},
		"integers past an int64": {
			{"main.l2": source("", "fn n\n\tlet big = (* n (* n n))\n\t⟨(< n big) (< big n)⟩")},
			"9007199254740991", "⟨1 0⟩",
		},
		"mapEntries as a value": {
			{"main.l2": source("", "let apply = fn (f m)\n\t(f m)\nfn n\n\t⟨(apply mapEntries (mapPut (mapPut mapEmpty n \"x\") 1 \"y\")) (mapEntries mapEmpty)⟩")},
			"2", `⟨[⟨1 "y"⟩ ⟨2 "x"⟩] ~⟩`,
		},
		"mapEntries shadowed": {
			{"main.l2": source("", "fn n\n\tlet mapEntries = fn x\n\t\tx\n\t(mapEntries n)")},
			"7", "7",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := runText(t, c.files, c.input); got != c.want {
				t.Errorf("%s, want %s", got, c.want)
			}
		})
	}
}

func TestOrderErrors(t *testing.T) {
	t.Parallel()

	const less = "fn (a b)\n\t(< a b)"

	for name, c := range map[string]struct {
		files map[string]string
		want string
	}{
		"a list": {
			{"main.l2": source("", "fn x\n\t(< [x] [1])")},
			"line 6, column 5: < compares Ints or Strs, not [?",
		},
		"two types": {
			{"main.l2": source("", "fn x\n\t(< 1 \"a\")")},
			"expected Int, but this is Str",
		},
		"through a generic function": {
			{"main.l2": source("", "let less = fn (a b)\n\t(< a b)\nfn x\n\t(less ⟨x 1⟩ ⟨2 3⟩)")},
			"< compares Ints or Strs, not ⟨",
		},
		"through an import": {
			{
				"less.l2": source("", less),
				"main.l2": source("less = less.l2", "fn x\n\t(less [x] ~)"),
			},
			"< compares Ints or Strs, not [",
		},
		"used as a list after": {
			{"main.l2": source("", "fn x\n\tlet y = (< x x)\n\t(cons y x)")},
			"< compares Ints or Strs, not [",
		},
		"a parameter is one type": {
			{"main.l2": source("", "fn x\n\tlet f = fn less\n\t\t⟨(less 1 2) (less \"a\" \"b\")⟩\n\t(f <)")},
			"expected Int, but this is Str",
		},
		"a Str where the input was defaulted": {
			{"main.l2": source("", "fn p\n\t(+ (< (fst p) (snd p)) (fst p))\n")},
			"",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := compileFiles(t, c.files)
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
		})
	}
}

// A program that only compares its input takes Ints: the input check says so for anything else, rather than letting two types meet in <.
func TestOrderedInputDefaultsToInt(t *testing.T) {
	t.Parallel()

	c, err := compileFiles(t, map[string]string{"main.l2": source("", "fn p\n\t(< (fst p) (snd p))")})
	if err != nil {
		t.Fatal(err)
	}

	for _, text := range []string{`⟨"a" "b"⟩`, `⟨1 "b"⟩`} {
		in, err := c.Eval(text)
		if err != nil {
			t.Fatal(err)
		}

		out := Run(c.InputCheck, in, Unlimited)
		if got, want := FormatValue(out.Value.(*Con).Payload), `"expected ⟨Int Int⟩"`; out.Value.(*Con).Tag != 1 || got != want {
			t.Errorf("%s: %s, want %s", text, got, want)
		}
	}
}
