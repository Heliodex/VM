package fast

import (
	"math/big"

	"proto11/fast/machine"
)

// Making up the values of a property's variables.

// The characters of a Str: plain ones first, then some that are awkward.
var genRunes = []rune{
	'a',
	'b',
	'c',
	'A',
	'z',
	'0',
	'1',
	'9',
	' ',
	',',
	'-',
	'.',
	'\'',
	'"',
	'\\',
	'\n',
	'\t',
	'\r',
	0,
	'é',
	'É',
	'λ',
	'中',
	'’',
	'\u2028',
	'\uffff',
	'😀',
	'\U0010ffff',
}

func (g *generator) int() machine.Value {
	switch g.rng.IntN(20) {
	case 0, 1, 2, 3:
		return machine.Small(0)
	case 4, 5, 6:
		return machine.Small(-1)
	case 7, 8:
		return machine.Small(1)
	case 9, 10, 11, 12, 13:
		return machine.Small(g.rng.IntN(21) - 10)
	case 14, 15:
		return machine.Small(g.rng.IntN(2_001) - 1_000)
	case 16:
		return machine.Small(genRunes[g.rng.IntN(len(genRunes))])
	case 17:
		edges := []int64{1<<31 - 1, -1 << 31, 1 << 32, 1<<63 - 1, -1 << 63}

		return machine.Small(edges[g.rng.IntN(len(edges))])
	}

	// Past an int64.
	n := big.NewInt(1)

	n.Lsh(n, uint(63+g.rng.IntN(70)))
	n.Add(n, big.NewInt(g.rng.Int64N(1_000)))

	if g.rng.IntN(2) == 0 {
		n.Neg(n)
	}

	return machine.Integer(n)
}

func (g *generator) length() int {
	if g.budget <= 0 || g.rng.IntN(5) == 0 {
		return 0
	}

	return 1 + g.rng.IntN(min(g.budget, 8))
}

// signed is a value of a sign type made of an integer: its size, or the integer itself where only 0 is not wanted.
func signed(v machine.Value, name string) machine.Value {
	if name != "NonZero" && signOf(v) < 0 {
		n := bigOf(v)
		v = machine.Integer(n.Neg(n))
	}

	if name != "Natural" && signOf(v) == 0 {
		return machine.Small(1)
	}

	return v
}

// simplest is the simplest value of a type, which has one.
func (p *property) simplest(t *genType) machine.Value {
	switch t.name {
	case "Bool", "Int", "Natural":
		return machine.Small(0)
	case "NonZero", "Positive":
		return machine.Small(1)
	case "Str":
		return machine.Bytes("")
	case "list", "~":
		return machine.Nil
	case "Map":
		return mapValue(nil, nil)
	case "tup":
		parts := make([]machine.Value, len(t.args))

		for i, a := range t.args {
			parts[i] = p.simplest(a)
		}

		return record(parts...)
	}

	d := p.depth(t)

	for i, c := range p.ctors(t) {
		if p.all(c.fields, d-1) {
			parts := make([]machine.Value, len(c.fields))

			for j, f := range c.fields {
				parts[j] = p.simplest(f)
			}

			return p.build(t, i, parts)
		}
	}

	panic("fast: a type with no value")
}

// value makes a value of t no deeper than depth, which t must have one within, and counts its parts.
func (g *generator) value(t *genType, depth int) (machine.Value, int) {
	// A value made before, so that equal values meet.
	if old := g.seen[t.text]; t.text != "" && len(old) > 0 && g.rng.IntN(6) == 0 {
		if s := old[g.rng.IntN(len(old))]; s.size <= max(g.budget, 1) {
			g.budget -= s.size

			return s.v, s.size
		}
	}

	g.budget--
	v, size := g.fresh(t, depth)

	if old := g.seen[t.text]; t.text == "" {
	} else if len(old) < maxSeen {
		g.seen[t.text] = append(old, {
			v: v,
			size: size,
		})
	} else {
		old[g.rng.IntN(maxSeen)] = {
			v: v,
			size: size,
		}
	}

	return v, size
}

// parts is value for a part of a tuple or a constructor: with no depth left it takes the type's simplest.
func (g *generator) parts(types []*genType, depth int) ([]machine.Value, int) {
	out := make([]machine.Value, len(types))

	var total int

	for i, t := range types {
		var size int

		if g.budget <= 0 {
			out[i] = g.p.simplest(t)
			size = 1
		} else {
			out[i], size = g.value(t, depth)
		}

		total += size
	}

	return out, total
}

func (g *generator) fresh(t *genType, depth int) (machine.Value, int) {
	switch t.name {
	case "Int":
		return g.int(), 1
	case "Natural", "NonZero", "Positive":
		return signed(g.int(), t.name), 1
	case "~":
		return machine.Nil, 1
	case "Bool":
		return machine.Small(g.rng.IntN(2)), 1
	case "Str":
		n := g.length()
		runes := make([]rune, n)

		for i := range runes {
			if i > 0 && g.rng.IntN(4) == 0 {
				runes[i] = runes[g.rng.IntN(i)]
			} else {
				runes[i] = genRunes[g.rng.IntN(len(genRunes))]
			}
		}

		g.budget -= n / 2

		return machine.Bytes(runes), 1 + n/2
	case "list":
		// A list of a type that has no value here is empty.
		if !g.p.can(t.args[0], depth) {
			return machine.Nil, 1
		}

		var items []machine.Value

		total := 1

		for range g.length() {
			if g.budget <= 0 {
				break
			}

			v, size := g.value(t.args[0], depth)
			items = append(items, v)
			total += size
		}

		return machine.ListOf(items...), total
	case "Map":
		if !g.p.can(t.args[0], depth) || !g.p.can(t.args[1], depth) {
			return mapValue(nil, nil), 1
		}

		var keys, vals []machine.Value

		total := 1

		for range g.length() {
			if g.budget <= 0 {
				break
			}

			k, a := g.value(t.args[0], depth)
			v, b := g.value(t.args[1], depth)

			keys, vals = append(keys, k), append(vals, v)
			total += a + b
		}

		return mapValue(keys, vals), total
	case "tup":
		parts, total := g.parts(t.args, depth)

		return record(parts...), total + 1
	}

	ctors := g.p.ctors(t)

	var possible []int

	for i, c := range ctors {
		if depth > 0 && g.p.all(c.fields, depth-1) {
			possible = append(possible, i)
		}
	}

	// The depth of the simplest value is within depth, so there is one.
	if g.budget <= 0 || len(possible) == 0 {
		return g.p.simplest(t), 1
	}

	i := possible[g.rng.IntN(len(possible))]
	parts, total := g.parts(ctors[i].fields, depth-1)

	return g.p.build(t, i, parts), total + 1
}
