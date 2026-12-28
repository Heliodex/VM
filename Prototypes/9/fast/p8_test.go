package fast

// Prototype 8's cases, run on this machine. Each law of a case becomes a definition, `arg 0` becomes `global` of its own definition, and the other slots move down by one. The results, the messages and the steps must be Prototype 8's without jets.

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"os"
	p8 "proto8fast"
	"strconv"
	"strings"
	"testing"
)

type lifter struct {
	defs []*Def
	seen map[[32]byte]*Def
	// built is set when a literal held a function, which a table can only build with forms, at a cost in steps.
	built bool
}

func hasFunction(v p8.Value) bool {
	switch x := v.(type) {
	case *p8.App, *p8.Law:
		return true
	case *p8.Cell:
		return hasFunction(x.Head) || hasFunction(x.Tail)
	case *p8.Con:
		return hasFunction(x.Payload)
	}

	return false
}

func (l *lifter) law(t *testing.T, law *p8.Law) *Def {
	h, err := p8.LawHash(law)
	if err != nil {
		t.Fatal(err)
	}

	if d, ok := l.seen[h]; ok {
		return d
	}

	d := NewDef(len(l.defs), law.Arity, nil)
	l.defs = append(l.defs, d)
	l.seen[h] = d
	d.Body = l.node(t, law.Body, d)

	return d
}

// node converts a form of the law that is self. self is nil for a body run on its own, whose slot 0 is nil.
func (l *lifter) node(t *testing.T, n *p8.Node, self *Def) *Node {
	switch n.Op {
	case p8.OpLit:
		return l.literal(t, n.Lit)
	case p8.OpArg:
		if n.Index != 0 {
			return {
				Op: OpArg,
				Index: n.Index - 1,
			}
		}

		if self == nil {
			return {
				Op: OpLit,
				Lit: NIL,
			}
		}

		return {
			Op: OpGlobal,
			Def: self,
		}
	}

	ops := map[p8.Op]Op{p8.OpCall: OpCall, p8.OpCon: OpCon, p8.OpIf: OpIf, p8.OpLet: OpLet, p8.OpPrim: OpPrim}
	out := &Node{
		Op: ops[n.Op],
		Tag: n.Tag,
	}

	for _, k := range n.Kids {
		out.Kids = append(out.Kids, l.node(t, k, self))
	}

	return out
}

// literal is the form that gives v: a `lit` for data, and for a value that holds a function the forms that build it.
func (l *lifter) literal(t *testing.T, v p8.Value) *Node {
	if !hasFunction(v) {
		return {
			Op: OpLit,
			Lit: l.value(t, v),
		}
	}

	switch x := v.(type) {
	case *p8.App:
		l.built = true
		kids := []*Node{l.literal(t, x.Law)}

		for _, a := range x.Args {
			kids = append(kids, l.literal(t, a))
		}

		return {
			Op: OpCall,
			Kids: kids,
		}
	case *p8.Cell:
		l.built = true

		return {
			Op: OpPrim,
			Tag: primCons,
			Kids: {l.literal(t, x.Head), l.literal(t, x.Tail)},
		}
	case *p8.Law:
		return {
			Op: OpGlobal,
			Def: l.law(t, x),
		}
	}

	l.built = true
	c := v.(*p8.Con)

	return {
		Op: OpCon,
		Tag: c.Tag,
		Kids: {l.literal(t, c.Payload)},
	}
}

func (l *lifter) value(t *testing.T, v p8.Value) Value {
	switch x := v.(type) {
	case *p8.App:
		f := &Fn{
			Def: l.law(t, x.Law),
		}

		for _, a := range x.Args {
			f.Args = append(f.Args, l.value(t, a))
		}

		return f
	case *p8.Cell:
		return &Cell{
			Head: l.value(t, x.Head),
			Tail: l.value(t, x.Tail),
		}
	case *p8.Con:
		return &Con{
			Tag: x.Tag,
			Payload: l.value(t, x.Payload),
		}
	case *p8.Law:
		return l.law(t, x).fn
	}

	// Data without a container has the same bytes in both formats.
	b, err := p8.EncodeValue(v)
	if err != nil {
		t.Fatal(err)
	}

	out, err := DecodeValue(b)
	if err != nil {
		t.Fatal(err)
	}

	return out
}

