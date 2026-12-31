package fast

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	p10 "proto10/fast"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type (
	// sameRun is what one of the two gave.
	sameRun struct {
		// refused is the refusal, or "" for a program that is accepted.
		refused string
		// tests are the report on each file, as JSON, and mains what main gave on each input.
		tests []L3Report
		mains []string
		// stopped are the tests that fuel or time stopped, by file and line, and the inputs whose main was, by number.
		stopped map[string]bool
	}

	sameness struct {
		t *testing.T
		workers *workers
		new *Cache
		old *p10.Cache
		// compared, accepted and apart are written by the workers.
		compared, accepted, apart int
	}
)

// Prototype 10 is the second implementation: the same L3 programs are compiled and run on both, and must give the same refusals, the same results of their tests, the same output of main and the same error messages. Steps and memory are not compared. Where the two are meant to differ, what differs is named here, left out, and counted: a test or a run of main that fuel stopped on Prototype 10, or time on this one, as only one of them has each, or that either stopped for its depth, which they bound differently. P11_SAME_FULL=1 takes every recorded case and many more generated ones.
//
// A :: pattern of a Str is Prototype 11's alone, and is left out where a generated program has one (strPattern).
//
// It cannot check what only Prototype 11 has, and a mistake that both share passes.

// sameFuel and sameLimit stop a main of Prototype 10 and of this one that does not end.
const (
	sameFuel = 100_000_000
	sameLimit = 2 * time.Second
)

var sameRefusal = regexp.MustCompile(`^refused: (.*): line (\d+), column (\d+): expected Str, but this is \[`)

// sameMain is what main gave, as text.
func sameMain(status, message, output string, failed bool, at []string) string {
	if status == "value" {
		return fmt.Sprintf("main: %q, failed %v", output, failed)
	}

	return fmt.Sprintf("main: %s %s %s", status, message, strings.Join(at, " "))
}

// sameName makes a message of Prototype 10 name this command.
func sameName(s string) string {
	return strings.ReplaceAll(s, "p10 ", "p11 ")
}

// text is all that was given but what either run stopped.
func (r *sameRun) text(stopped map[string]bool) string {
	if r.refused != "" {
		return r.refused
	}

	out := []string{"accepted"}

	for _, report := range r.tests {
		report.Cached = false
		report.Failures = slices.DeleteFunc(slices.Clone(report.Failures), func(f L3Failure) bool {
			return stopped[fmt.Sprintf("%s line %d", report.File, f.Line)]
		})

		if len(report.Failures) == 0 {
			report.Failures = nil
		}

		b, err := json.Marshal(report)
		if err != nil {
			return err.Error()
		}

		out = append(out, string(b))
	}

	for i, m := range r.mains {
		if !stopped[fmt.Sprintf("main %d", i)] {
			out = append(out, m)
		}
	}

	return strings.Join(out, "\n")
}

// sameStopped is whether a run was stopped by what only one of the two has.
func sameStopped(status string) bool {
	return status == "out_of_fuel" || status == "timeout" || status == "host_limit"
}

// add notes the tests of the reports that were stopped.
func (r *sameRun) add() {
	for _, report := range r.tests {
		for _, f := range report.Failures {
			if sameStopped(f.Status) {
				r.stopped[fmt.Sprintf("%s line %d", report.File, f.Line)] = true
			}
		}
	}
}

func same10(load Loader, path string, inputs []string, cache *p10.Cache) (r sameRun) {
	r.stopped = {}
	c, err := p10.CompileL3Cached(cache, nil, p10.Loader(load), path)

	if err != nil {
		r.refused = sameName(l3Refusal(err))

		return r
	}

	// The reports of the two have the same fields.
	b, err := json.Marshal(c.RunTests())
	if err == nil {
		err = json.Unmarshal([]byte(sameName(string(b))), &r.tests)
	}

	if err != nil {
		r.refused = err.Error()

		return r
	}

	r.add()

	if !c.HasMain {
		return r
	}

	for i, in := range inputs {
		o, err := c.Main([]byte(in), sameFuel)
		if err != nil {
			r.mains = append(r.mains, "main: "+err.Error())
			continue
		}

		var (
			output string
			failed bool
			at []string
		)

		if o.Status == "value" {
			output, failed = p10.L3Output(o.Value)
		}

		for _, def := range o.At {
			file, line := c.Place(def)
			at = append(at, fmt.Sprintf("%s:%d", file, line))
		}

		if sameStopped(o.Status) {
			r.stopped[fmt.Sprintf("main %d", i)] = true
		}

		r.mains = append(r.mains, sameMain(o.Status, o.Message, output, failed, at))
	}

	return r
}

