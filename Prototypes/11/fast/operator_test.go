package fast

import (
	"strings"
	"testing"
)

func TestOperatorSpacing(t *testing.T) {
	const header = "pub(all) type P = {\n\tx : Int,\n}\npub f : Int -> Int\nf m = m + 10\npub r : P\nr = P {\n\tx = 3,\n}\npub n : Int\nn = 7\n"

	t.Parallel()

	// Each is a test on line 12 that passes, or a part of the error.
	passes := []string{
		"test n - 1 == 6",
		"test -n == 0 - 7",
		"test -(n + 1) == -8",
		"test f -n == 3",
		"test f -r.x == 7",
		"test -r.x == -3",
		"test (-n) == -7 and [-n, -5] == [-7, -5]",
		"test -(-n) == 7",
		"test -(f n) == -17",
		"test n - -n == 14",
		"test n == 7\n\t+ 0",
		"test (n\n- n\n) == 0",
		"test match -5\n\t-5 => True\n\t_ => False",
		`test "a" .. "b" == "ab"`,
		`test (\y -> -y) n == -7`,
	}
	refused := []struct {
		test, want string
	}{
		{
			test: "test n-1 == 6",
			want: "line 12, column 7: put a space on both sides of - to subtract",
		},
		{
			test: "test n- 1 == 6",
			want: "line 12, column 7: put a space on both sides of - to subtract",
		},
		{
			test: "test n+ 1 == 8",
			want: "line 12, column 7: put a space on both sides of +",
		},
		{
			test: "test n +1 == 8",
			want: "line 12, column 8: put a space on both sides of +",
		},
		{
			test: "test (n)*(n) == 49",
			want: "line 12, column 9: put a space on both sides of *",
		},
		{
			test: "test [n]++ [] == [n]",
			want: "line 12, column 9: put a space on both sides of ++",
		},
		{
			test: `test "a".."b" == "ab"`,
			want: "line 12, column 9: put a space on both sides of ..",
		},
		{
			test: "test 1..2",
			want: "line 12, column 7: put a space on both sides of ..",
		},
		{
			test: "test n..n",
			want: "line 12, column 7: put a space on both sides of ..",
		},
		{
			test: "test n ==7",
			want: "line 12, column 8: put a space on both sides of ==",
		},
		{
			test: "test True and(True)",
			want: "line 12, column 11: put a space on both sides of and",
		},
		{
			test: "test [1,-2] == []",
			want: "line 12, column 8: put a space or a new line after ,",
		},
		{
			test: "test - n == -7",
			want: "line 12, column 6: expected a value, but found -",
		},
		{
			test: "test -f n == 0",
			want: "line 12, column 6: - negates only what is right after it",
		},
		{
			test: "test -n? == 0",
			want: "line 12, column 8: - binds before ?",
		},
		{
			test: `test -"a" == 0`,
			want: "line 12, column 7: expected Int, but this is Str",
		},
		{
			test: "test -[n] == 0",
			want: "expected Int, but this is [",
		},
	}

	for _, test := range passes {
		for i, got := range failures(t, header+test+"\n") {
			if got != "pass" {
				t.Errorf("%s: test %d: %s", test, i, got)
			}
		}
	}

	for _, c := range refused {
		if _, err := compileL3(t, files({
			"a.l3": header + c.test + "\n",
		}), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, not %s", c.test, err, c.want)
		}
	}
}
