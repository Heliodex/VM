package fast

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	p10 "proto10/fast"
)

// Prototype 10 is the second implementation: the same L3 programs are compiled and run on both, and must give the same refusals, the same results of their tests, the same output of main and the same error messages. Steps and memory are not compared. Where the two are meant to differ, the case is named here and left out, and counted. P11_SAME_FULL=1 takes every recorded case and many more generated ones.
//
// It cannot check what only Prototype 11 has, and a mistake that both share passes.

// sameFuel stops a main that does not end.
const sameFuel = 100_000_000

// sameRun is what one of the two gave.
type sameRun struct {
	text string
	// apart is why the two may differ here, or "".
	apart string
}

// sameName makes a message of Prototype 10 name this command.
func sameName(s string) string {
	return strings.ReplaceAll(s, "p10 ", "p11 ")
}

func sameJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return err.Error()
	}

	return string(b)
}

func same11(load Loader, path string, inputs []string, cache *Cache) sameRun {
	c, err := CompileL3Cached(cache, nil, load, path)
	if err != nil {
		return {
			text: l3Refusal(err),
		}
	}

	out := []string{"accepted", sameJSON(c.RunTests())}

	if c.HasMain {
		for _, in := range inputs {
			o, err := c.Main([]byte(in), sameFuel)
			if err != nil {
				out = append(out, "main: "+err.Error())
				continue
			}

			var text string

			if o.Status == "value" {
				var failed bool

				text, failed = L3Output(o.Value)
				text = fmt.Sprintf("%q, failed %v", text, failed)
			} else {
				for _, def := range o.At {
					file, line := c.Place(def)
					text += fmt.Sprintf(" %s:%d", file, line)
				}
			}

			out = append(out, fmt.Sprintf("main: %s %s %s", o.Status, o.Message, text))
		}
	}

	return {
		text: strings.Join(out, "\n"),
	}
}

func same10(load Loader, path string, inputs []string, cache *p10.Cache) sameRun {
	c, err := p10.CompileL3Cached(cache, nil, p10.Loader(load), path)
	if err != nil {
		return {
			text: sameName(l3Refusal(err)),
		}
	}

	out := []string{"accepted", sameName(sameJSON(c.RunTests()))}

	if c.HasMain {
		for _, in := range inputs {
			o, err := c.Main([]byte(in), sameFuel)
			if err != nil {
				out = append(out, "main: "+err.Error())
				continue
			}

			var text string

			if o.Status == "value" {
				var failed bool

				text, failed = p10.L3Output(o.Value)
				text = fmt.Sprintf("%q, failed %v", text, failed)
			} else {
				for _, def := range o.At {
					file, line := c.Place(def)
					text += fmt.Sprintf(" %s:%d", file, line)
				}
			}

			out = append(out, fmt.Sprintf("main: %s %s %s", o.Status, o.Message, text))
		}
	}

	return {
		text: strings.Join(out, "\n"),
	}
}

type sameness struct {
	t *testing.T
	workers *workers
	new *Cache
	old *p10.Cache
	// compared, accepted and apart are written by the workers.
	compared, accepted int
	apart map[string]int
}

func (s *sameness) compare(name string, load Loader, path string, inputs []string) {
	s.workers.do(func() {
		a, b := same10(load, path, inputs, s.old), same11(load, path, inputs, s.new)
		why := a.apart

		if why == "" {
			why = b.apart
		}

		s.workers.mu.Lock()

		defer s.workers.mu.Unlock()

		switch {
		case why != "":
			s.apart[why]++
		case a.text != b.text:
			s.t.Errorf("%s:\nPrototype 10: %.2000s\nPrototype 11: %.2000s", name, a.text, b.text)
		default:
			s.compared++

			if strings.HasPrefix(a.text, "accepted") {
				s.accepted++
			}
		}
	})
}

func TestSameAsPrototype10(t *testing.T) {
	t.Parallel()

	s := &sameness{
		t: t,
		workers: newWorkers(),
		new: {
			Dir: t.TempDir(),
		},
		old: {
			Dir: t.TempDir(),
		},
		apart: {},
	}
	full := os.Getenv("P11_SAME_FULL") != ""
	each, generated := 4, 60

	if full {
		each, generated = 1, 3_000
	}

	// The example programs, each file as a program, with the folder of l3/programs it is under as its root.
	inputs := []string{"", "a b a", "the cat saw The dog; the end.", "{\"a\": [1, 2.5, \"x\\u00e9\"], \"b\": {}}", "[1,\n 2,\n x]", "ÉCOLE école 日本語 😀", "\xff"}

	err := filepath.WalkDir(l3Programs, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".l3" {
			return err
		}

		root := filepath.Clean(l3Programs)

		if strings.HasPrefix(path, filepath.Join(root, "behaviour")+string(filepath.Separator)) {
			root = filepath.Join(root, "behaviour")
		}

		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		s.compare(path, FileLoader(root), filepath.ToSlash(name), inputs)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, p := range []struct {
		name string
		input []byte
	}{
		{"words", wordsInput()},
		{"json", jsonInput()},
	} {
		s.compare(p.name+" on a long input", FileLoader(l3Programs), p.name+".l3", {string(p.input[:20_000]), string(p.input)})
	}

	corpus := l3Corpus(t)

	for _, file := range sortedKeys(corpus) {
		for i, c := range corpus[file] {
			// The behaviour of programs is all taken; of the refusals, some.
			if c.File != "" {
				s.compare(fmt.Sprintf("%s case %d", file, i+1), FileLoader(filepath.Dir(c.File)), filepath.Base(c.File), {c.In})
			} else if i%each == 0 || strings.HasPrefix(c.Out, "accepted") {
				s.compare(fmt.Sprintf("%s case %d %q", file, i+1, c.Src), l3Loader(c.Src), "a.l3", {c.In})
			}
		}
	}

	typed := &l3Typed{
		r: rand.New(rand.NewPCG(41, 42)),
	}
	grammar := l3Generator{rand.New(rand.NewPCG(43, 44))}
	r := rand.New(rand.NewPCG(45, 46))

	for i := range generated {
		typed.wrong = []int{0, 0, 3, 10, 40}[i%5]

		text := typed.program()

		s.compare(fmt.Sprintf("typed %d %q", i, text), l3Loader(text), "a.l3", nil)

		text = grammar.program()

		s.compare(fmt.Sprintf("grammar %d %q", i, text), l3Loader(text), "a.l3", nil)

		text = mutate(r, text)

		s.compare(fmt.Sprintf("grammar %d mutated %q", i, text), l3Loader(text), "a.l3", nil)
	}

	s.workers.wait()

	var apart []string

	for why, n := range s.apart {
		apart = append(apart, fmt.Sprintf("%d %s", n, why))
	}

	slices.Sort(apart)
	t.Logf("%d programs the same, %d of them accepted; left out: %s", s.compared, s.accepted, strings.Join(apart, ", "))

	if s.accepted < generated/3 {
		t.Errorf("only %d accepted programs are compared", s.accepted)
	}
}