func same11(load Loader, path string, inputs []string, cache *Cache) (r sameRun) {
	r.stopped = {}

	c, err := CompileL3Cached(cache, nil, load, path)
	if err != nil {
		r.refused = l3Refusal(err)

		return r
	}

	c.Limit = sameLimit
	r.tests = c.RunTests()

	r.add()

	if !c.HasMain {
		return r
	}

	for i, in := range inputs {
		late, stop := startClock(sameLimit)
		o, err := c.mainWithin([]byte(in), late)

		stop()

		if err != nil {
			r.mains = append(r.mains, "main: "+err.Error())
			continue
		}

		var (
			output string
			failed bool
			at []string
		)

		if o.Status == "value" {
			output, failed = L3Output(o.Value)
		}

		for _, def := range o.At {
			file, line := c.Place(def)
			at = append(at, fmt.Sprintf("%s:%d", file, line))
		}

		if sameStopped(o.Status) {
			r.stopped[fmt.Sprintf("main %d", i)] = true
		}

		r.mains = append(r.mains, sameMain(o.Status, o.Message, output, failed, at))
	}

	return r
}

// strPattern is whether Prototype 10 refused a :: pattern of a Str, which Prototype 11 has and it has not: its refusal is at a ::, where it wanted a Str.
func strPattern(load Loader, path, refused string) bool {
	at := sameRefusal.FindStringSubmatch(refused)
	if at == nil || at[1] != path {
		return false
	}

	text, ok := load(path)
	if !ok {
		return false
	}

	line, _ := strconv.Atoi(at[2])
	column, _ := strconv.Atoi(at[3])
	lines := strings.Split(text, "\n")

	if line < 1 || line > len(lines) {
		return false
	}

	// A column counts characters.
	written := []rune(lines[line-1])

	return column >= 1 && column < len(written) && string(written[column-1:column+1]) == "::"
}

func (s *sameness) compare(name string, load Loader, path string, inputs []string) {
	s.workers.do(func() {
		a, b := same10(load, path, inputs, s.old), same11(load, path, inputs, s.new)
		stopped := map[string]bool{}

		maps.Copy(stopped, a.stopped)
		maps.Copy(stopped, b.stopped)

		was, is := a.text(stopped), b.text(stopped)

		s.workers.mu.Lock()

		defer s.workers.mu.Unlock()

		s.apart += len(stopped)

		if was != is && strPattern(load, path, a.refused) {
			s.apart++

			return
		}

		if was != is {
			s.t.Errorf("%s:\nPrototype 10: %.2000s\nPrototype 11: %.2000s", name, was, is)
			return
		}

		s.compared++

		if a.refused == "" {
			s.accepted++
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
	}
	full := os.Getenv("P11_SAME_FULL") != ""
	each, generated := 4, 60

	if full {
		each, generated = 1, 3_000
	}

	// The example programs, each file as a program, with the folder of l3/programs it is under as its root.
	inputs := []string{
		"",
		"a b a",
		"the cat saw The dog; the end.",
		`{"a": [1, 2.5, "x\u00e9"], "b": {}}`,
		"[1,\n 2,\n x]",
		"ÉCOLE école 日本語 😀",
		"\xff",
	}

	if err := filepath.WalkDir(l3Programs, func(path string, d fs.DirEntry, err error) error {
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
	}); err != nil {
		t.Fatal(err)
	}

	for _, p := range []struct {
		name string
		input []byte
	}{
		{
			name: "words",
			input: wordsInput(),
		},
		{
			name: "json",
			input: jsonInput(),
		},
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
	t.Logf("%d programs the same, %d of them accepted; %d tests or runs of main left out, which fuel, time, depth or a pattern on a Str set apart", s.compared, s.accepted, s.apart)

	if s.accepted < generated/3 {
		t.Errorf("only %d accepted programs are compared", s.accepted)
	}
}