// show writes a value for comparison, a function by its definition's number.
func show(v Value) string {
	switch x := v.(type) {
	case *Cell:
		return "[" + show(x.Head) + " . " + show(x.Tail) + "]"
	case *Con:
		return fmt.Sprintf("con %d %s", x.Tag, show(x.Payload))
	case *Fn:
		s := fmt.Sprintf("fn %d", x.Def.Index)

		for _, a := range x.Args {
			s += " " + show(a)
		}

		return "(" + s + ")"
	}

	b, err := EncodeValue(v)
	if err != nil {
		return err.Error()
	}

	return hex.EncodeToString(b)
}

func TestPrototype8Cases(t *testing.T) {
	f, err := os.Open("../../8/fast/testdata/cases.txt")
	if err != nil {
		t.Fatal(err)
	}

	defer f.Close()

	sc := bufio.NewScanner(f)

	sc.Buffer(make([]byte, 1<<20), 1<<30)

	ran, exact := 0, 0

	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		c := strings.Split(line, "\t")
		name, mode, status, msg := c[0], c[1], c[5], c[8]
		unhex := func(s string) []byte {
			b, err := hex.DecodeString(s)
			if err != nil {
				t.Fatal(err)
			}

			return b
		}

		law, err := p8.DecodeProgram(unhex(c[2]))
		if err != nil {
			t.Fatal(name, err)
		}

		l := &lifter{
			seen: {},
		}

		var entry *Def

		if mode == "body" {
			entry = NewDef(0, 1, nil)
			l.defs = {entry}
			entry.Body = l.node(t, law.Body, nil)
		} else {
			entry = l.law(t, law)
		}

		in, err := p8.DecodeValue(unhex(c[3]))
		if err != nil {
			t.Fatal(name, err)
		}

		input := l.value(t, in)

		var want string

		if status == "value" {
			v, err := p8.DecodeValue(unhex(c[7]))
			if err != nil {
				t.Fatal(name, err)
			}

			want = show(l.value(t, v))
		}

		// The program goes through its bytes, so the format is tested on every case.
		b, err := EncodeProgram({
			Defs: l.defs,
			Entry: entry.Index,
		})
		if err != nil {
			t.Fatal(name, err)
		}

		p, err := DecodeProgram(b)
		if err != nil {
			t.Fatal(name, err)
		}

		var renamed func(v Value) Value

		// The input's functions must be those of the table that was read back.
		renamed = func(v Value) Value {
			switch x := v.(type) {
			case *Cell:
				return &Cell{
					Head: renamed(x.Head),
					Tail: renamed(x.Tail),
				}
			case *Con:
				return &Con{
					Tag: x.Tag,
					Payload: renamed(x.Payload),
				}
			case *Fn:
				f := &Fn{
					Def: p.Defs[x.Def.Index],
				}

				for _, a := range x.Args {
					f.Args = append(f.Args, renamed(a))
				}

				return f
			}

			return v
		}
		fuel, _ := strconv.ParseInt(c[4], 10, 64)
		steps, _ := strconv.ParseInt(c[6], 10, 64)
		run := Run

		if mode == "body" {
			run = RunBody
		}

		out := run(p, renamed(input), fuel)

		var slot int

		ran++

		if _, err := fmt.Sscanf(msg, "no slot %d", &slot); err == nil {
			msg = fmt.Sprintf("no slot %d in the frame", slot-1)
		}

		switch {
		case out.Status != status:
			t.Errorf("%s: status %s (%q), want %s", name, out.Status, out.Message, status)
		case status == "value" && show(out.Value) != want:
			t.Errorf("%s: value %.100s, want %.100s", name, show(out.Value), want)
		case status == "error" && out.Message != msg:
			t.Errorf("%s: message %q, want %q", name, out.Message, msg)
		case !l.built && out.Steps != steps:
			t.Errorf("%s: %d steps, want %d", name, out.Steps, steps)
		}

		if !l.built {
			exact++
		}
	}

	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}

	t.Logf("%d cases, %d with steps compared", ran, exact)
}
