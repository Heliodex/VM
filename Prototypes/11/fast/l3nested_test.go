package fast

import (
	"strings"
	"testing"
)

// Paths after with (../l3/SPEC.md, "Records"): what is refused, and where.
func TestL3NestedUpdateRefused(t *testing.T) {
	const types = "pub type In = { a : Int, b : Int }\npub type Out = { env : In, n : Int }\n"

	t.Parallel()

	for _, c := range []struct {
		name, body, want string
	}{
		{
			name: "a value and inside it",
			body: "{ o with env = o.env, env.a = 1 }",
			want: "env is given a value and also changed inside",
		},
		{
			name: "inside it and a value",
			body: "{ o with env.a = 1, env = o.env }",
			want: "env is given a value and also changed inside",
		},
		{
			name: "a field on its own and inside it",
			body: "{ o with env.a = 1, env }",
			want: "env is given a value and also changed inside",
		},
		{
			name: "the same path twice",
			body: "{ o with env.a = 1, env.a = 2 }",
			want: "column 31: a is given twice",
		},
		{
			name: "the same field twice",
			body: "{ o with n = 1, n = 2 }",
			want: "column 23: n is given",
		},
		{
			name: "no value",
			body: "{ o with env.a }",
			want: "column 16: a path needs = and a value",
		},
		{
			name: "not a record",
			body: "{ o with n.a = 1 }",
			want: "with copies a record, not Int",
		},
		{
			name: "no such field",
			body: "{ o with env.z = 1 }",
			want: "In has no field z",
		},
		{
			name: "no such first field",
			body: "{ o with z.a = 1 }",
			want: "Out has no field z",
		},
		{
			name: "the wrong type",
			body: `{ o with env.a = "" }`,
			want: "expected Int, but this is Str",
		},
		{
			name: "a space",
			body: "{ o with env .a = 1 }",
			want: "a . reads a field, and is written with no spaces",
		},
		{
			name: "in a new record",
			body: "Out { env.a = 1, n = 2 }",
			want: "a path such as a.b = goes only after with",
		},
	} {
		source := types + "pub f : Out -> Out\nf o = " + c.body + "\n"

		if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err == nil || !strings.Contains(err.Error(), "a.l3: line 4, ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.name, err, c.want)
		}
	}

	// Only reading a field on the way to changing one inside it does not use it.
	const source string = types + "pub f : Out\nf = { Out { env = In { a = 1, b = 2 }, n = 3 } with env.a = 4 }\n"

	// A record whose fields are its own file's, and one reached only through a path.
	hidden := map[string]string{
		"a.l3":   "use lib\npub f : lib.Out -> lib.Out\nf o = { o with env.a = 2 }\n",
		"lib.l3": "pub type In = { a : Int }\npub(all) type Out = { env : In }\npub make : Out\nmake = Out { env = In { a = 1 } }\npub get : In -> Int\nget i = i.a\n",
	}
	_, err := compileL3(t, files(hidden), "a.l3")

	if err == nil || !strings.Contains(err.Error(), "In is not pub(all)") {
		t.Errorf("hidden fields: %v", err)
	}

	_, err = compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")

	if err == nil || !strings.Contains(err.Error(), "never read") {
		t.Errorf("unread fields: %v", err)
	}
}
