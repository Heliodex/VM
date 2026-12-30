package fast

import (
	"io/fs"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The third stage of the L3 compiler written in L3, the checker, held against ../l3/compiler/check.l2: as for the stages before it (l3lex_test.go, l3parse_test.go), it must give the same bytes for the same files, which the L2 lowering and the property runner read as they are. Only this test runs it.

type l3Checking struct {
	t testing.TB
	old, new *Program
	cache *Cache
	checked, refused, unparsed int
	// why the last program had no files to check.
	why error
	// messages counts the checker's errors by their text without positions.
	messages map[string]int
	// workers runs the two checkers. Wait on it before reading checked, refused or messages.
	workers *workers
}

func newL3Checking(t testing.TB) *l3Checking {
	t.Helper()

	old, new := l3Stage(t, "check")

	w := newWorkers()
	t.Cleanup(w.wait)

	return &l3Checking{
		t: t,
		workers: w,
		old: old,
		new: new,
		// The library is in every program, so what is parsed is kept.
		cache: &Cache{
			Dir: t.TempDir(),
		},
		messages: map[string]int{},
	}
}

// units is the checker's input for a program, or false when a file of it does not parse or is missing.
func (c *l3Checking) units(load Loader, path string) ([]Value, bool) {
	c.t.Helper()

	b := &l3Build{
		stages: L3Stages,
		cache: c.cache,
		load: load,
		done: map[string]bool{},
	}

	if err := b.file(strings.TrimSuffix(path, ".l3"), ""); err != nil {
		c.why = err
		c.unparsed++

		return nil, false
	}

	units := make([]Value, len(b.units))

	for i, u := range b.units {
		v, err := u.value()
		if err != nil {
			c.t.Fatal(err)
		}

		units[i] = v
	}

	return units, true
}

var l3Positions = regexp.MustCompile(`line \d+, column \d+: `)

// run runs both checkers on the files of a program.
func (c *l3Checking) run(name, text string, units []Value) {
	c.t.Helper()

	input := pipeList(units)

	c.workers.do(func() {
		v, ok := sameResult(c.t, c.old, c.new, name, text, input)

		c.workers.mu.Lock()
		defer c.workers.mu.Unlock()

		switch {
		case ok:
			c.checked++
		case v != nil:
			c.refused++
			c.messages[l3Positions.ReplaceAllString(pipeText(v), "")]++
		}
	})
}

func (c *l3Checking) program(name, text string, load Loader, path string) {
	c.t.Helper()

	if units, ok := c.units(load, path); ok {
		c.run(name, text, units)
	}
}

// The files that the sources of the tests use besides the library's.
var l3CheckFiles = map[string]string{
	"deep/shapes.l3": `use list

pub(all) type Pair a = Pair a a

pub(all) type Point = { x : Int, y : Int }

pub type Counter = Counter Int

pub type Box a = { item : a }

type Hidden = Hidden

pub(all) type Tree a =
	| Leaf
	| Node (Tree a) a (Tree a)

pub alias Both = Pair Int

pub start : Counter
start = Counter 0

pub bump : Counter -> Counter
bump (Counter n) = Counter (n + 1)

pub read : Counter -> Int
read (Counter n) = n

pub swap : Pair a -> Pair a
swap (Pair a b) = Pair b a

pub max : Ord a. a -> a -> a
max a b = if a < b then b else a

pub boxed : a -> Box a
boxed item = Box { item }

secret : Int
secret = 1
`,
	"deep/private.l3": "test False\n",
	"loop.l3": "use loop2\n",
	"loop2.l3": "use loop\n",
}

// source checks a text as the file a.l3, beside the files above.
func (c *l3Checking) source(name, text string) {
	c.t.Helper()

	c.program(name, text, func(path string) (string, bool) {
		if path == "a.l3" {
			return text, true
		}

		s, ok := l3CheckFiles[path]

		return s, ok
	}, "a.l3")
}

var (
	l3RepoRead sync.Once
	l3RepoPrograms map[string][]Value
)

// l3Repo is every L3 file of this prototype as a program of its own, with the folder its uses are from: the nearest in which all of them are found.
func (c *l3Checking) l3Repo() map[string][]Value {
	c.t.Helper()

	// Read once for all the tests; each gets a map of its own.
	l3RepoRead.Do(func() {
		l3RepoPrograms = c.readRepo()
	})

	if l3RepoPrograms == nil {
		c.t.Fatal("the L3 files could not be read")
	}

	return maps.Clone(l3RepoPrograms)
}

func (c *l3Checking) readRepo() (programs map[string][]Value) {
	c.t.Helper()

	programs = map[string][]Value{}

	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".l3" {
			return err
		}

		for root := filepath.Dir(path); ; root = filepath.Dir(root) {
			name, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}

			if units, ok := c.units(FileLoader(root), name); ok {
				programs[path] = units

				return nil
			}

			if filepath.Base(root) == ".." || root == "." {
				c.t.Errorf("%s: no folder its uses are all in", path)

				return nil
			}
		}
	})
	if err != nil {
		c.t.Fatal(err)
	}

	return programs
}

