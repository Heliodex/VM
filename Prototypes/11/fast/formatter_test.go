package fast

import (
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"proto11/fast/machine"
)

var formatPosition = regexp.MustCompile(`line \d+(, column \d+)?`)

// The layout rules of ../l3/FORMAT.md, each as a source and what it is written as. "" is a source that stays as it is.
func TestFormatLayout(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		in, out string
	}{
		"blank lines and tests": {
			in: "f : Int\n\nf =\n\n\t1\n\n\ntest f == 1\n\ntest f == 1\n;x\ntest f == 1\n",
			out: "f : Int\nf =\n\t1\n\ntest f == 1\ntest f == 1\n\n; x\ntest f == 1\n",
		},
		"brackets": {
			in: "f : Int\nf = (g ((1)) (h 2)) + ((3 * 4)) - (5 - 6)\n",
			out: "f : Int\nf = g 1 (h 2) + 3 * 4 - (5 - 6)\n",
		},
		"brackets that stay": {
			in: "f : Int\nf = (g 1) 2 + -(5) + -(-x) + (a |> b)?\n\ng : Bool\ng = (not y) is True\n",
			out: "",
		},
		"call": {
			in: "f : Int\nf = (g a\n\tb c\n)\n",
			out: "f : Int\nf = (g\n\ta\n\tb\n\tc\n)\n",
		},
		"chain": {
			in: "f : Int\nf = a + b\n\t+ c * d\n",
			out: "f : Int\nf =\n\ta\n\t\t+ b\n\t\t+ c * d\n",
		},
		"comments": {
			in: "f : Int\n;a\nf =\n\t;    b\n\tg [\n\t\t1,\n\t\t;c\n\t]\n;end\n",
			out: "f : Int\n; a\nf =\n\t; b\n\t(g\n\t\t[\n\t\t\t1,\n\t\t\t; c\n\t\t]\n\t)\n\n; end\n",
		},
		"empty lines between comments": {
			in: "\n; top\n\n; of f\n\nf : Int\n; a\n\n; b\nf = 1\n",
			out: "; top\n; of f\n\nf : Int\n; a\n; b\nf = 1\n",
		},
		"header": {
			in: "; top\n;\n; more\n\n\n\nf : Int\nf = 1\n",
			out: "; top\n;\n; more\n\nf : Int\nf = 1\n",
		},
		"header before a comment": {
			in: "; top\n\n; of f\nf : Int\nf = 1\n",
			out: "; top\n; of f\nf : Int\nf = 1\n",
		},
		"header before a comment moved out of a type": {
			in: "; top\n\nf : Int ->\n\t; of the result\n\tInt\nf x = x\n",
			out: "; top\n; of the result\nf : Int -> Int\nf x = x\n",
		},
		"header before a comment moved up by sorting": {
			in: "; top\n\nuse str\n; of lists\nuse list\n",
			out: "; top\n; of lists\nuse list\nuse str\n",
		},
		"header before uses": {
			in: "; top\n\t\nuse str\nuse list\nf : Int\nf = 1\n",
			out: "; top\n\nuse list\nuse str\n\nf : Int\nf = 1\n",
		},
		"header stays above uses that were below": {
			in: "; top\n\nf : Int\nf = 1\nuse list\n",
			out: "; top\n\nuse list\n\nf : Int\nf = 1\n",
		},
		"if as a body": {
			in: "f : Int\nf = if a then 1 else if b then 2 else 3\ng : Int\ng = h (if a then 1 else 2)\n",
			out: "f : Int\nf =\n\tif a then\n\t\t1\n\telse if b then\n\t\t2\n\telse\n\t\t3\n\ng : Int\ng = h (if a then 1 else 2)\n",
		},
		"no header": {
			in: "; of f\nf : Int\nf = 1\n",
			out: "",
		},
		"only comments": {
			in: "; top\n\n",
			out: "; top\n",
		},
		"question mark": {
			in: "f : Int\nf =\n\tlet a = (g x)?\n\tlet b = y ?\n\t(g a b)\n",
			out: "f : Int\nf =\n\tlet a = g x ?\n\tlet b = y?\n\tg a b\n",
		},
		"record": {
			in: "f : P\nf = P {\n\tx = 1,\n}\n",
			out: "",
		},
		"record argument": {
			in: "f : P\nf = Ok (P {\n\tx = 1,\n})\n",
			out: "f : P\nf = (Ok\n\tP {\n\t\tx = 1,\n\t}\n)\n",
		},
		"spacing": {
			in: "const   n = 5\nf : Int->( Int, Int )\nf x = ( x,   n )\n",
			out: "const n = 5\n\nf : Int -> (Int, Int)\nf x = (x, n)\n",
		},
		"sum type": {
			in: "type A = | B | C Int\ntype D =\n\tE | F\n",
			out: "type A = B | C Int\n\ntype D =\n\t| E\n\t| F\n",
		},
		"uses": {
			in: "; top\nuse str\n; of lists\nuse list as l\nf : Int\nf = 1\nuse a/b\n",
			out: "; top\nuse a/b\n; of lists\nuse list as l\nuse str\n\nf : Int\nf = 1\n",
		},
	} {
		want := c.out
		if want == "" {
			want = c.in
		}

		if got, err := Format(c.in); err != nil {
			t.Errorf("%s: %v", name, err)
		} else if got != want {
			t.Errorf("%s:\n%q\nnot\n%q", name, got, want)
		}
	}

	if _, err := Format("f : Int\nf = a-1\n"); err == nil {
		t.Error("a source that does not parse was formatted")
	}
}

