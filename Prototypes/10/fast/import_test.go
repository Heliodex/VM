package fast

import (
	"strings"
	"testing"
)

const shapes = "type Shape =\n\t| Square Int\n\t| Dot\nlet area = fn s\n\tmatch s\n\t\tSquare n -> (* n n)\n\t\tDot -> 0\n"

// build compiles main.l2 of the files and runs it on the input 1.
func build(t *testing.T, files map[string]string) (Value, error) {
	t.Helper()

	c, err := NewCompiler(testStages(t), func(path string) (string, bool) {
		s, ok := files[path]

		return s, ok
	}).Compile("main.l2")
	if err != nil {
		return nil, err
	}

	out := Run(c.Program, Small(1), Unlimited)
	if out.Status != "value" {
		t.Fatal(out.Status, out.Message)
	}

	return out.Value, nil
}

// source is a program file with these imports and this program, and no tests.
func source(imports, program string) string {
	return "A file.\n---\n" + imports + "\n---\n" + program + "\n---\n"
}

func TestImportErrors(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		files map[string]string
		want string
	}{
		"a type in two files": {
			{
				"a.l2": source("", shapes+"1"),
				"b.l2": source("", shapes+"2"),
				"main.l2": source("a = a.l2\nb = b.l2", "fn x\n\tx"),
			},
			"type Shape is declared by both a.l2 and b.l2",
		},
		"a cycle": {
			{
				"a.l2": source("m = main.l2", "1"),
				"main.l2": source("a = a.l2", "fn x\n\tx"),
			},
			"imports itself",
		},
		"a wrong use of an import": {
			{
				"n.l2": source("", "[1]"),
				"main.l2": source("n = n.l2", "fn x\n\t(+ x n)"),
			},
			"expected Int",
		},
		"a program that is not a function": {
			{
				"main.l2": source("", "5"),
			},
			"function of its input",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := build(t, c.files); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
		})
	}
}

func TestImports(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		files map[string]string
		want int
	}{
		"a value that is not a function": {
			{
				"n.l2": source("", "(+ 40 1)"),
				"main.l2": source("n = n.l2", "fn x\n\t(+ x n)"),
			},
			42,
		},
		"a type of an imported file": {
			{
				"shapes.l2": source("", shapes+"area"),
				"main.l2": source("area = shapes.l2", "fn x\n\t(+ (area (Square (+ x 2))) (area Dot))"),
			},
			9,
		},
		"a record of functions": {
			{
				"ops.l2": source("", "type Ops = Ops\n\ttwice: Int -> Int\n\tmore: Int -> Int\nlet dbl = fn n\n\t(* n 2)\nlet inc = fn n\n\t(+ n 1)\nOps\n\ttwice = dbl\n\tmore = inc"),
				"main.l2": source("ops = ops.l2", "fn x\n\t((twice ops) ((more ops) x))"),
			},
			4,
		},
		"an import of an import, reached twice": {
			{
				"shapes.l2": source("", shapes+"area"),
				"unit.l2": source("area = shapes.l2", "(Square 3)"),
				"main.l2": source("unit = unit.l2\narea = shapes.l2", "fn x\n\t(+ x (area unit))"),
			},
			10,
		},
		"a generic value": {
			{
				"id.l2": source("", "fn x\n\tx"),
				"main.l2": source("id = id.l2", "fn x\n\tlet s = (id \"a\")\n\t(id x)"),
			},
			1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			v, err := build(t, c.files)
			if err != nil {
				t.Fatal(err)
			}

			if v != Small(c.want) {
				t.Fatalf("%v, want %d", v, c.want)
			}
		})
	}
}

// The map primitives, applied in full and one argument at a time, and a map as a field's type.
func TestMapsInL2(t *testing.T) {
	t.Parallel()

	const program string = `type Seen = Seen
	map: Map Int Int
fn x
	let put = (mapPut mapEmpty)
	let m = (put x 40)
	let s =
		Seen
			map = (mapPut m 7 2)
	let get = (mapGet (map s))
	(+ (get x 0) (mapGet (map s) 7 0))`

	v, err := build(t, {
		"main.l2": source("", program),
	})
	if err != nil {
		t.Fatal(err)
	}

	if v != Small(42) {
		t.Fatal(v)
	}
}
