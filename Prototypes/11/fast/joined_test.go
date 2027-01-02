package fast

import (
	"strings"
	"testing"
)

// Alternatives of an or-pattern that differ in only one part are written as one pattern, and the error says which.
func TestL3Joined(t *testing.T) {
	const only string = "alternatives that differ in one part are one pattern: write "

	t.Parallel()

	for _, c := range []struct {
		// typ is what is matched, pattern what an arm matches it by, and want what is to be written instead, or "" for a pattern that stands.
		name, typ, pattern, want string
	}{
		{
			name: "the head of a cons",
			typ: "[Int]",
			pattern: `' ' :: rest | '\t' :: rest if rest == []`,
			want: `(' ' | '\t') :: rest`,
		},
		{
			name: "a constructor's value",
			typ: "Option Int",
			pattern: "Some 1 | Some 2",
			want: "Some (1 | 2)",
		},
		{
			name: "a part of a tuple",
			typ: "(Bool, Int)",
			pattern: "(True, x) | (False, x) if x > 0",
			want: "(True | False, x)",
		},
		{
			name: "three",
			typ: "Option Int",
			pattern: "Some 1 | Some 2 | Some -3",
			want: "Some (1 | 2 | -3)",
		},
		{
			name: "not beside one another",
			typ: "(Int, Int)",
			pattern: "(1, 2) | (3, 4) | (1, 5)",
		},
		{
			name: "neighbours after another",
			typ: "(Int, Int)",
			pattern: "(3, 4) | (1, 2) | (1, 5)",
			want: "(3, 4) | (1, 2 | 5)",
		},
		{
			name: "a part in turn",
			typ: "Option (Int, Int)",
			pattern: "Some (1, 2) | Some (1, 3)",
			want: "Some (1, 2 | 3)",
		},
		{
			name: "a part that is alternatives",
			typ: "(Int, Int)",
			pattern: "(1 | 2, 0) | (3, 0)",
			want: "(1 | 2 | 3, 0)",
		},
		{
			name: "alternatives in brackets",
			typ: "(Int, Int)",
			pattern: "((3, 4) | (1, 2)) | (1, 5)",
			want: "(3, 4) | (1, 2 | 5)",
		},
		{
			name: "deep in a pattern",
			typ: "Option [Int]",
			pattern: "Some (1 :: _ | 2 :: _)",
			want: "(1 | 2) :: _",
		},
		{
			name: "the tail of a cons",
			typ: "[Int]",
			pattern: "0 :: [] | 0 :: 1 :: _",
			want: "0 :: ([] | 1 :: _)",
		},
		{
			name: "a list",
			typ: "[Int]",
			pattern: "[a, 1] | [a, 2]",
			want: "[a, 1 | 2]",
		},
		{
			name: "a Str",
			typ: "Str",
			pattern: `'a' :. rest | 'b' :. rest if rest == ""`,
			want: "('a' | 'b') :. rest",
		},
		{
			name: "a user's constructor",
			typ: "T",
			pattern: "T.A 1 n | T.A 2 n if n > 0",
			want: "T.A (1 | 2) n",
		},
		{
			name: "a record",
			typ: "R",
			pattern: "R { x = 1, y } | R { x = 2, y } if y > 0",
			want: "R { x = 1 | 2, y }",
		},
		{
			name: "a field left out is _",
			typ: "R",
			pattern: "R { x = 1, y = 0 } | R { x = 1 }",
			want: "R { x = 1 }",
		},
		{
			name: "a field that is _ is left out",
			typ: "R",
			pattern: "R { x = 1, y = _ } | R { x = 2 }",
			want: "R { x = 1 | 2 }",
		},
		{
			name: "every field left out",
			typ: "R",
			pattern: "R { x = 1 } | R { x = _ }",
			want: "R {}",
		},
		{
			name: "a record in a constructor",
			typ: "Option R",
			pattern: "Some R { x = 1, y = 2 } | Some R { x = 1 }",
			want: "Some R { x = 1 }",
		},
		{
			name: "a _ in a tuple",
			typ: "(Int, Int)",
			pattern: "(1, 0) | (_, 0)",
			want: "(_, 0)",
		},
		{
			name: "a _ against alternatives",
			typ: "(Int, Int)",
			pattern: "(1 | 2, 0) | (_, 0)",
			want: "(_, 0)",
		},
		{
			name: "a _ among alternatives",
			typ: "(Int, Int)",
			pattern: "(3, 0) | (1 | _, 0)",
			want: "(_, 0)",
		},
		{
			name: "a _ in a constructor",
			typ: "Option Int",
			pattern: "Some 1 | Some _",
			want: "Some _",
		},
		{
			name: "a _ in a part in turn",
			typ: "Option (Int, Int)",
			pattern: "Some (1, 2) | Some (1, _)",
			want: "Some (1, _)",
		},
		{
			name: "a _ in a list",
			typ: "[Int]",
			pattern: "[1] | [_]",
			want: "[_]",
		},
		{
			name: "a _ in a cons",
			typ: "[Int]",
			pattern: "1 :: [] | _ :: []",
			want: "_ :: []",
		},
		{
			name: "a _ beside a name",
			typ: "(Int, Int)",
			pattern: "(n, 1) | (n, _) if n > 0",
			want: "(n, _)",
		},
		{
			name: "a _ under as",
			typ: "(Int, Int)",
			pattern: "((1, n) as p) | ((_, n) as p) if p == (n, n)",
			want: "(_, n) as p",
		},
		{
			name: "as",
			typ: "(Int, Int)",
			pattern: "((1, n) as p) | ((2, n) as p) if p == (n, n)",
			want: "(1 | 2, n) as p",
		},
		{
			name: "a number and its character",
			typ: "(Int, Int)",
			pattern: "(97, 1) | ('a', 2)",
			want: "(97, 1 | 2)",
		},
		{
			name: "two parts",
			typ: "(Int, Int)",
			pattern: "(1, 2) | (3, 4)",
		},
		{
			name: "other heads",
			typ: "T",
			pattern: "T.A 1 _ | T.B 1 | T.C",
		},
		{
			name: "other lengths",
			typ: "[Int]",
			pattern: "[1] | [1, 2]",
		},
		{
			name: "a list and a cons",
			typ: "[Int]",
			pattern: "[1] | 2 :: []",
		},
		{
			name: "two fields",
			typ: "R",
			pattern: "R { x = 1 } | R { y = 1 }",
		},
		{
			name: "strings",
			typ: "Str",
			pattern: `"a" | "b" | "c" .. _ | "d" .. _`,
		},
		{
			name: "what is said to write: no fields",
			typ: "R",
			pattern: "R {} if 1 > 0",
		},
		{
			name: "what is said to write: a tuple",
			typ: "(Bool, Int)",
			pattern: "(True | False, x) if x > 0",
		},
		{
			name: "what is said to write: a cons",
			typ: "[Int]",
			pattern: "0 :: ([] | 1 :: _)",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			source := "type T = | A Int Int | B Int | C\ntype R = {\n\tx : Int,\n\ty : Int,\n}\n\nf : " + c.typ + " -> Int\nf match\n\t" + c.pattern + " => 1\n\t_ => 0\n\nmade : Int -> (T, R)\nmade n =\n\tlet t = if n > 1 then T.A n n else if n > 0 then T.B n else T.C\n\tlet made_r = R {\n\t\tx = n,\n\t\ty = n,\n\t}\n\t(t, made_r)\n\npub r : Int -> Int\nr n =\n\tlet (a, b) = made n\n\tif a is T.C then b.x else b.y\n\ntest for v : " + c.typ + "\n\tf v >= 0\n"

			switch _, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3"); {
			case c.want == "" && err != nil:
				t.Error(err)
			case c.want != "" && (err == nil || !strings.HasSuffix(err.Error(), only+c.want)):
				t.Errorf("%v, not %q", err, only+c.want)
			}
		})
	}

	// Wherever a pattern is.
	for _, c := range []struct {
		name, source, want string
	}{
		{
			name: "after is",
			source: "test (Some 1) is Some 1 | Some 2\n",
			want: "line 1, column 27: " + only + "Some (1 | 2)",
		},
		{
			name: "after is not",
			source: "test (Some 1) is not Some 1 | Some 2\n",
			want: only + "Some (1 | 2)",
		},
		{
			name: "a let",
			source: "test\n\tlet (True, x) | (False, x) = (True, True)\n\tx\n",
			want: only + "(True | False, x)",
		},
		{
			name: "a parameter",
			source: "f : (Bool, Int) -> Int\nf ((True, x) | (False, x)) = x\n\ntest f (True, 1) == 1\n",
			want: "line 2, column 16: " + only + "(True | False, x)",
		},
		{
			name: "lines of an arm",
			source: "f : Option Int -> Int\nf match\n\tSome 1\n\t| Some 2 => 1\n\t_ => 0\n\ntest f None == 0\n",
			want: "line 4, column 4: " + only + "Some (1 | 2)",
		},
		{
			name: "what is never reached is said first",
			source: "f : (Int, Int) -> Int\nf match\n\t(1, _) | (1, 2) => 1\n\t_ => 0\n\ntest f (1, 2) == 1\n",
			want: "this alternative is never reached",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if _, err := compileL3(t, files(map[string]string{"a.l3": c.source}), "a.l3"); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v, not %q", err, c.want)
			}
		})
	}
}
