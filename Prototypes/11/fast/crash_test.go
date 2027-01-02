package fast

import (
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"proto11/fast/machine"
)

// What must hold of the compiler on any input, on inputs made up at random: it gives a module or a message, never a stage that stops; a message's position is in the source; and a program that is accepted does not go wrong when it runs. None of this says that an answer is the right one, which l3expect_test.go does for the sources it has.
//
// P11_L3CRASH_FULL=1 takes many more inputs.
type l3Crashing struct {
	t testing.TB
	stages Stages
	cache *Cache
}

var l3Position = regexp.MustCompile(`^a\.l3: line (\d+), column \d+: `)

func l3CrashSize(few, many int) int {
	if os.Getenv("P11_L3CRASH_FULL") != "" {
		return many
	}

	return few
}

// compile gives the program of a text, or nil when it is refused.
func (c *l3Crashing) compile(text string) *Compiled {
	compiled, err := CompileCached(c.cache, nil, l3Loader(text), "a.l3")
	if err == nil {
		return compiled
	}

	if s := err.Error(); strings.Contains(s, " stage ") && !strings.Contains(s, "host_limit") {
		c.t.Errorf("%q: %s", text, s)
	} else if m := l3Position.FindStringSubmatch(s); m != nil {
		if line, _ := strconv.Atoi(m[1]); line < 1 || line > strings.Count(text, "\n")+2 {
			c.t.Errorf("%q: there is no such line: %s", text, s)
		}
	}

	return nil
}

func FuzzL3Compile(f *testing.F) {
	for name, text := range repoSources(f) {
		if strings.HasSuffix(name, ".l3") && len(text) < 2_000 {
			f.Add(text)
		}
	}

	g := l3Generator{rand.New(rand.NewPCG(7, 8))}

	for range 40 {
		f.Add(g.program())
	}

	stages, err := SeedStages()
	if err != nil {
		f.Fatal(err)
	}

	cache := &Cache{
		Dir: f.TempDir(),
	}

	f.Fuzz(func(t *testing.T, text string) {
		if utf8.ValidString(text) && len(text) < 4_000 {
			(&l3Crashing{
				t: t,
				stages: stages,
				cache: cache,
			}).compile(text)
		}
	})
}

// stage runs a stage, which must end with a value, unless its input nests too deeply.
func (c *l3Crashing) stage(name, of string, input machine.Value) (machine.Value, bool) {
	o := machine.Run(c.stages[name], machine.Limits{}, input)
	if o.Status != "value" && o.Status != "host_limit" {
		c.t.Errorf("%s: the %s stage is %s: %s", of, name, o.Status, o.Message)
	}

	return o.Value, o.Status == "value"
}

// result is stage for one that gives Ok of its result or Err of a message.
func (c *l3Crashing) result(name, of string, input machine.Value) (machine.Value, bool) {
	v, ok := c.stage(name, of, input)
	if !ok {
		return nil, false
	}

	tag, _ := tagOf(v)

	return valuesOf(v, 1)[0], tag == 0
}

func newL3Crashing(tb testing.TB) *l3Crashing {
	tb.Helper()

	stages, err := SeedStages()
	if err != nil {
		tb.Fatal(err)
	}

	return {
		t: tb,
		stages: stages,
		cache: {
			Dir: tb.TempDir(),
		},
	}
}

func TestL3AnyText(t *testing.T) {
	t.Parallel()

	c := newL3Crashing(t)
	w := newWorkers()

	defer w.wait()

	check := func(text string) {
		w.do(func() {
			c.compile(text)
		})
	}
	r := rand.New(rand.NewPCG(1, 2))
	g := l3Generator{rand.New(rand.NewPCG(5, 6))}
	sources := repoSources(t)
	names := sortedKeys(sources)

	for range l3CrashSize(40, 20_000) {
		check(randomText(r, r.IntN(40)))
		check(randomLines(r))

		text := g.program()

		check(text)
		check(mutate(r, text))

		// Part of a source of the tests or of a file, cut short and changed.
		part := []rune(sources[names[r.IntN(len(names))]])
		if len(part) > 500 {
			start := r.IntN(len(part) - 500)
			part = part[start : start+500]
		}

		check(string(part[:r.IntN(len(part)+1)]))
		check(mutate(r, string(part)))
	}
}

