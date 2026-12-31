package fast

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"proto11/fast/machine"
)

// l3Case is a source, compiled as the file a.l3 beside l3CheckFiles, or else a file of the prototype. In is what main is run on. Limit is the milliseconds that a test, main and obs may take, when the usual limit is not wanted: for a case that does not end, so that what it gives is the same however fast the machine is.
type l3Case struct {
	File string `json:"file,omitempty"`
	In string `json:"in,omitempty"`
	Src string `json:"src,omitempty"`
	Limit int `json:"limit,omitempty"`
	Out string `json:"out"`
}

// What L3 programs do, recorded: testdata/l3expect/ holds sources, each with what became of it. The outcomes were first recorded from the L3 compiler written in L2, before it was removed, so they are a second opinion on the one in L3. They say what a user sees, a message or a behaviour, and nothing of the module's bytes, so that a change to how code is made leaves them alone.
//
// A change that means to alter them: P11_L3EXPECT_WRITE=1 go test -count=1 -run L3Expected records them again, and the difference is read before it is committed. To add a case, add a line with a "src" and no "out".
const l3Expect = "testdata/l3expect/"

// The files that sources use besides the library's.
var l3CheckFiles = map[string]string{
	"deep/private.l3": "test False\n",
	"deep/shapes.l3": `pub(all) type Pair a = Pair a a

pub(all) type Point = { x : Int, y : Int }

pub type Counter = Counter Int

pub type Box a = { item : a }

type Hidden = Hidden

pub(all) type Tree a =
	| Leaf
	| Node (Tree a) a (Tree a)

pub alias Both = Pair Int

pub start : Counter
start = Counter.Counter 0

pub bump : Counter -> Counter
bump (Counter.Counter n) = Counter.Counter (n + 1)

pub read : Counter -> Int
read (Counter.Counter n) = n

pub swap : Pair a -> Pair a
swap (Pair.Pair a b) = Pair.Pair b a

pub max : Ord a. a -> a -> a
max a b = if a < b then b else a

pub boxed : a -> Box a
boxed item = Box { item }

secret : Int
secret = 1

pub peek : Box Int -> Int
peek b =
	match Hidden.Hidden
		Hidden.Hidden => b.item + secret
`,
	"loop.l3": "use loop2\n",
	"loop2.l3": "use loop\n",
}

// l3Loader gives a text as the file a.l3, beside the files above.
func l3Loader(text string) Loader {
	return func(path string) (string, bool) {
		if path == "a.l3" {
			return text, true
		}

		s, ok := l3CheckFiles[path]

		return s, ok
	}
}

// Only a file of the library has built-ins, so a source cannot reach this message: the file is given the library's name after parsing.
func TestL3BuiltInOfThisFile(t *testing.T) {
	t.Parallel()

	stages, err := SeedStages()
	if err != nil {
		t.Fatal(err)
	}

	b := &build{
		stages: SeedStages,
		load: l3Loader("byte_at : Int\nbyte_at = 1\n"),
		done: {},
	}

	if _, err := b.loadAll("a.l3"); err != nil {
		t.Fatal(err)
	}

	units := make([]machine.Value, len(b.units))

	for i, u := range b.units {
		if i == len(b.units)-1 {
			u.path, u.std = "str", true
		}

		units[i] = record(machine.Bytes(u.path), machine.Bool(u.std), u.decls)
	}

	if _, err := stageResult(stages, "check", machine.ListOf(units...)); err == nil || !strings.Contains(err.Error(), "is a built-in of this file") {
		t.Errorf("%v", err)
	}
}

// l3Refusal is a compile's error as it is recorded. Which stage a program is too deep for, and how deep that is, is the compiler's own affair.
func l3Refusal(err error) string {
	if strings.Contains(err.Error(), "host_limit") {
		return "refused: too deep"
	}

	return "refused: " + err.Error()
}

func l3Stop(o machine.Outcome) string {
	switch o.Status {
	case "host_limit", "timeout":
		return o.Status
	}

	return o.Status + " " + o.Message
}

