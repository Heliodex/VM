package fast

import (
	"fmt"
	"math/big"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

// Properties (../l3/SPEC.md section 7). The checker gives, with each property, the types of its variables and the definitions of the types they reach. Values are made up, shrunk and written here, as values of the machine, by those types.
type (
	// genType is a type to make values of: "Int", "NonZero", "Natural", "Positive", "Str", "Bool", "~", "list", "tup", "Map", or the key of a definition, applied to types. A name that starts with ' is a parameter of a definition.
	genType struct {
		name string
		args []*genType
		// size is the number of names in it, up to maxTypeSize+1.
		size int
		text string
	}

	genCtor struct {
		name   string
		fields []*genType
		names  []string // of a record's fields
	}

	genDef struct {
		params []string
		record bool
		ctors  []genCtor
	}

	// property is what a test with variables makes its values from.
	property struct {
		vars  []string
		types []*genType
		defs  map[string]*genDef
		// depths is, for each type by its text, the depth of its simplest value, or -1 for none within maxDepth.
		depths map[string]int
		// inhabited is what can has found: "depth type".
		inhabited map[string]bool
	}

	generator struct {
		p   *property
		rng *rand.Rand
		// budget is how many more parts a value may have before only the simplest ones are made.
		budget int
		// seen is values made before, by their type's text, to be used again.
		seen map[string][]seenValue
	}

	seenValue struct {
		v    Value
		size int
	}
)

const (
	propertyRuns = 100
	// maxDepth is the deepest a simplest value may be, and maxTypeSize the largest type looked into: a type that needs more has no value that can be made.
	maxDepth    = 64
	maxTypeSize = 200
	maxSearch   = 100_000
	// A failure is shrunk by at most maxShrinks runs, and only while there is time.
	maxShrinks = 2_000
	// maxSeen is the most values of a type kept for using again.
	maxSeen = 16
)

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

func (g *generator) int() Value {
	switch g.rng.IntN(20) {
	case 0, 1, 2, 3:
		return Small(0)
	case 4, 5, 6:
		return Small(-1)
	case 7, 8:
		return Small(1)
	case 9, 10, 11, 12, 13:
		return Small(g.rng.IntN(21) - 10)
	case 14, 15:
		return Small(g.rng.IntN(2_001) - 1_000)
	case 16:
		return Small(genRunes[g.rng.IntN(len(genRunes))])
	case 17:
		edges := []int64{1<<31 - 1, -1 << 31, 1 << 32, 1<<63 - 1, -1 << 63}

		return Small(edges[g.rng.IntN(len(edges))])
	}

	// Past an int64.
	n := big.NewInt(1)

	n.Lsh(n, uint(63+g.rng.IntN(70)))
	n.Add(n, big.NewInt(g.rng.Int64N(1_000)))

	if g.rng.IntN(2) == 0 {
		n.Neg(n)
	}

	return norm(n)
}

func (g *generator) length() int {
	if g.budget <= 0 || g.rng.IntN(5) == 0 {
		return 0
	}

	return 1 + g.rng.IntN(min(g.budget, 8))
}

func listOf(items []Value) Value {
	v := NIL

	for _, item := range slices.Backward(items) {
		v = &Cell{
			Head: item,
			Tail: v,
		}
	}

	return v
}

func mapParts(v Value) (keys, vals []Value) {
	v.(*Map).Each(func(k, val Value) bool {
		keys = append(keys, k)
		vals = append(vals, val)

		return true
	})

	return keys, vals
}

func newGenType(name string, args ...*genType) *genType {
	t := &genType{
		name: name,
		args: args,
		size: 1,
	}

	for _, a := range args {
		t.size = min(t.size+a.size, maxTypeSize+1)
	}

	if t.size <= maxTypeSize {
		parts := []string{name}

		for _, a := range args {
			parts = append(parts, a.text)
		}

		t.text = "(" + strings.Join(parts, " ") + ")"
	}

	return t
}

// build is the value of constructor i of t. A record is its fields alone.
func (p *property) build(t *genType, i int, parts []Value) Value {
	if p.defs[t.name].record {
		return record(parts...)
	}

	return ctor(i, parts...)
}

// readGenType reads the checker's type T: TV (tag 0) of a number, or TC (tag 1) of a name and arguments. What is more than maxTypeSize names down is not read: no value can be made of a type that large, which this gives as its size.
func readGenType(v Value) *genType {
	var read func(v Value, depth int) *genType

	read = func(v Value, depth int) *genType {
		if depth > maxTypeSize {
			return {
				name: "?",
				size: maxTypeSize + 1,
			}
		}

		pair := valuesOf(v, 2)

		var args []*genType

		for _, a := range listItems(pair[1]) {
			args = append(args, read(a, depth+1))
		}

		return newGenType(pipeText(pair[0]), args...)
	}

	return read(v, 0)
}

// replaced is items with item i changed.
func replaced[T any](items []T, i int, v T) []T {
	out := slices.Clone(items)
	out[i] = v

	return out
}

// shorter are lists with a run of the items left out, the longest runs first.
func shorter[T any](items []T) (out [][]T) {
	for n := len(items); n > 0; n /= 2 {
		for i := 0; i+n <= len(items); i += n {
			out = append(out, slices.Concat(items[:i], items[i+n:]))
		}
	}

	return out
}

// signed is a value of a sign type made of an integer: its size, or the integer itself where only 0 is not wanted.
func signed(v Value, name string) Value {
	if name != "NonZero" && sign(v) < 0 {
		n := toBig(v)
		v = norm(n.Neg(n))
	}

	if name != "Natural" && sign(v) == 0 {
		return Small(1)
	}

	return v
}

// smallerInts are integers simpler than n: nearer to 0, or the same distance and positive.
func smallerInts(v Value) (out []Value) {
	if sign(v) == 0 {
		return nil
	}

	n := toBig(v)

	out = append(out, Small(0))

	if n.Sign() < 0 {
		out = append(out, norm((&big.Int{}).Neg(n)))
	}

	// n less half of itself, a quarter and so on, down to one step.
	for d := (&big.Int{}).Quo(n, big.NewInt(2)); d.Sign() != 0; d.Quo(d, big.NewInt(2)) {
		out = append(out, norm((&big.Int{}).Sub(n, d)))
	}

	return out
}

// smallerSigned are the values of a type without 0 that are simpler than v: 1 first, and then those of the integers that the type has.
func smallerSigned(v Value, name string) (out []Value) {
	if n := toBig(v); n.CmpAbs(big.NewInt(1)) > 0 {
		out = append(out, Small(1))
	}

	for _, w := range smallerInts(v) {
		if sign(w) != 0 && w != Small(1) && (name == "NonZero" || sign(w) > 0) {
			out = append(out, w)
		}
	}

	// -1 is as near to 0 as 1, which is simpler.
	if v == Small(-1) && len(out) == 0 {
		out = append(out, Small(1))
	}

	return out
}

func mapValue(keys, vals []Value) Value {
	var m *Map

	for i, k := range keys {
		m = m.Put(k, vals[i])
	}

	return m
}

func substitute(t *genType, vars map[string]*genType) *genType {
	if u, ok := vars[t.name]; ok {
		return u
	}

	if len(t.args) == 0 {
		return t
	}

	args := make([]*genType, len(t.args))

	for i, a := range t.args {
		args[i] = substitute(a, vars)
	}

	return newGenType(t.name, args...)
}

// ctors are the constructors of a type that has a definition, with its arguments in place of its parameters.
func (p *property) ctors(t *genType) []genCtor {
	def := p.defs[t.name]
	vars := map[string]*genType{}

	for i, param := range def.params {
		vars[param] = t.args[i]
	}

	out := make([]genCtor, len(def.ctors))

	for i, c := range def.ctors {
		out[i] = {
			name:   c.name,
			names:  c.names,
			fields: make([]*genType, len(c.fields)),
		}

		for j, f := range c.fields {
			out[i].fields[j] = substitute(f, vars)
		}
	}

	return out
}

// can is whether the type has a value no deeper than depth. A constructor is one level; an empty list or map is none.
func (p *property) can(t *genType, depth int) bool {
	switch t.name {
	case "Bool", "Int", "Map", "Natural", "NonZero", "Positive", "Str", "list", "~":
		return true
	}

	if t.size > maxTypeSize {
		return false
	}

	key := strconv.Itoa(depth) + " " + t.text

	if known, ok := p.inhabited[key]; ok {
		return known
	}

	if len(p.inhabited) >= maxSearch {
		return false
	}

	// A tuple of itself cannot happen, but while it is being found out it has no value.
	p.inhabited[key] = false

	var found bool

	if t.name == "tup" {
		found = p.all(t.args, depth)
	} else if depth > 0 {
		for _, c := range p.ctors(t) {
			if p.all(c.fields, depth-1) {
				found = true
				break
			}
		}
	}

	p.inhabited[key] = found

	return found
}

func (p *property) all(types []*genType, depth int) bool {
	for _, t := range types {
		if !p.can(t, depth) {
			return false
		}
	}

	return true
}

// depth is the depth of the type's simplest value, or -1.
func (p *property) depth(t *genType) int {
	if d, ok := p.depths[t.text]; ok && t.text != "" {
		return d
	}

	found := -1

	for d := range maxDepth + 1 {
		if p.can(t, d) {
			found = d
			break
		}
	}

	p.depths[t.text] = found

	return found
}

// check gives why the property's values cannot be made, or nil.
func (p *property) check() error {
	for i, t := range p.types {
		if p.depth(t) < 0 {
			return fmt.Errorf("no value of the type of %s can be made: every way to build one needs another first", p.vars[i])
		}
	}

	return nil
}

// simplest is the simplest value of a type, which has one.
func (p *property) simplest(t *genType) Value {
	switch t.name {
	case "Bool", "Int", "Natural":
		return Small(0)
	case "NonZero", "Positive":
		return Small(1)
	case "Str":
		return Bytes("")
	case "list", "~":
		return NIL
	case "Map":
		return mapValue(nil, nil)
	case "tup":
		parts := make([]Value, len(t.args))

		for i, a := range t.args {
			parts[i] = p.simplest(a)
		}

		return record(parts...)
	}

	d := p.depth(t)

	for i, c := range p.ctors(t) {
		if p.all(c.fields, d-1) {
			parts := make([]Value, len(c.fields))

			for j, f := range c.fields {
				parts[j] = p.simplest(f)
			}

			return p.build(t, i, parts)
		}
	}

	panic("fast: a type with no value")
}

// value makes a value of t no deeper than depth, which t must have one within, and counts its parts.
func (g *generator) value(t *genType, depth int) (Value, int) {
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
			v:    v,
			size: size,
		})
	} else {
		old[g.rng.IntN(maxSeen)] = {
			v:    v,
			size: size,
		}
	}

	return v, size
}

