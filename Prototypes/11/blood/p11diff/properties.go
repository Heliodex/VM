package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Properties that fail, over every kind of type there is, so that the values tried, how they are shrunk and how they are written are compared. Each is a variables line, then @, then the body, whose lines are parted by ~.
const properties = `n : Int@n < 100
n : Int@n > -100
n : Int@n * n < 1000000000000000000000000
n : Int@n < 9223372036854775807
n : Natural@n < 100
n : NonZero@n > 0
n : NonZero@n < 1
n : Positive@n < 7
b : Bool@b
s : Str@str.length s < 3
s : Str@s == ""
s : Str@str.length s < 2 or str.length s > 300
xs : [Int]@list.length xs < 3
xs : [Int]@list.reverse xs == xs
xs : [Int]@list.sum xs < 10
xs : [Int]@list.sort xs == xs
x : Int, y : Int@x == y
x : Int, y : Int@x != y
x : Int, y : Int@x < y or x > y
x : [Str], y : [Str]@x ++ y == y ++ x
s : Shape@s == Shape.Dot
s : Shape, t : Shape@s == t
t : Tree Int@t == Tree.Leaf
t : Tree Str@match t~	Tree.Node _ s _ => s == ""~	_ => True
p : P@p.left == p.right
p : P@p.left < 5 or p.right > 0
b : Box Str@b.item == ""
bb : Box (Box [Bool])@list.length bb.item.item < 1
t : (Int, Str, Bool)@t == (0, "", False)
w : W@w == W.A 0 ""
w : W, v : W@w == v
ws : [W]@list.length ws < 2
r : Result Int Str, q : Result ~ [Positive]@r == Ok 0 and q == Ok ~
o : Option (Option Int)@o == None
m : Map Str Int@list.length (map.entries m) < 2
m : Map Int [Int]@list.length (map.entries m) < 1
m : Map (Int, Str) Bool@map.entries m == []
u : ~, n : Int@u == ~ and n < 3
a : Str, b : Str@str.join a [b] ++ a == a ++ b
ss : [Shape]@list.length ss < 2
n : Int@n == 0 or n == 1 or n == -1 or n > 10
xs : [Int], n : Int@list.contains n xs
xs : [[Int]]@list.sum (list.map list.length xs) < 3
xs : [Int]@let n = list.length xs~n * 2 == n + n and n < 4 and n >= 0
s : Str, n : Int@s != "a" or n < 5 and n > -1
s : Str@s < "b" < "c"
s : Str@str.length s < 150 and s != "aa"
xs : [Str]@list.length xs < 40 and xs != ["", ""]`

var propertyTypes = []string{
	"type Shape =\n\t| Dot\n\t| Line Int\n\t| Group [Shape]\n\t| Pair Shape Shape\n",
	"type Tree a =\n\t| Leaf\n\t| Node (Tree a) a (Tree a)\n",
	"type P = {\n\tleft : Int,\n\tright : Int,\n}\n",
	"type Box a = {\n\titem : a,\n}\n",
	"type W =\n\t| A Int Str\n\t| B Bool (Int, Str)\n\t| C [Natural]\n\t| D NonZero Positive\n",
}

// propertyCases are a file for each property, which declares only what it uses, as the checker demands.
func propertyCases(scratch string) (out []run) {
	dir := filepath.Join(scratch, "properties")
	used := func(name, text string) bool {
		return regexp.MustCompile(`\b` + name + `\b`).MatchString(text)
	}

	for i, line := range strings.Split(properties, "\n") {
		vars, body, _ := strings.Cut(line, "@")

		var text string

		for _, module := range []string{"list", "str", "map"} {
			if strings.Contains(line, module+".") {
				text += "use " + module + "\n"
			}
		}

		if text != "" {
			text += "\n"
		}

		var decls []string

		said := line

		for range 2 {
			for _, decl := range propertyTypes {
				if !slices.Contains(decls, decl) && used(strings.Fields(decl)[1], said) {
					decls = append(decls, decl)
					said += decl
				}
			}
		}

		for _, decl := range decls {
			text += decl + "\n"
		}

		text += "test for " + vars + "\n\t" + strings.ReplaceAll(body, "~\t", "\n\t\t")
		// A ~ that parts lines is one between words of the body, not the type of one value.
		if strings.HasPrefix(body, "let ") {
			text = strings.ReplaceAll(text, "~", "\n\t")
		}

		name := fmt.Sprintf("p%d.l3", i)

		write(dir, name, text+"\n")
		out = append(out, run{name: "property " + line, dir: dir, args: []string{name}, cached: true})
	}

	return out
}
