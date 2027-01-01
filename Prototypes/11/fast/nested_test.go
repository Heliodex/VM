package fast

import (
	"strings"
	"testing"
)

// Paths after with (../l3/SPEC.md, "Records"): what is refused, and where.
func TestL3NestedUpdateRefused(t *testing.T) {
	const types = "pub type In = {\n\ta : Int,\n\tb : Int,\n}\npub type Out = {\n\tenv : In,\n\tn : Int,\n}\n"

	t.Parallel()

	for _, c := range []struct {
		name, body, want string
	}{
		{
			name: "a value and inside it",
			body: "{ o with\n\tenv = o.env,\n\tenv.a = 1,\n}",
			want: "env is given a value and also changed inside",
		},
		{
			name: "inside it and a value",
			body: "{ o with\n\tenv.a = 1,\n\tenv = o.env,\n}",
			want: "env is given a value and also changed inside",
		},
		{
			name: "a field on its own and inside it",
			body: "{ o with\n\tenv.a = 1,\n\tenv,\n}",
			want: "env is given a value and also changed inside",
		},
		{
			name: "the same path twice",
			body: "{ o with\n\tenv.a = 1,\n\tenv.a = 2,\n}",
			want: "line 12, column 6: a is given twice",
		},
		{
			name: "the same field twice",
			body: "{ o with\n\tn = 1,\n\tn = 2,\n}",
			want: "line 12, column 2: n is given",
		},
		{
			name: "no value",
			body: "{ o with\n\tenv.a,\n}",
			want: "line 11, column 2: a path needs = and a value",
		},
		{
			name: "not a record",
			body: "{ o with\n\tn.a = 1,\n}",
			want: "with copies a record, not Int",
		},
		{
			name: "no such field",
			body: "{ o with\n\tenv.z = 1,\n}",
			want: "In has no field z",
		},
		{
			name: "no such first field",
			body: "{ o with\n\tz.a = 1,\n}",
			want: "Out has no field z",
		},
		{
			name: "the wrong type",
			body: `{ o with
	env.a = "",
}`,
			want: "expected Int, but this is Str",
		},
		{
			name: "a space",
			body: "{ o with\n\tenv .a = 1,\n}",
			want: "a . reads a field, and is written with no spaces",
		},
		{
			name: "in a new record",
			body: "Out {\n\tenv.a = 1,\n\tn = 2,\n}",
			want: "a path such as a.b = goes only after with",
		},
	} {
		source := types + "pub f : Out -> Out\nf o = " + c.body + "\n"

		if _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); err == nil || !strings.Contains(err.Error(), "a.l3: line 1") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.name, err, c.want)
		}
	}

	// Only reading a field on the way to changing one inside it does not use it.
	const source string = types + "made : Out\nmade = Out {\n\tenv = In {\n\t\ta = 1,\n\t\tb = 2,\n\t},\n\tn = 3,\n}\npub f : Out\nf = { made with\n\tenv.a = 4,\n}\n"

	// A record whose fields are its own file's, and one reached only through a path.
	hidden := map[string]string{
		"a.l3": "use lib\npub f : lib.Out -> lib.Out\nf o = { o with\n\tenv.a = 2,\n}\n",
		"lib.l3": "pub type In = {\n\ta : Int,\n}\npub(all) type Out = {\n\tenv : In,\n}\npub make : Out\nmake = Out {\n\tenv = In {\n\t\ta = 1,\n\t},\n}\npub get : In -> Int\nget i = i.a\n",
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