// Every L3 file of the prototype, the library's among them, and every string of the Go tests here, which hold the sources of the error cases.
func TestL3CheckInL3(t *testing.T) {
	t.Parallel()

	c := newL3Checking(t)
	programs := c.l3Repo()

	stdFiles, err := fs.Glob(stdFiles, "std/*.l3")
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range stdFiles {
		c.program(path, "", FileLoader("std"), filepath.Base(path))
	}

	// Outside the whole sweep, only the strings that look like a program of L3, and no file that a larger program holds: its declarations and tests are checked there.
	full := os.Getenv("P10_L3CHECK_FULL") != ""

	names := sortedKeys(programs)
	slices.SortStableFunc(names, func(a, b string) int {
		return len(programs[b]) - len(programs[a])
	})

	held := map[string]bool{}

	for _, name := range names {
		units := programs[name]
		last, err := EncodeValue(units[len(units)-1])
		if err != nil {
			t.Fatal(err)
		}

		if !full && held[string(last)] {
			continue
		}

		for _, u := range units {
			b, err := EncodeValue(u)
			if err != nil {
				t.Fatal(err)
			}

			held[string(b)] = true
		}

		c.run(name, "", units)
	}

	c.workers.wait()
	files := c.checked + c.refused
	sources := repoSources(t)

	for _, name := range sortedKeys(sources) {
		text := sources[name]
		if !strings.HasSuffix(name, ".l3") && (full || strings.Contains(text, " : ") || strings.HasPrefix(text, "test ")) {
			c.source(name, text)
		}
	}

	c.workers.wait()
	t.Logf("%d files; %d programs checked, %d refused with %d messages, %d not parsed", files, c.checked, c.refused, len(c.messages), c.unparsed)
}

func sortedKeys[V any](m map[string]V) []string {
	var keys []string

	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}

// A part of the syntax as a tree that can be changed: a constructor of a type of ast.l3, a tuple, a list, or an Int or Str.
type l3Node struct {
	kind string
	tag int
	kids []*l3Node
	atom Value
}

// The values of each constructor of the types of ast.l3, in order: i is an Int, s a Str, a name of a type, [x] a list and (x y) a tuple.
var l3Syntax = map[string][]string{
	"Syn": {"s i", "s s [Syn] i", "Syn i", "[Syn] i", "Syn Syn i"},
	"Pat": {"i", "s i", "i i", "s i", "[Pat] i", "[Pat] i", "Pat Pat i", "s s [Pat] i", "s s [(s Pat i)] i", "[Pat] i", "Pat s i"},
	"Expr": {"i i", "s i", "s i", "s s i", "s s i", "[Expr] i", "[Expr] i", "Expr [Expr] i", "s Expr Expr i", "Expr i", "Expr s i", "s s [(s Expr i)] i", "Expr [(s Expr i)] i", "[Pat] Expr i", "Pat Expr Expr i", "Expr Expr Expr i", "Expr [Arm] i", "Expr Pat i"},
	"Arm": {"Pat [Expr] Expr i"},
	"TBody": {"[(s [Syn] i)]", "[(s Syn i)]"},
	"Def": {"i s [(s s i)] Syn [Pat] Expr i"},
	"Decl": {"s s i", "i s [s] TBody i", "i s [s] Syn i", "Def", "[(s Syn i)] Expr i i"},
}