// Tokens taken out, doubled, swapped and moved reach mistakes that few texts do.
func TestL3AnyTokens(t *testing.T) {
	t.Parallel()

	c := newL3Crashing(t)
	w := newWorkers()

	defer w.wait()

	lex := func(text string) []machine.Value {
		source, err := strOf(text)
		if err != nil {
			t.Fatal(err)
		}

		v, ok := c.result("lex", strconv.Quote(text), source)
		if !ok {
			return nil
		}

		return listOf(v)
	}
	pool := lex("f : Int\nuse as type alias pub test if then else match let and or with x y X 1 \"s\" fuel for Ord Int ( ) [ ] { }, . : ? \\ | -> => = + - * / % :: :. ++ .. == != < <= > >= |> -x\n\ty\n\t\tz\n")

	if len(pool) == 0 {
		t.Fatal("the pool of tokens has no tokens")
	}

	r := rand.New(rand.NewPCG(3, 4))
	g := l3Generator{rand.New(rand.NewPCG(7, 8))}

	for range l3CrashSize(100, 30_000) {
		text := g.program()
		all := lex(text)

		if len(all) == 0 {
			continue
		}

		tokens := slices.Clone(all)

		for range 1 + r.IntN(3) {
			switch i := r.IntN(len(tokens)); r.IntN(6) {
			case 0:
				tokens = slices.Delete(tokens, i, i+1)
			case 1:
				tokens = slices.Insert(tokens, i, tokens[i])
			case 2:
				j := r.IntN(len(tokens))
				tokens[i], tokens[j] = tokens[j], tokens[i]
			case 3:
				tokens = slices.Insert(tokens, i, pool[r.IntN(len(pool))])
			case 4:
				tokens[i] = pool[r.IntN(len(pool))]
			case 5:
				tokens = tokens[:i]
			}

			if len(tokens) == 0 {
				break
			}
		}

		w.do(func() {
			c.stage("parse", strconv.Quote(text)+" with tokens changed", machine.ListOf(tokens...))
		})
	}
}

// Declarations changed after parsing: most of a file still refers to what there is, so that the mistakes are of types, names and coverage, which the parser could not all give. What the checker still accepts goes through the rest.
func TestL3ChangedDeclarations(t *testing.T) {
	t.Parallel()

	c := newL3Crashing(t)

	var programs [][]machine.Value

	read := func(load Loader, path string) {
		b := &build{
			stages: SeedStages,
			cache: c.cache,
			load: load,
			done: {},
		}

		// A program of many files takes long.
		if v, err := b.loadAll(path); err == nil && (len(listOf(v)) <= 8 || os.Getenv("P11_L3CRASH_FULL") != "") {
			programs = append(programs, listOf(v))
		}
	}

	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == ".l3" {
			read(FileLoader(filepath.Dir(path)), filepath.Base(path))
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, cases := range []string{"written", "strings"} {
		for i, x := range readL3Cases(t, l3Expect+cases+".jsonl") {
			if strings.HasPrefix(x.Out, "accepted") && i%l3CrashSize(4, 1) == 0 && utf8.ValidString(x.Src) {
				read(l3Loader(x.Src), "a.l3")
			}
		}
	}

	pool := l3Pool{}
	decls := make([]*l3Node, len(programs))

	for i, units := range programs {
		// The last file is the program's own: (path . (standard . declarations)).
		parts := fieldsOf(units[len(units)-1], 3)
		decls[i] = l3Read("[Decl]", parts[2])

		pool.add(decls[i])
	}

	r := rand.New(rand.NewPCG(9, 10))
	w := newWorkers()

	defer w.wait()

	for i, units := range programs {
		for range l3CrashSize(1, 100) {
			changed := decls[i].clone()

			pool.change(r, changed)

			last := len(units) - 1
			parts := fieldsOf(units[last], 3)
			input := slices.Clone(units)
			input[last] = record(parts[0], parts[1], changed.value())
			of := "changed " + textOf(parts[0])

			w.do(func() {
				checked, ok := c.result("check", of, machine.ListOf(input...))
				if !ok {
					return
				}

				if code, ok := c.stage("lower", of, checked); ok {
					c.stage("lift", of, code)
				}
			})
		}
	}
}

// An accepted program is well typed, so its tests end with a value, or run too long or too deep.
func TestL3TypedPrograms(t *testing.T) {
	t.Parallel()

	c := newL3Crashing(t)
	w := newWorkers()
	typed := &l3Typed{
		r: rand.New(rand.NewPCG(11, 12)),
	}
	n := l3CrashSize(30, 4_000)
	accepted := make([]bool, n)

	for i := range n {
		typed.wrong = []int{0, 0, 3, 10, 40}[i%5]
		text := typed.program()

		w.do(func() {
			compiled := c.compile(text)
			if compiled == nil {
				return
			}

			accepted[i] = true
			// A generated program may not end, and that is not what is asked about here.
			compiled.Limit = time.Second

			for j := range compiled.Tests {
				if o, _, _ := compiled.RunTest(j); o.Status == "error" {
					t.Errorf("%q: test %d: %s", text, j, o.Message)
				}
			}
		})
	}

	w.wait()

	var count int

	for _, ok := range accepted {
		if ok {
			count++
		}
	}

	if count < n/5 {
		t.Errorf("only %d of %d generated programs are accepted", count, n)
	}
}
