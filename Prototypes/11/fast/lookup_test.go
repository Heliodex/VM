package fast

import (
	"strings"
	"testing"
)

// A match of map.get and option.or_else of it are lookups, which build no Option; anything else calls map.get.
func TestLookupShortcuts(t *testing.T) {
	t.Parallel()

	stages, err := L3Stages()
	if err != nil {
		t.Fatal(err)
	}

	const head = "use map\nuse str\ntable : Map Str Int\ntable = map.put (map.put map.empty \"a\" 1) \"b\" 2\npub show : Int -> Str\nshow n = str.show_int n\n"

	for name, c := range map[string]struct {
		body    string
		lookups int
		want    string
	}{
		"match":            {"match map.get table s\n\t\tSome n => show n\n\t\tNone => \"-\"", 1, "1 -"},
		"None first":       {"match map.get table s\n\t\tNone => \"-\"\n\t\tSome n => show n", 1, "1 -"},
		"any second":       {"match map.get table s\n\t\tSome _ => \"+\"\n\t\t_ => \"-\"", 1, "+ -"},
		"any after None":   {"match map.get table s\n\t\tNone => \"-\"\n\t\t_ => \"+\"", 1, "+ -"},
		"as":               {"match map.get table s\n\t\tSome (n as m) => show (n + m)\n\t\tNone => \"-\"", 1, "2 -"},
		"or_else":          {"show (option.or_else 7 (map.get table s))", 1, "1 7"},
		"a pipeline":       {"show (map.get table s |> option.or_else 7)", 1, "1 7"},
		"a computed rest":  {"show (option.or_else (str.length s + 6) (map.get table s))", 1, "1 8"},
		"nested":           {"show (option.or_else (option.or_else 7 (map.get table \"b\")) (map.get table s))", 2, "1 2"},
		"within a match":   {"match map.get table s\n\t\tSome n => show (option.or_else n (map.get table \"b\") + n)\n\t\tNone => \"-\"", 2, "3 -"},
		"a refutable Some": {"match map.get table s\n\t\tSome 1 => \"one\"\n\t\tSome _ => \"+\"\n\t\tNone => \"-\"", 0, "one -"},
		"an Option kept":   {"let found = map.get table s\n\tmatch found\n\t\tSome n => show n\n\t\tNone => \"-\"", 0, "1 -"},
	} {
		source := head
		if strings.Contains(c.body, "option.") {
			source = "use option\n" + source
		}

		source += "f : Str -> Str\nf s =\n\t" + c.body + "\npub main : Str -> Str\nmain s = `{f s} {f (s .. s)}`\n"

		compiled, err := CompileL3(stages, files({"a.l3": source}), "a.l3")
		if err != nil {
			t.Error(name, err)

			continue
		}

		var count func(n *Node) int

		count = func(n *Node) (found int) {
			if n.Op == OpLookup {
				found = 1
			}

			for _, k := range n.Kids {
				found += count(k)
			}

			return found
		}

		var found int

		for _, d := range compiled.Program.Defs {
			found += count(d.Body)
		}

		// map.get and map.has are two.
		if found-2 != c.lookups {
			t.Errorf("%s: %d lookups, not %d", name, found-2, c.lookups)
		}

		o, err := compiled.Main([]byte("a"))
		if err != nil || o.Status != "value" || pipeText(o.Value) != c.want {
			t.Errorf("%s: %v %s %s %q, not %q", name, err, o.Status, o.Message, pipeText(o.Value), c.want)
		}
	}
}
