package machine

import "testing"

// A host applies a function the run gave: a top-level value computed before is kept, and an application that stops says so.
func TestApply(t *testing.T) {
	t.Parallel()

	// 0 is a top-level value. 1 takes x and gives [value, x]. The entry gives the function of 1.
	defs := []*Def{NewDef(0, 0), NewDef(1, 1), NewDef(2, 1)}

	for i, body := range []*Node{
		{
			Op: OpMake,
			Kids: {
				{
					Op: OpLit,
					Lit: Small(1),
				},
			},
		},
		{
			Op: OpMake,
			Kids: {
				{
					Op: OpGlobal,
					Def: defs[0],
				},
				{
					Op: OpField,
					Kids: {
						{
							Op: OpLocal,
						},
					},
				},
			},
		},
		{
			Op: OpGlobal,
			Def: defs[1],
		},
	} {
		if err := defs[i].SetBody(body); err != nil {
			t.Fatal(err)
		}
	}

	run, o := Start(&Program{
		Defs: defs,
		Entry: 2,
	}, Limits{}, Nil)
	if o.Status != "value" {
		t.Fatal(o.Status, o.Message)
	}

	f := o.Value

	var first Value

	for i := range 3 {
		o := run.Apply(f, BlockOf(Small(i)))

		items, _ := Items(o.Value)
		if o.Status != "value" || len(items) != 2 || items[1] != Small(i) {
			t.Fatal(i, o.Status, o.Message, o.Value)
		}

		if i == 0 {
			first = items[0]
		} else if items[0] != first {
			t.Error("the top-level value was computed again")
		}
	}

	if o := run.Apply(f, Small(0)); o.Status != "error" || len(o.At) != 1 || o.At[0] != defs[1] {
		t.Error(o.Status, o.Message, o.At)
	}
}
