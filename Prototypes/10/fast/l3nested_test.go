package fast

import (
	"strings"
	"testing"
)

// Paths after with (../l3/SPEC.md, "Records"): what is refused, and where.
func TestL3NestedUpdateRefused(t *testing.T) {
	t.Parallel()

	const types = "pub type In = { a : Int, b : Int }\npub type Out = { env : In, n : Int }\n"

	for _, c := range []struct{ name, body, want string }{
		{"a value and inside it", "{ o with env = o.env, env.a = 1 }", "env is given a value and also changed inside"},
		{"inside it and a value", "{ o with env.a = 1, env = o.env }", "env is given a value and also changed inside"},
		{"a field on its own and inside it", "{ o with env.a = 1, env }", "env is given a value and also changed inside"},
		{"the same path twice", "{ o with env.a = 1, env.a = 2 }", "column 31: a is given twice"},
		{"the same field twice", "{ o with n = 1, n = 2 }", "column 23: n is given"},
		{"no value", "{ o with env.a }", "column 16: a path needs = and a value"},
		{"not a record", "{ o with n.a = 1 }", "with copies a record, not Int"},
		{"no such field", "{ o with env.z = 1 }", "In has no field z"},
		{"no such first field", "{ o with z.a = 1 }", "Out has no field z"},
		{"the wrong type", "{ o with env.a = \"\" }", "expected Int, but this is Str"},
		{"a space", "{ o with env .a = 1 }", "a . reads a field, and is written with no spaces"},
		{"in a new record", "Out { env.a = 1, n = 2 }", "a path such as a.b = goes only after with"},
	} {
		source := types + "pub f : Out -> Out\nf o = " + c.body + "\n"
		_, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
		if err == nil || !strings.Contains(err.Error(), "a.l3: line 4, ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.name, err, c.want)
		}
	}

	// A record whose fields are its own file's, and one reached only through a path.
	hidden := map[string]string{
		"lib.l3": "pub type In = { a : Int }\npub(all) type Out = { env : In }\npub make : Out\nmake = Out { env = In { a = 1 } }\npub get : In -> Int\nget i = i.a\n",
		"a.l3":   "use lib\npub f : lib.Out -> lib.Out\nf o = { o with env.a = 2 }\n",
	}

	_, err := compileL3(t, files(hidden), "a.l3")
	if err == nil || !strings.Contains(err.Error(), "In is not pub(all)") {
		t.Errorf("hidden fields: %v", err)
	}

	// Only reading a field on the way to changing one inside it does not use it.
	source := types + "pub f : Out\nf = { Out { env = In { a = 1, b = 2 }, n = 3 } with env.a = 4 }\n"

	_, err = compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
	if err == nil || !strings.Contains(err.Error(), "never read") {
		t.Errorf("unread fields: %v", err)
	}
}