// outcome is what becomes of a case. An accepted program gives a line for each of its tests, one for main, and one for obs: a program's `pub obs : Int -> …` is run on 0, so that values show and not only whether tests pass.
func (c l3Case) outcome(tb testing.TB, cache *Cache) string {
	load, path := l3Loader(c.Src), "a.l3"

	if c.File != "" {
		load, path = FileLoader(filepath.Dir(c.File)), filepath.Base(c.File)
	}

	compiled, err := CompileCached(cache, nil, load, path)
	if err != nil {
		return l3Refusal(err)
	}

	// What is recorded must not depend on the clock, so a test that ends has much longer than usual, for a loaded machine.
	compiled.Limit = time.Minute

	if c.Limit > 0 {
		compiled.Limit = time.Duration(c.Limit) * time.Millisecond
	}

	out := []string{"accepted"}

	for i, test := range compiled.Tests {
		o, values, _ := compiled.RunTest(i)
		why := "False"

		switch {
		case Passed(o):
			why = "pass"
		case o.Status != "value":
			why = l3Stop(o)
		}

		if values != "" {
			why += " for " + values
		}

		at := fmt.Sprintf("line %d", test.Line)

		if test.File != path {
			at = test.File + " " + at
		}

		out = append(out, fmt.Sprintf("test %s: %s", at, why))
	}

	if compiled.HasMain {
		late, stop := startClock(compiled.Limit)

		defer stop()

		switch o, err := compiled.mainWithin([]byte(c.In), late); {
		case err != nil:
			out = append(out, "main: "+err.Error())
		case o.Status != "value":
			out = append(out, "main stops: "+l3Stop(o))
		default:
			text, failed := Output(o.Value)
			out = append(out, fmt.Sprintf("main: %q, failed %v", text, failed))
		}
	}

	if strings.Contains(c.Src, "\npub obs : Int -> ") {
		stages, err := SeedStages()
		if err != nil {
			tb.Error(err)
			return ""
		}

		p, err := entryProgram(stages, load, path, "obs")
		if err != nil {
			return l3Refusal(err)
		}

		late, stop := startClock(compiled.Limit)

		defer stop()

		if o := machine.Run(p, late, machine.Small(0)); o.Status != "value" {
			out = append(out, "obs stops: "+l3Stop(o))
		} else {
			out = append(out, "obs: "+formatValue(o.Value))
		}
	}

	return strings.Join(out, "\n")
}

// l3Outcomes is what becomes of each case, on every processor.
func l3Outcomes(tb testing.TB, cache *Cache, cases []l3Case) []string {
	out := make([]string, len(cases))
	w := newWorkers()

	for i, c := range cases {
		w.do(func() {
			out[i] = c.outcome(tb, cache)
		})
	}

	w.wait()

	return out
}

func readL3Cases(tb testing.TB, path string) (cases []l3Case) {
	tb.Helper()

	b, err := os.ReadFile(path)
	if err != nil {
		tb.Fatal(err)
	}

	for d := json.NewDecoder(bytes.NewReader(b)); ; {
		var c l3Case

		if err := d.Decode(&c); err == io.EOF {
			return cases
		} else if err != nil {
			tb.Fatal(path, err)
		}

		cases = append(cases, c)
	}
}

// l3Corpus is every recorded case, by its file.
func l3Corpus(tb testing.TB) map[string][]l3Case {
	tb.Helper()

	paths, err := filepath.Glob(l3Expect + "*.jsonl")
	if err != nil {
		tb.Fatal(err)
	}

	if len(paths) == 0 {
		tb.Fatal("no recorded cases")
	}

	all := map[string][]l3Case{}

	for _, path := range paths {
		all[path] = readL3Cases(tb, path)
	}

	return all
}