func boolString(b bool) string {
	if b {
		return "True"
	}

	return ""
}

// formatVerdict is what the compiler says of a program, without where: its refusal, or what each of its tests gave.
func formatVerdict(stages Stages, load Loader, path string) string {
	c, err := Compile(stages, load, path)
	if err != nil {
		return formatPosition.ReplaceAllString(err.Error(), "")
	}

	c.Limit = 10 * time.Second

	var out []string

	for i := range c.Tests {
		o, values, _ := c.RunTest(i)
		out = append(out, c.Tests[i].File+" "+o.Status+" "+values+" "+boolString(o.Value == machine.Small(1)))
	}
	// Uses are sorted, so files may be loaded in another order.
	slices.Sort(out)

	return strings.Join(out, "\n")
}

// formattedFiles are the L3 files that are kept formatted: all but what the tests keep as it was.
func formattedFiles(t *testing.T) (out []string) {
	for _, root := range []string{"../l3", "std"} {
		if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && filepath.Ext(path) == ".l3" {
				out = append(out, path)
			}

			return err
		}); err != nil {
			t.Fatal(err)
		}
	}

	return out
}

// Every L3 file of the compiler, the library and the programs is formatted.
func TestL3Formatted(t *testing.T) {
	t.Parallel()

	stages, err := SeedStages()
	if err != nil {
		t.Fatal(err)
	}

	w := newWorkers()

	defer w.wait()

	for _, path := range formattedFiles(t) {
		w.do(func() {
			b, err := os.ReadFile(path)
			if err != nil {
				t.Error(err)
				return
			}

			if out, err := formatted(stages, string(b)); err != nil {
				t.Errorf("%s: %v", path, err)
			} else if out != string(b) {
				t.Errorf("%s is not formatted: run go run ./cmd/p11 -fmt %s", path, path)
			}
		})
	}
}

// stirred is a text with its layout changed in places, each change kept only if the text still parses: comments put in, lines broken and joined, and brackets put round words.
func stirred(r *rand.Rand, stages Stages, text string, tries int) string {
	parses := func(s string) bool {
		_, err := declsOf(stages, s)

		return err == nil
	}

	for range tries {
		ts := laidTokens(text)
		if len(ts) == 0 {
			break
		}

		k := r.IntN(len(ts))
		at := ts[k].start

		var next string

		switch r.IntN(6) {
		case 0:
			from := laidLineStart(text, at)
			next = text[:from] + strings.Repeat("\t", r.IntN(4)) + "; note " + ts[k].text + "\n" + text[from:]
		case 1, 2:
			next = laidBreak(text, at, laidIndent(text, at)+1+r.IntN(2))
		case 3:
			next = text[:at] + "(" + ts[k].text + ")" + text[ts[k].end:]
		case 4:
			pairs, ok := laidPairs(ts)
			if !ok || len(pairs) == 0 {
				continue
			}

			// One item to a line.
			p := pairs[r.IntN(len(pairs))]
			indent := laidIndent(text, ts[p.open].start)
			next = laidBreak(text, ts[p.close].start, indent)

			for _, c := range slices.Backward(p.commas) {
				if c+1 < p.close {
					next = laidBreak(next, ts[c+1].start, indent+1)
				} else {
					next = next[:ts[c].start] + next[ts[c].end:]
				}
			}

			if last := ts[p.close-1].text; last != "," && len(p.commas) > 0 {
				next = next[:ts[p.close-1].end] + "," + next[ts[p.close-1].end:]
			}

			next = laidBreak(next, ts[p.open].end, indent+1)
		default:
			from := laidLineStart(text, at)
			if from == 0 {
				continue
			}

			next = strings.TrimRight(text[:from-1], " \t") + " " + strings.TrimLeft(text[from:], " \t")
		}

		if parses(next) {
			text = next
		}
	}

	return text
}

