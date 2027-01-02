package fast

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync/atomic"

	"proto11/fast/machine"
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
		name string
		fields []*genType
		names []string // of a record's fields
	}

	genDef struct {
		params []string
		record bool
		ctors []genCtor
	}

	// property is what a test with variables makes its values from.
	property struct {
		vars []string
		types []*genType
		defs map[string]*genDef
		// depths is, for each type by its text, the depth of its simplest value, or -1 for none within maxDepth.
		depths map[string]int
		// inhabited is what can has found: "depth type".
		inhabited map[string]bool
	}

	generator struct {
		p *property
		rng *rand.Rand
		// budget is how many more parts a value may have before only the simplest ones are made.
		budget int
		// seen is values made before, by their type's text, to be used again.
		seen map[string][]seenValue
	}

	seenValue struct {
		v machine.Value
		size int
	}
)

const (
	propertyRuns = 100
	// maxDepth is the deepest a simplest value may be, and maxTypeSize the largest type looked into: a type that needs more has no value that can be made.
	maxDepth = 64
	maxTypeSize = 200
	maxSearch = 100_000
	// A failure is shrunk by at most maxShrinks runs, and only while there is time.
	maxShrinks = 2_000
	// maxSeen is the most values of a type kept for using again.
	maxSeen = 16
)

func mapParts(v machine.Value) (keys, vals []machine.Value) {
	v.(*machine.Map).Each(func(k, val machine.Value) bool {
		keys = append(keys, k)
		vals = append(vals, val)

		return true
	})

	return keys, vals
}

func mapValue(keys, vals []machine.Value) machine.Value {
	var m *machine.Map

	for i, k := range keys {
		m = m.Put(k, vals[i])
	}

	return m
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

// def is the definition of a type that has one, which takes as many arguments as the type has.
func (p *property) def(t *genType) *genDef {
	d := p.defs[t.name]
	if d == nil || len(t.args) != len(d.params) {
		shapef("there is no type %s of %d arguments", t.name, len(t.args))
	}

	return d
}

// build is the value of constructor i of t. A record is its fields alone.
func (p *property) build(t *genType, i int, parts []machine.Value) machine.Value {
	if p.def(t).record {
		return record(parts...)
	}

	return ctor(i, parts...)
}

// readGenType reads the checker's type T: Var (tag 0) of a number, or Named (tag 1) of a name and arguments. What is more than maxTypeSize names down is not read: no value can be made of a type that large, which this gives as its size.
func readGenType(v machine.Value) *genType {
	var read func(v machine.Value, depth int) *genType

	read = func(v machine.Value, depth int) *genType {
		if depth > maxTypeSize {
			return {
				name: "?",
				size: maxTypeSize + 1,
			}
		}

		pair := valuesOf(v, 2)

		var args []*genType

		for _, a := range listOf(pair[1]) {
			args = append(args, read(a, depth+1))
		}

		return newGenType(textOf(pair[0]), args...)
	}

	return read(v, 0)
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
	def := p.def(t)
	vars := map[string]*genType{}

	for i, param := range def.params {
		vars[param] = t.args[i]
	}

	out := make([]genCtor, len(def.ctors))

	for i, c := range def.ctors {
		out[i] = {
			name: c.name,
			names: c.names,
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

// open gives a value of a type with a definition as its constructor and values.
func (p *property) open(v machine.Value, t *genType) (int, genCtor, []machine.Value) {
	ctors := p.ctors(t)

	if p.def(t).record {
		return 0, ctors[0], fieldsOf(v, len(ctors[0].fields))
	}

	tag, _ := tagOf(v)

	return tag, ctors[tag], valuesOf(v, len(ctors[tag].fields))
}

// run tries the property on values from a fixed seed, and gives a passing outcome, or that of the simplest failure found and its values as text. run gives the outcome of the property on some values, and late is set when the property's time is over. cut says that the time ended the shrinking, so that a simpler failure may be there.
func (p *property) run(late *atomic.Bool, run func([]machine.Value) machine.Outcome) (_ machine.Outcome, _ string, cut bool) {
	g := &generator{
		p: p,
		rng: rand.New(rand.NewPCG(1, 2)),
		seen: {},
	}

	var out machine.Outcome

	for n := range propertyRuns {
		g.budget = 2 + n/4
		args := make([]machine.Value, len(p.types))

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

// readDefs reads the checker's definitions of types, by their keys.
func readDefs(v machine.Value) map[string]*genDef {
	defs := map[string]*genDef{}

	for _, item := range listOf(v) {
		// core.l3's PDef: key, parameters, whether it is a record, constructors.
		d := fieldsOf(item, 4)
		def := &genDef{
			record: d[2] == machine.Small(1),
		}

		for _, param := range listOf(d[1]) {
			def.params = append(def.params, "'"+textOf(param))
		}

		for _, c := range listOf(d[3]) {
			parts := fieldsOf(c, 3)
			ctor := genCtor{
				name: textOf(parts[0]),
			}

			for _, t := range listOf(parts[1]) {
				ctor.fields = append(ctor.fields, readGenType(t))
			}

			for _, n := range listOf(parts[2]) {
				ctor.names = append(ctor.names, textOf(n))
			}

			def.ctors = append(def.ctors, ctor)
		}

		// A record has one constructor, with a name for each field.
		if def.record && (len(def.ctors) != 1 || len(def.ctors[0].names) != len(def.ctors[0].fields)) {
			shapef("a record type has %d constructors", len(def.ctors))
		}

		defs[textOf(d[0])] = def
	}

	return defs
}

// readProperty reads the checker's Prop: variables and the definitions they reach. It gives nil for a plain test.
func readProperty(top []machine.Value) *property {
	if top[0] == machine.Nil {
		return nil
	}

	p := &property{
		defs: readDefs(top[1]),
		depths: {},
		inhabited: {},
	}

	for _, item := range listOf(top[0]) {
		pair := fieldsOf(item, 2)
		p.vars = append(p.vars, textOf(pair[0]))
		p.types = append(p.types, readGenType(pair[1]))
	}

	return p
}
