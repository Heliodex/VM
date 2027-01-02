package fast

import (
	"math/big"
	"slices"
	"sync/atomic"
	"unicode/utf8"

	"proto11/fast/machine"
)

// bigOf is an integer as a *big.Int of its own, which the caller may change.
func bigOf(v machine.Value) *big.Int {
	switch x := v.(type) {
	case *big.Int:
		return (&big.Int{}).Set(x)
	case machine.Small:
		return big.NewInt(int64(x))
	}

	shapef("%T is no integer", v)

	return nil
}

// weight is the number of parts of a value of t, a character included. A list counts its end, as nil and a product of nothing count one.
func (p *property) weight(v machine.Value, t *genType) (n int) {
	sum := func(values []machine.Value, types []*genType) (n int) {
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
		return 2 + utf8.RuneCountInString(textOf(v))
	case "list":
		n = 1

		for _, item := range listOf(v) {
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

	if p.def(t).record {
		return sum(values, c.fields)
	}

	return 1 + sum(values, c.fields)
}

// within are the values of type want inside v, which is of type t.
func (p *property) within(v machine.Value, t *genType, want string, out []machine.Value) []machine.Value {
	switch t.name {
	case "Bool", "Int", "Map", "Natural", "NonZero", "Positive", "Str", "~":
		return out
	}

	var (
		parts []machine.Value
		types []*genType
	)

	switch t.name {
	case "list":
		parts = listOf(v)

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

// Making a failure simpler.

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

// signOf is the sign of an integer: -1, 0 or 1.
func signOf(v machine.Value) int {
	return bigOf(v).Sign()
}

// smallerInts are integers simpler than n: nearer to 0, or the same distance and positive.
func smallerInts(v machine.Value) (out []machine.Value) {
	if signOf(v) == 0 {
		return nil
	}

	n := bigOf(v)

	out = append(out, machine.Small(0))

	if n.Sign() < 0 {
		out = append(out, machine.Integer((&big.Int{}).Neg(n)))
	}

	// n less half of itself, a quarter and so on, down to one step.
	for d := (&big.Int{}).Quo(n, big.NewInt(2)); d.Sign() != 0; d.Quo(d, big.NewInt(2)) {
		out = append(out, machine.Integer((&big.Int{}).Sub(n, d)))
	}

	return out
}

// smallerSigned are the values of a type without 0 that are simpler than v: 1 first, and then those of the integers that the type has.
func smallerSigned(v machine.Value, name string) (out []machine.Value) {
	if n := bigOf(v); n.CmpAbs(big.NewInt(1)) > 0 {
		out = append(out, machine.Small(1))
	}

	for _, w := range smallerInts(v) {
		if signOf(w) != 0 && w != machine.Small(1) && (name == "NonZero" || signOf(w) > 0) {
			out = append(out, w)
		}
	}

	// -1 is as near to 0 as 1, which is simpler.
	if v == machine.Small(-1) && len(out) == 0 {
		out = append(out, machine.Small(1))
	}

	return out
}

// shrink gives values simpler than v, the simplest first.
func (p *property) shrink(v machine.Value, t *genType) (out []machine.Value) {
	switch t.name {
	case "~":
		return nil
	case "Int":
		return smallerInts(v)
	case "Natural":
		// What is below 0 is not tried: it is not a value of the type.
		return slices.DeleteFunc(smallerInts(v), func(w machine.Value) bool {
			return signOf(w) < 0
		})
	case "NonZero", "Positive":
		return smallerSigned(v, t.name)
	case "Bool":
		if v == machine.Small(1) {
			return {machine.Small(0)}
		}

		return nil
	case "Str":
		items := []rune(textOf(v))

		for _, s := range shorter(items) {
			out = append(out, machine.Bytes(s))
		}

		for i, c := range items {
			if c != 'a' {
				out = append(out, machine.Bytes(replaced(items, i, 'a')))
			}
		}

		return out
	case "list":
		items := listOf(v)

		for _, s := range shorter(items) {
			out = append(out, machine.ListOf(s...))
		}

		for i, item := range items {
			for _, s := range p.shrink(item, t.args[0]) {
				out = append(out, machine.ListOf(replaced(items, i, s)...))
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
				if _, taken := v.(*machine.Map).Get(s); !taken {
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

	if !p.def(t).record {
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

			vals := make([]machine.Value, len(other.fields))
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
func (p *property) minimize(args []machine.Value, out machine.Outcome, late *atomic.Bool, run func([]machine.Value) machine.Outcome) (_ []machine.Value, _ machine.Outcome, cut bool) {
	var runs int

	spent := func() bool {
		cut = cut || late.Load()

		return cut || runs >= maxShrinks
	}
	try := func(next []machine.Value) bool {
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