// What holds of formatting any source that parses: it parses to the same, with the same comments (formatted looks at both), formatting it again changes nothing, and the compiler says the same of it.
//
// P11_FORMAT_FULL=1 takes many more sources and changes.
func TestFormatAnySource(t *testing.T) {
	t.Parallel()

	stages, err := SeedStages()
	if err != nil {
		t.Fatal(err)
	}

	full := os.Getenv("P11_FORMAT_FULL") != ""
	every, changed, generated, tries, files := 200, 1, 6, 15, 12

	if full {
		every, changed, generated, tries, files = 1, 2, 200, 60, 1
	}

	w := newWorkers()

	defer w.wait()

	var failures atomic.Int64

	// fail reports a failure, and with P11_FORMAT_SAVE=dir keeps the text in dir.
	fail := func(text, message string, args ...any) {
		if dir := os.Getenv("P11_FORMAT_SAVE"); dir != "" {
			_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.l3", failures.Add(1))), []byte(text), 0o644)
		}

		t.Errorf(message, args...)
	}
	check := func(name, text string, load Loader, path string, compile bool) {
		out, err := formatted(stages, text)
		if err != nil {
			if strings.Contains(err.Error(), "at fault") {
				fail(text, "%s: %q: %v", name, text, err)
			} else if _, parse := declsOf(stages, text); parse == nil {
				fail(text, "%s: %q: %v", name, text, err)
			}

			return
		}

		if again, err := formatted(stages, out); err != nil || again != out {
			fail(text, "%s: formatting twice changes what %q is written as: %q then %q %v", name, text, out, again, err)
		}

		if !compile {
			return
		}

		with := func(source string) Loader {
			return func(p string) (string, bool) {
				if p == path {
					return source, true
				}

				return load(p)
			}
		}

		// Of two files that are not there, the one the first use names is said, and uses are sorted.
		if was, is := formatVerdict(stages, with(text), path), formatVerdict(stages, with(out), path); was != is && !strings.Contains(was, "cannot find ") {
			fail(text, "%s: %q formatted to %q: %s, then %s", name, text, out, was, is)
		}
	}
	each := func(name, text string, load Loader, path string, seed uint64) {
		w.do(func() {
			r := rand.New(rand.NewPCG(seed, 3))

			check(name, text, load, path, true)

			for range changed {
				check(name+" changed", stirred(r, stages, text, tries), load, path, full)
			}
		})
	}

	var n uint64

	for _, cases := range []string{"written", "strings", "generated", "mutated"} {
		for i, x := range readL3Cases(t, l3Expect+cases+".jsonl") {
			if n++; i%every == 0 && x.Src != "" {
				each(cases, x.Src, l3Loader(x.Src), "a.l3", n)
			}
		}
	}

	for i, path := range formattedFiles(t) {
		if i%files != 0 {
			continue
		}

		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		n++

		w.do(func() {
			r := rand.New(rand.NewPCG(n, 4))

			for range changed {
				check(path, stirred(r, stages, string(b), tries), nil, path, false)
			}
		})
	}

	g := l3Generator{rand.New(rand.NewPCG(21, 22))}
	typed := &l3Typed{
		r: rand.New(rand.NewPCG(23, 24)),
	}

	for range generated {
		n++
		text := g.program()

		each("generated", text, l3Loader(text), "a.l3", n)

		n++
		typed.wrong = []int{0, 0, 3}[n%3]
		text = typed.program()

		each("typed", text, l3Loader(text), "a.l3", n)
	}
}