// l3Fields splits a list of types at the spaces outside brackets.
func l3Fields(s string) (out []string) {
	depth, start := 0, 0

	for i, r := range s + " " {
		switch r {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ' ':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}

	return out
}

// l3Product splits a product of n values.
func l3Product(v Value, n int) []Value {
	out := make([]Value, n)

	for i := range n - 1 {
		out[i], v = v.(*Cell).Head, v.(*Cell).Tail
	}

	if n > 0 {
		out[n-1] = v
	}

	return out
}

func l3Read(kind string, v Value) *l3Node {
	n := &l3Node{
		kind: kind,
	}

	switch {
	case kind == "i" || kind == "s":
		n.atom = v
	case kind[0] == '[':
		for ; v != NIL; v = v.(*Cell).Tail {
			n.kids = append(n.kids, l3Read(kind[1:len(kind)-1], v.(*Cell).Head))
		}
	case kind[0] == '(':
		types := l3Fields(kind[1 : len(kind)-1])
		for i, x := range l3Product(v, len(types)) {
			n.kids = append(n.kids, l3Read(types[i], x))
		}
	default:
		con := v.(*Con)
		n.tag = con.Tag

		types := l3Fields(l3Syntax[kind][n.tag])
		for i, x := range l3Product(con.Payload, len(types)) {
			n.kids = append(n.kids, l3Read(types[i], x))
		}
	}

	return n
}

func (n *l3Node) value() Value {
	if n.atom != nil {
		return n.atom
	}

	kids := make([]Value, len(n.kids))
	for i, k := range n.kids {
		kids[i] = k.value()
	}

	switch {
	case n.kind[0] == '[':
		return pipeList(kids)
	case n.kind[0] == '(':
		return tuple(kids...)
	case len(kids) == 0:
		return &Con{
			Tag: n.tag,
			Payload: NIL,
		}
	}

	return &Con{
		Tag: n.tag,
		Payload: tuple(kids...),
	}
}

func (n *l3Node) clone() *l3Node {
	c := *n
	c.kids = make([]*l3Node, len(n.kids))

	for i, k := range n.kids {
		c.kids[i] = k.clone()
	}

	return &c
}

func (n *l3Node) walk(f func(*l3Node)) {
	f(n)

	for _, k := range n.kids {
		k.walk(f)
	}
}

// l3Pool is the parts of programs to put into others, by kind.
type l3Pool map[string][]*l3Node

func (p l3Pool) add(n *l3Node) {
	n.walk(func(k *l3Node) {
		if len(p[k.kind]) < 4000 {
			p[k.kind] = append(p[k.kind], k)
		}
	})
}

// change makes one to three changes to the declarations of a file, each of which leaves them well formed, as the parser could not give them all: the checker is to refuse them.
func (p l3Pool) change(r *rand.Rand, decls *l3Node) {
	for range 1 + r.IntN(3)*r.IntN(2) {
		nodes := map[string][]*l3Node{}

		decls.walk(func(n *l3Node) {
			nodes[n.kind] = append(nodes[n.kind], n)
		})

		kinds := sortedKeys(nodes)
		// Expressions, patterns, names and lists matter most.
		weighted := []string{"Expr", "Expr", "Expr", "Expr", "Pat", "Pat", "Syn", "s", "s", "s", "list", "list", "i"}
		kind := weighted[r.IntN(len(weighted))]

		if kind == "list" {
			var lists []*l3Node

			for _, k := range kinds {
				if k[0] == '[' {
					for _, l := range nodes[k] {
						if len(l.kids) > 0 {
							lists = append(lists, l)
						}
					}
				}
			}

			if len(lists) == 0 {
				continue
			}

			l := lists[r.IntN(len(lists))]
			i := r.IntN(len(l.kids))

			switch r.IntN(4) {
			case 0:
				l.kids = slices.Delete(l.kids, i, i+1)
			case 1:
				l.kids = slices.Insert(l.kids, i, l.kids[i].clone())
			case 2:
				j := r.IntN(len(l.kids))
				l.kids[i], l.kids[j] = l.kids[j], l.kids[i]
			case 3:
				if pool := p[l.kids[i].kind]; len(pool) > 0 {
					l.kids = slices.Insert(l.kids, i, pool[r.IntN(len(pool))].clone())
				}
			}

			continue
		}

		of := nodes[kind]
		if len(of) == 0 {
			continue
		}

		n := of[r.IntN(len(of))]

		// Half the time from the same file, whose names are the likeliest to mean something.
		from := p[kind]
		if r.IntN(2) == 0 {
			from = of
		}

		if len(from) == 0 {
			continue
		}

		other := from[r.IntN(len(from))].clone()
		*n = *other
	}
}

// Declarations changed at random: most of the files still refer to what there is, so that the mistakes are of types, names and coverage.
func TestL3CheckInL3Changed(t *testing.T) {
	t.Parallel()

	c := newL3Checking(t)
	programs := c.l3Repo()

	// Outside the whole sweep, a few changes of every program but those of many files, which take long, and of one in every few of the tests' strings.
	each, every, largest := 2, 4, 8
	if os.Getenv("P10_L3CHECK_FULL") != "" {
		each, every, largest = 100, 1, math.MaxInt
	}

	// Parts of the error cases' sources too.
	sources := repoSources(t)

	for i, name := range sortedKeys(sources) {
		text := sources[name]
		if i%every == 0 && !strings.HasSuffix(name, ".l3") && strings.Contains(text, " : ") {
			if units, ok := c.units(files(map[string]string{"a.l3": text}), "a.l3"); ok {
				programs[name] = units
			}
		}
	}

	pool := l3Pool{}
	read := map[string]*l3Node{}

	for _, name := range sortedKeys(programs) {
		units := programs[name]
		// The last file is the program's own: (path . (standard . declarations)).
		parts := l3Product(units[len(units)-1].(*Con).Payload, 3)
		read[name] = l3Read("[Decl]", parts[2])
		pool.add(read[name])
	}

	r := rand.New(rand.NewPCG(9, 10))

	for _, name := range sortedKeys(programs) {
		units := programs[name]
		last := len(units) - 1
		parts := l3Product(units[last].(*Con).Payload, 3)
		// A program of many files takes long.
		if len(units) > largest {
			continue
		}

		times := each

		for range times {
			decls := read[name].clone()
			pool.change(r, decls)

			changed := slices.Clone(units)
			changed[last] = &Con{
				Tag: 0,
				Payload: tuple(parts[0], parts[1], decls.value()),
			}
			c.run(name+" changed", "", changed)
		}
	}

	c.workers.wait()
	t.Logf("%d changed programs checked, %d refused with %d messages", c.checked, c.refused, len(c.messages))
}

// A source for each of the checker's mistakes, and for what else reaches far into it.
var l3CheckMistakes = []string{
	"f : [Int]\nf = ~\n",
	"f : ~\nf = []\n",
	"f : Int\nf = ~ 1\n",
	"f : Bool\nf = ~ < ~\n",
	"f : Int\nf = g\n",
	"use list\nf : Int\nf = list\n",
	"f : Int\nf = \"a\"\n",
	"f : Int\nf =\n\tlet g = \\x -> x x\n\t1\n",
	"f : a -> a -> Bool\nf x y = x < y\n",
	"f : Bool\nf = (\\x -> x) < (\\y -> y)\n",
	"f : Bool\nf = (\\x -> x) == (\\y -> y)\n",
	"use map\nf : Int\nf =\n\tlet m = map.put map.empty (map.put map.empty 1 1) 2\n\t1\n",
	"f : Map (Int -> Int) Int -> Int\nf m = 1\ng : Bool\ng = f == f\n",
	"type T = A a\n",
	"f : Nope\nf = 1\n",
	"f : m.T\nf = 1\n",
	"use list\nf : list.Nope\nf = 1\n",
	"use deep/shapes\nf : shapes.Hidden\nf = 1\n",
	"f : Option Int Int\nf = 1\n",
	"f : Map Int\nf = 1\n",
	"type T a = A a\nf : T\nf = 1\n",
	"alias A = [A]\n",
	"alias A = B\nalias B = A\n",
	"type T = A\npub f : T -> Int\nf x = 1\n",
	"type T = A\npub alias U = [T]\n",
	"type T = A\npub(all) type U = B T\n",
	"type T = A\npub(all) type U = { b : T }\n",
	"f : Int -> Int\nf n =\n\tmatch n\n\t\t(x, x) => 1\n",
	"f : (Int, Int) -> Int\nf (x, x) = x\n",
	"f : Int -> Int\nf n =\n\tmatch n\n\t\t1 | x => 1\n",
	"f : (Int, Int) -> Int\nf n =\n\tmatch n\n\t\t(x, 1) | (1, y) => 1\n",
	"f : (Int, Int) -> Int\nf n =\n\tmatch n\n\t\t(x, _) | (_, _) => 1\n",
	"f : (Int, Str) -> Int\nf n =\n\tmatch n\n\t\t(x, _) | (_, x) => 1\n",
	"f : Int\nf = C 1\n",
	"f : Int\nf = m.C\n",
	"use list\nf : Int\nf = list.C\n",
	"use deep/shapes\nf : Int\nf = shapes.read (shapes.Counter 1)\n",
	"type P = { x : Int }\nf : Int\nf =\n\tlet p = P { y = 1 }\n\t1\n",
	"type P = { x : Int }\nf : P\nf = P { x = 1, x = 2 }\n",
	"type P = { x : Int }\nf : P\nf = P { }\n",
	"type P = { x : Int, y : Int }\nf : P\nf = P { x = 1 }\n",
	"type T = A\nf : T\nf = T { x = 1 }\n",
	"use deep/shapes\nf : Int\nf =\n\tlet b = shapes.Box { item = 1 }\n\t1\n",
	"use deep/shapes\nf : shapes.Box Int -> Int\nf b = b.item\n",
	"use deep/shapes\nf : shapes.Box Int -> Int\nf b = { b with item = 1 }.item\n",
	"f : Bool\nf = True 1\n",
	"f : Bool -> Int\nf x =\n\tmatch x\n\t\tTrue 1 => 1\n\t\t_ => 2\n",
	"type T = A Int\nf : T -> Int\nf t =\n\tmatch t\n\t\tA x y => 1\n",
	"f : Option Int -> Int\nf (Some x) = x\n",
	"type P = { x : Int }\nf : Int\nf =\n\tlet g = \\p -> p.x\n\t1\n",
	"f : Int -> Int\nf x = x.y\n",
	"type P = { x : Int }\nf : P -> Int\nf p = p.z\n",
	"g : Int -> Int\ng x = x\nf : Int\nf = g 1 2\n",
	"type T = A Int\nf : T\nf = A 1 2\n",
	"f : Int -> Int\nf x = (Ok x)?\n",
	"f : Int -> Int\nf x = (Some x)?\n",
	"f : Int\nf =\n\tlet g = \\x -> x?\n\t1\n",
	"f : Int -> Result Int Str\nf x = Ok (x?)\n",
	"f : Result Int Int -> Result Int Str\nf x = Ok (x?)\n",
	"f : Option Int -> Result Int Str\nf x = Ok (x?)\n",
	"f : Int -> Int\nf x =\n\tlet p = { x with y = 1 }\n\t1\n",
	"f : Int -> Int\nf x = { x with y = 1 }\n",
	"f : Int\nf =\n\tlet g = \\x -> { x with y = 1 }\n\t1\n",
	"f : Option Int -> Option Int\nf x =\n\tmatch x\n\t\t_ if x? > 0 => x\n\t\t_ => x\n",
	"f : Int -> Int\nf n =\n\tmatch n\n\t\t_ => 1\n\t\t0 => 2\n",
	"f : Int -> Int\nf n =\n\tmatch n\n\t\t1 => 1\n",
	"type T = A | B (Option Int) T\nf : T -> T -> Int\nf s t =\n\tmatch (s, t)\n\t\t(A, _) => 1\n\t\t(_, A) => 1\n\t\t(B None _, B _ _) => 1\n\t\t(B (Some _) A, _) => 1\n",
	"f : [Int] -> [Int] -> Int\nf a b =\n\tmatch (a, b)\n\t\t([], []) => 1\n\t\t([1, _], _) => 1\n\t\t(_, _ :: _ :: _) => 1\n",
	"f : Int -> Bool\nf n = n is m\n",
	"f : [Int] -> Int\nf xs =\n\tlet x :: _ = xs\n\tx\n",
	"use list\nf : Int -> Int\nf list = list.length\n",
	"use deep/shapes\nf : Int\nf = shapes.secret\n",
	"use deep/shapes\nf : Int\nf = shapes.nothing\n",
	"type Int = A\n",
	"alias Str = Int\n",
	"type T = A\ntype T = B\n",
	"alias T = Int\ntype T = B\n",
	"type T = A | A\n",
	"type T = A\ntype U = A\n",
	"type T = Some Int\n",
	"type T = True\n",
	"type T = A\ntype A = { x : Int }\n",
	"type A = { x : Int, x : Int }\n",
	"f : Ord b. Int -> Int\nf x = x\n",
	"f : Int\nf = 1\nf : Int\nf = 2\n",
	"pub main : Int -> Int\nmain x = x\n",
	"f : Int\nf x = x\n",
	"f : Int -> Int\nf x y = x\n",
	"test for x : a\n\tTrue\n",
	"test for x : Int, x : Int\n\tTrue\n",
	"test for x : Int -> Int\n\tTrue\n",
	"type T = A (Int -> Int)\ntest for x : T\n\tTrue\n",
	"type T a = A\nalias U = T (Int -> Int)\ntest for x : U\n\tTrue\n",
	"use map\ntest for x : Map (Map Int Int) Int\n\tTrue\n",
	"type F = F (Int -> Int)\ntest for x : Map F Int\n\tTrue\n",
	"use deep/shapes\ntest for x : shapes.Counter\n\tTrue\n",
	"use deep/shapes\ntest for x : [shapes.Box Int]\n\tTrue\n",
	"use list\nuse deep/shapes as list\n",
	"use str as s\nuse map as s\n",
	"test 1\n",
	"f : Int\nf = f 1\n",
}

// Sources the checker accepts, which reach far into it.
var l3CheckAccepted = []string{
	l3UnitProgram,
	"use deep/shapes\nuse list\nuse map\ntype R a = { x : a, y : [R a] }\ntype T = L | N T Int (Option T) (R Str)\ntest for t : T, m : Map (Int, Str) [Bool], b : shapes.Tree Int, p : shapes.Pair shapes.Point, r : R (Option (Result Int Str))\n\tTrue\nf : shapes.Tree a -> Int\nf t =\n\tmatch t\n\t\tshapes.Leaf => 0\n\t\tshapes.Node l _ r => f l + f r\ng : shapes.Point -> shapes.Point\ng p = { p with x = p.y }\nh : Int -> shapes.Point\nh x =\n\tlet y = x\n\tshapes.Point { x, y }\npub main : Str -> Result Str Str\nmain s = Ok s\ntest (list.map (shapes.Pair 1) [1] |> list.length) == 1\ntest map.entries (map.put map.empty 1 2) == [(1, 2)] fuel 100\n",
}

func TestL3CheckInL3Messages(t *testing.T) {
	t.Parallel()

	c := newL3Checking(t)

	for _, text := range l3CheckMistakes {
		unparsed := c.unparsed
		c.source("mistake", text)

		if c.unparsed > unparsed {
			t.Errorf("%q does not parse: %v", text, c.why)
		}
	}

	c.workers.wait()
	refused := c.refused

	for _, text := range l3CheckAccepted {
		c.source("accepted", text)
	}

	c.workers.wait()

	if c.refused > refused || c.checked < len(l3CheckAccepted) {
		t.Errorf("not every source is accepted: %v %s", c.why, strings.Join(sortedKeys(c.messages), "\n"))
	}

	// Only a file of the library has built-ins, so a source is given the name of one.
	if units, ok := c.units(files(map[string]string{"a.l3": "chars : Int\nchars = 1\n"}), "a.l3"); ok {
		parts := l3Product(units[len(units)-1].(*Con).Payload, 3)

		path, err := pipeSource("str")
		if err != nil {
			t.Fatal(err)
		}

		units[len(units)-1] = &Con{
			Tag: 0,
			Payload: tuple(path, parts[1], parts[2]),
		}
		c.run("built-in of this file", "", units)
	}

	c.workers.wait()

	var said strings.Builder

	for _, m := range sortedKeys(c.messages) {
		said.WriteString(m + "\n")
	}

	for _, want := range []string{
		"is not defined", "is a file: write", "expected ", "but this is", "holds itself", "in the signature", "cannot be ordered", "cannot be compared", "cannot be a map key", "is not a parameter of this type", "is not a type", "is not a file this one uses", "has no type", "is not pub", "takes 1 types", "refers to itself", "is pub, but mentions", "is bound twice", "every alternative must bind the same names: ", "every alternative must bind the same names\n", "is not a constructor", "has no constructor", "belongs to a type that is not pub(all)", "is not pub(all): its fields", "is not a record\n", "has no field", "is given twice", "takes no values", "values, not", "a parameter is a name", "is not a record, and has no field", "must have a known type here: ", "which does not take", "takes 1 values", "? returns an Err", "? returns None", "before ? is not known", "? takes a Result or an Option", "needs the field", "record that with copies must have a known type", "with copies a record, not", "? cannot be used in a guard", "never reached", "match does not cover", "binds no names", "a let takes a pattern", "both a value and a file", "has no value", "is a built-in type", "is declared twice", "the constructor", "is a built-in constructor", "both a record and a constructor", "is not in the signature", "is defined twice", "is a built-in of this file", "p10 runs only a main", "more parameters than its signature", "cannot hold a type variable", "cannot hold a function", "cannot make up values", "two files are used as",
	} {
		if !strings.Contains(said.String(), want) {
			t.Errorf("no source gives %q; given:\n%s", want, said.String())
		}
	}

	t.Logf("%d checked, %d refused with %d messages", c.checked, c.refused, len(c.messages))
}

// A program that nests deeply or is long must end the same way in both: the machine limits how deep a run goes, and the two stages need not use the same depth for one level of the source.
func TestL3CheckInL3Depth(t *testing.T) {
	t.Parallel()

	c := newL3Checking(t)

	sizes := []int{300}
	if os.Getenv("P10_L3CHECK_FULL") != "" {
		// Much larger programs do not get through the parser.
		sizes = []int{300, 8000}
	}

	for _, n := range sizes {
		times := func(s string) string {
			return strings.Repeat(s, n)
		}
		each := func(format string) string {
			var b strings.Builder

			for i := range n {
				b.WriteString(strings.ReplaceAll(format, "N", strconv.Itoa(i)))
			}

			return b.String()
		}

		for name, text := range map[string]string{
			"brackets": "f : Int\nf = " + times("(") + "1" + times(")") + "\n",
			"a nested list": "f : Int\nf =\n\tlet x = " + times("[") + "1" + times("]") + "\n\t1\n",
			"a long list": "f : [Int]\nf = [" + times("1, ") + "1]\n",
			"a long sum": "f : Int\nf = 1" + times(" + 1") + "\n",
			"a long cons": "f : [Int]\nf = " + times("1 :: ") + "[]\n",
			"nested applications": "g : Int -> Int\ng x = x\nf : Int\nf = " + times("g (") + "1" + times(")") + "\n",
			"many lets": "f : Int\nf =\n" + times("\tlet x = 1\n") + "\tx\n",
			"many ?": "f : Result Int Str -> Result Int Str\nf r =\n" + times("\tlet x = r?\n") + "\tOk x\n",
			"many arms": "f : Int -> Int\nf n =\n\tmatch n\n" + each("\t\tN => 1\n") + "\t\t_ => 0\n",
			"many declarations": each("fN : Int\nfN = 1\n"),
			"a deep type": "f : " + times("[") + "Int" + times("]") + " -> Int\nf x = 1\n",
		} {
			// One that the parser refuses as too deep has nothing to check.
			units, ok := c.units(files(map[string]string{"a.l3": text}), "a.l3")
			if !ok {
				if n <= 300 {
					t.Error(name, c.why)
				}

				continue
			}

			c.run(name+" of "+strconv.Itoa(n), "", units)
		}
	}
}