// Each of the parser's and the checker's messages is given by a recorded case, so that recording the outcomes again cannot lose one unseen.
func TestL3ExpectedMessages(t *testing.T) {
	t.Parallel()

	var said strings.Builder

	for _, cases := range l3Corpus(t) {
		for _, c := range cases {
			if strings.HasPrefix(c.Out, "refused: ") {
				said.WriteString(c.Out)
				said.WriteString("\n")
			}
		}
	}

	for _, want := range []string{
		// The parser's.
		"this | continues no pattern",
		"as follows a pattern that needs no brackets",
		"expected a name",
		"expected a capitalized name",
		"expected a type",
		"expected a pattern",
		"expected a value, but found -",
		"expected a value,",
		"expected , or ",
		"expected a new line after the let",
		"expected the end of the line",
		"expected the end of the arm",
		"expected the end of the declaration",
		"expected arms on the lines below",
		"expected a parameter,",
		"expected a parameter or =",
		"expected all",
		"expected a declaration",
		"expected Ord, Eq or Key",
		"expected then",
		"expected else",
		"expected =>",
		"expected ->",
		"expected with",
		"expected )",
		"expected ]",
		"expected .",
		"expected :",
		"expected =",
		"a block ends in an expression",
		"a block is any number of lets",
		"an arm uses =>",
		"comparisons do not chain",
		"- negates only",
		"- binds before ?",
		"put brackets round a lambda",
		"a . reads a field",
		"a property's types cannot hold",
		"the body of a property",
		"has a signature but no definition",
		"has no signature",
		"pub(all) is for types",
		"pub goes on",
		// The checker's.
		"is not defined",
		"is a file: write",
		"expected ",
		"but this is",
		"holds itself",
		"in the signature",
		"cannot be ordered",
		"cannot be compared",
		"cannot be a map key",
		"is not a parameter of this type",
		"is not a type",
		"is not a file this one uses",
		"has no type",
		"is not pub",
		"takes 1 types",
		"refers to itself",
		"is pub, but mentions",
		"is bound twice",
		"every alternative must bind the same names: ",
		"every alternative must bind the same names\n",
		"is not a constructor",
		"has no constructor",
		"belongs to a type that is not pub(all)",
		"is not pub(all): its fields",
		"is not a record\n",
		"has no field",
		"is given twice",
		"takes no values",
		"values, not",
		"a parameter is a name",
		"is not a record, and has no field",
		"must have a known type here: ",
		"which does not take",
		"takes 1 values",
		"? returns an Err",
		"? returns None",
		"before ? is not known",
		"? takes a Result or an Option",
		"needs the field",
		"record that with copies must have a known type",
		"with copies a record, not",
		"? cannot be used in a guard",
		"never reached",
		"match does not cover",
		"binds no names",
		"a let takes a pattern",
		"is already the prefix of a file",
		"has no value",
		"is a built-in type",
		"is declared twice",
		"the constructor",
		"is a built-in constructor",
		"is written with its type's name: write ",
		"is not a constructor: write ",
		"is built in: write it alone",
		"is an alias, and a constructor is written with the name",
		"is not in the signature",
		"is defined twice",
		"p11 runs only a main",
		"more parameters than its signature",
		"cannot hold a type variable",
		"cannot hold a function",
		"cannot make up values",
		"two files are used as",
		"may not be shadowed",
	} {
		if !strings.Contains(said.String(), want) {
			t.Errorf("no recorded case gives %q", want)
		}
	}
}

func writeL3Cases(tb testing.TB, path string, cases []l3Case) {
	tb.Helper()

	var b bytes.Buffer

	e := json.NewEncoder(&b)

	e.SetEscapeHTML(false)

	for _, c := range cases {
		if err := e.Encode(c); err != nil {
			tb.Fatal(err)
		}
	}

	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		tb.Fatal(err)
	}
}

func TestL3Expected(t *testing.T) {
	write := os.Getenv("P11_L3EXPECT_WRITE") != ""
	// One that writes runs alone, as others read the files.
	if !write {
		t.Parallel()
	}

	cache := &Cache{
		Dir: t.TempDir(),
	}

	for path, cases := range l3Corpus(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			if !write {
				t.Parallel()
			}

			got := l3Outcomes(t, cache, cases)

			var wrong int

			for i, c := range cases {
				if got[i] == c.Out {
					continue
				}

				cases[i].Out = got[i]

				if wrong++; !write && wrong <= 5 {
					t.Errorf("%s case %d: %q\nrecorded: %s\ngot: %s", path, i+1, c.File+c.Src, c.Out, got[i])
				}
			}

			switch {
			case write && wrong > 0:
				writeL3Cases(t, path, cases)
				t.Logf("%d outcomes changed", wrong)
			case wrong > 5:
				t.Errorf("and %d more", wrong-5)
			}
		})
	}
}
