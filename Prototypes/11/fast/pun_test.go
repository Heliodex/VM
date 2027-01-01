package fast

import (
	"strings"
	"testing"
)

// A field's name alone, in building a record or after with, is name = name.
func TestFieldShorthand(t *testing.T) {
	const (
		other = "pub(all) type Point = {\n\tx : Int,\n\ty : Int,\n}\n"
		header = "\npub(all) type P = {\n\tx : Int,\n\ty : Int,\n}\nx : Int\nx = 1\ny : Int\ny = 2\npub p : P\np = P {\n\tx,\n\ty,\n}\n"
		// A name stands for a value of the file, or else for a local, which needs a file without such a value: there is no shadowing.
		locals = "\npub(all) type P = {\n\tx : Int,\n\ty : Int,\n}\npub p : P\np = P {\n\tx = 1,\n\ty = 2,\n}\n"
	)

	t.Parallel()

	for _, c := range []struct {
		header, test string
	}{
		{
			header: header,
			test: "test p == P {\n\tx = 1,\n\ty = 2,\n}",
		},
		{
			header: locals,
			test: `test (\x -> P {
	x,
	y = x,
}) 5 == P {
	x = 5,
	y = 5,
}`,
		},
		{
			header: locals,
			test: `test (\y -> P {
	x = y,
	y,
}) 5 == P {
	x = 5,
	y = 5,
}`,
		},
		{
			header: "use other" + header,
			test: "test other.Point {\n\tx,\n\ty,\n} == other.Point {\n\tx = 1,\n\ty = 2,\n}",
		},
		{
			header: locals,
			test: `test (\x -> { p with
	x,
}) 9 == P {
	x = 9,
	y = 2,
}`,
		},
		{
			header: locals,
			test: `test (\y -> { p with
	x = 3,
	y,
}) 9 == P {
	x = 3,
	y = 9,
}`,
		},
	} {
		if compiled, err := compileL3(t, files(map[string]string{"a.l3": c.header + c.test + "\n", "other.l3": other}), "a.l3"); err != nil {
			t.Errorf("%s: %v", c.test, err)
		} else if o, _, _ := compiled.RunTest(0); !Passed(o) {
			t.Errorf("%s: %s %v", c.test, o.Status, o.Value)
		}
	}

	for _, c := range []struct {
		test, want string
	}{
		{
			test: "test P {\n\tx,\n\tz,\n} == p",
			want: "P has no field z",
		},
		{
			test: "test P {\n\tx,\n} == p",
			want: "P needs the field y",
		},
		{
			test: "q : Int -> P\nq n = P {\n\tx,\n\ty,\n\tn,\n}",
			want: "P has no field n",
		},
		{
			test: "type Q = {\n\tz : Int,\n}\nq : Q\nq = Q {\n\tz,\n}",
			want: "line 20, column 2: z is not defined",
		},
	} {
		if _, err := compileL3(t, files({
			"a.l3": header + c.test + "\n",
			"other.l3": other,
		}), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.test, err, c.want)
		}
	}
}