// parts is value for a part of a tuple or a constructor: with no depth left it takes the type's simplest.
func (g *generator) parts(types []*genType, depth int) ([]Value, int) {
	out := make([]Value, len(types))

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

func (g *generator) fresh(t *genType, depth int) (Value, int) {
	switch t.name {
	case "Int":
		return g.int(), 1
	case "Natural", "NonZero", "Positive":
		return signed(g.int(), t.name), 1
	case "~":
		return NIL, 1
	case "Bool":
		return Small(g.rng.IntN(2)), 1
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

		return Bytes(runes), 1 + n/2
	case "list":
		// A list of a type that has no value here is empty.
		if !g.p.can(t.args[0], depth) {
			return NIL, 1
		}

		var items []Value

		total := 1

		for range g.length() {
			if g.budget <= 0 {
				break
			}

			v, size := g.value(t.args[0], depth)
			items = append(items, v)
			total += size
		}

		return listOf(items), total
	case "Map":
		if !g.p.can(t.args[0], depth) || !g.p.can(t.args[1], depth) {
			return mapValue(nil, nil), 1
		}

		var keys, vals []Value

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

// readProperty reads the checker's Prop: variables and definitions. It gives nil for a plain test.
func readProperty(v Value) *property {
	top := fieldsOf(v, 2)
	if top[0] == NIL {
		return nil
	}

	p := &property{
		defs:      {},
		depths:    {},
		inhabited: {},
	}

	for _, item := range listItems(top[0]) {
		pair := fieldsOf(item, 2)
		p.vars = append(p.vars, pipeText(pair[0]))
		p.types = append(p.types, readGenType(pair[1]))
	}

	for _, item := range listItems(top[1]) {
		// core.l3's PDef: key, parameters, whether it is a record, constructors.
		d := fieldsOf(item, 4)
		def := &genDef{
			record: d[2] == Small(1),
		}

		for _, param := range listItems(d[1]) {
			def.params = append(def.params, "'"+pipeText(param))
		}

		for _, c := range listItems(d[3]) {
			parts := fieldsOf(c, 3)
			ctor := genCtor{
				name: pipeText(parts[0]),
			}

			for _, t := range listItems(parts[1]) {
				ctor.fields = append(ctor.fields, readGenType(t))
			}

			for _, n := range listItems(parts[2]) {
				ctor.names = append(ctor.names, pipeText(n))
			}

			def.ctors = append(def.ctors, ctor)
		}

		p.defs[pipeText(d[0])] = def
	}

	return p
}

// open gives a value of a type with a definition as its constructor and values.
func (p *property) open(v Value, t *genType) (int, genCtor, []Value) {
	ctors := p.ctors(t)

	if p.defs[t.name].record {
		return 0, ctors[0], fieldsOf(v, len(ctors[0].fields))
	}

	tag, _ := tagOf(v)

	return tag, ctors[tag], valuesOf(v, len(ctors[tag].fields))
}

// within are the values of type want inside v, which is of type t.
func (p *property) within(v Value, t *genType, want string, out []Value) []Value {
	switch t.name {
	case "Bool", "Int", "Map", "Natural", "NonZero", "Positive", "Str", "~":
		return out
	}

	var (
		parts []Value
		types []*genType
	)

	switch t.name {
	case "list":
		parts = listItems(v)

		for range parts {
			types = append(types, t.args[0])
		}
	case "tup":
		parts, types = fieldsOf(v, len(t.args)), t.args
	default:
		_, c, vals := p.open(v, t)
		parts, types = vals, c.fields
	}

	for i, part := range parts {
		if types[i].text == want {
			out = append(out, part)
		} else if len(out) == 0 {
			out = p.within(part, types[i], want, out)
		}
	}

	return out
}

// write writes a value as L3 would. atom asks for brackets round what could not be an argument as it is.
func (p *property) write(v Value, t *genType, atom bool) string {
	wrap := func(s string) string {
		if atom {
			return "(" + s + ")"
		}

		return s
	}
	each := func(items []Value, types func(int) *genType) string {
		out := make([]string, len(items))

		for i, item := range items {
			out[i] = p.write(item, types(i), false)
		}

		return strings.Join(out, ", ")
	}

	switch t.name {
	case "Int", "Natural", "NonZero", "Positive":
		if n, ok := v.(Small); ok {
			return strconv.FormatInt(int64(n), 10)
		}

		return toBig(v).String()
	case "~":
		return "~"
	case "Bool":
		if v == Small(1) {
			return "True"
		}

		return "False"
	case "Str":
		s, _ := quoted(v)

		return s
	case "list":
		return "[" + each(listItems(v), func(int) *genType {
			return t.args[0]
		}) + "]"
	case "tup":
		return "(" + each(fieldsOf(v, len(t.args)), func(i int) *genType {
			return t.args[i]
		}) + ")"
	case "Map":
		// L3 writes no map, so this is only to be read.
		keys, vals := mapParts(v)
		out := make([]string, len(keys))

		for i := range keys {
			out[i] = p.write(keys[i], t.args[0], false) + ": " + p.write(vals[i], t.args[1], false)
		}

		return "{" + strings.Join(out, ", ") + "}"
	}

	_, c, parts := p.open(v, t)

	if p.defs[t.name].record {
		out := make([]string, len(parts))

		for i, part := range parts {
			out[i] = c.names[i] + " = " + p.write(part, c.fields[i], false)
		}

		return wrap(c.name + " { " + strings.Join(out, ", ") + " }")
	}

	if len(parts) == 0 {
		return c.name
	}

	out := []string{c.name}

	for i, part := range parts {
		out = append(out, p.write(part, c.fields[i], true))
	}

	return wrap(strings.Join(out, " "))
}

// weight is the number of parts of a value of t, a character included. A list counts its end, as nil and a product of nothing count one.
func (p *property) weight(v Value, t *genType) (n int) {
	sum := func(values []Value, types []*genType) (n int) {
		if len(values) == 0 {
			return 1
		}

		for i, v := range values {
			n += p.weight(v, types[i])
		}

		return n
	}

	switch t.name {
	case "Str":
		return 2 + utf8.RuneCountInString(pipeText(v))
	case "list":
		n = 1

		for _, item := range listItems(v) {
			n += p.weight(item, t.args[0])
		}

		return n
	case "Map":
		n = 1
		keys, vals := mapParts(v)

		for i := range keys {
			n += p.weight(keys[i], t.args[0]) + 1 + p.weight(vals[i], t.args[1])
		}

		return n
	case "tup":
		return sum(fieldsOf(v, len(t.args)), t.args)
	case "Bool", "Int", "Natural", "NonZero", "Positive", "~":
		return 1
	}

	_, c, values := p.open(v, t)

	if p.defs[t.name].record {
		return sum(values, c.fields)
	}

	return 1 + sum(values, c.fields)
}

// shrink gives values simpler than v, the simplest first.
func (p *property) shrink(v Value, t *genType) (out []Value) {
	switch t.name {
	case "~":
		return nil
	case "Int":
		return smallerInts(v)
	case "Natural":
		// What is below 0 is not tried: it is not a value of the type.
		return slices.DeleteFunc(smallerInts(v), func(w Value) bool {
			return sign(w) < 0
		})
	case "NonZero", "Positive":
		return smallerSigned(v, t.name)
	case "Bool":
		if v == Small(1) {
			return {Small(0)}
		}

		return nil
	case "Str":
		items := []rune(pipeText(v))

		for _, s := range shorter(items) {
			out = append(out, Bytes(s))
		}

		for i, c := range items {
			if c != 'a' {
				out = append(out, Bytes(replaced(items, i, 'a')))
			}
		}

		return out
	case "list":
		items := listItems(v)

		for _, s := range shorter(items) {
			out = append(out, listOf(s))
		}

		for i, item := range items {
			for _, s := range p.shrink(item, t.args[0]) {
				out = append(out, listOf(replaced(items, i, s)))
			}
		}

		return out
	case "Map":
		keys, vals := mapParts(v)
		if len(keys) > 1 {
			out = append(out, mapValue(nil, nil))
		}

		for i := range keys {
			out = append(out, mapValue(slices.Delete(slices.Clone(keys), i, i+1), slices.Delete(slices.Clone(vals), i, i+1)))
		}

		for i := range keys {
			for _, s := range p.shrink(vals[i], t.args[1]) {
				out = append(out, mapValue(keys, replaced(vals, i, s)))
			}

			// A key may only change to one that is not there, so that no entry is lost unseen.
			for _, s := range p.shrink(keys[i], t.args[0]) {
				if _, taken := v.(*Map).Get(s); !taken {
					out = append(out, mapValue(replaced(keys, i, s), vals))
				}
			}
		}

		return out
	case "tup":
		parts := fieldsOf(v, len(t.args))

		for i, part := range parts {
			for _, s := range p.shrink(part, t.args[i]) {
				out = append(out, record(replaced(parts, i, s)...))
			}
		}

		return out
	}

	tag, c, parts := p.open(v, t)

	if !p.defs[t.name].record {
		simplest := p.simplest(t)
		w := p.weight(v, t)
		first, _ := tagOf(simplest)

		if sw := p.weight(simplest, t); sw < w || sw == w && first < tag {
			out = append(out, simplest)
		}

		// A part of the same type stands in for the whole.
		out = append(out, p.within(v, t, t.text, nil)...)

		// An earlier constructor, with what values it can take over.
		for i, other := range p.ctors(t)[:tag] {
			if !p.all(other.fields, maxDepth) {
				continue
			}

			vals := make([]Value, len(other.fields))
			used := make([]bool, len(parts))

			for j, f := range other.fields {
				for k, part := range parts {
					if !used[k] && c.fields[k].text == f.text {
						vals[j], used[k] = part, true
						break
					}
				}

				if vals[j] == nil {
					vals[j] = p.simplest(f)
				}
			}

			if next := p.build(t, i, vals); p.weight(next, t) <= w {
				out = append(out, next)
			}
		}
	}

	for i, part := range parts {
		for _, s := range p.shrink(part, c.fields[i]) {
			out = append(out, p.build(t, tag, replaced(parts, i, s)))
		}
	}

	return out
}

// minimize replaces failing values by simpler ones that fail the same way, until none does, the bound on runs is met or the time is over. cut says that it was the time.
func (p *property) minimize(args []Value, out Outcome, late *atomic.Bool, run func([]Value) Outcome) (_ []Value, _ Outcome, cut bool) {
	var runs int

	spent := func() bool {
		cut = cut || late.Load()

		return cut || runs >= maxShrinks
	}
	try := func(next []Value) bool {
		o := run(next)
		runs++

		if Passed(o) || o.Status != out.Status {
			return false
		}

		args, out = next, o

		return true
	}
	step := func() bool {
		for i, t := range p.types {
			for _, s := range p.shrink(args[i], t) {
				if spent() {
					return false
				}

				if try(replaced(args, i, s)) {
					return true
				}
			}
		}

		// Variables that hold equal values may only fail while they stay equal.
		for i, t := range p.types {
			var equal []int

			for j := i + 1; j < len(p.types); j++ {
				if p.types[j].text == t.text && p.write(args[i], t, false) == p.write(args[j], t, false) {
					equal = append(equal, j)
				}
			}

			if len(equal) == 0 {
				continue
			}

			for _, s := range p.shrink(args[i], t) {
				if spent() {
					return false
				}

				next := replaced(args, i, s)

				for _, j := range equal {
					next[j] = s
				}

				if try(next) {
					return true
				}
			}
		}

		return false
	}

	for step() {
	}

	return args, out, cut || late.Load()
}

// run tries the property on values from a fixed seed, and gives a passing outcome, or that of the simplest failure found and its values as text. run gives the outcome of the property on some values, and late is set when the property's time is over. cut says that the time ended the shrinking, so that a simpler failure may be there.
func (p *property) run(late *atomic.Bool, run func([]Value) Outcome) (_ Outcome, _ string, cut bool) {
	g := &generator{
		p:    p,
		rng:  rand.New(rand.NewPCG(1, 2)),
		seen: {},
	}

	var out Outcome

	for n := range propertyRuns {
		g.budget = 2 + n/4
		args := make([]Value, len(p.types))

		for i, t := range p.types {
			args[i], _ = g.value(t, max(p.depth(t), 2+n/20))
		}

		if out = run(args); Passed(out) {
			continue
		}

		// A run that the clock stopped is not shrunk: there is no time for it.
		if out.Status != "timeout" {
			args, out, cut = p.minimize(args, out, late, run)
		}

		parts := make([]string, len(args))

		for i, a := range args {
			parts[i] = p.vars[i] + " = " + p.write(a, p.types[i], false)
		}

		return out, strings.Join(parts, ", "), cut
	}

	return out, "", false
}
