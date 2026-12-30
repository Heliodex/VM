package fast

import "testing"

// A comment at the end of a line ends there, wherever layout joins the line to others, and a ; in a string is not one.
func TestTrailingComments(t *testing.T) {
	t.Parallel()

	v, err := build(t, {
		"main.l2": source("", `type A = ; a
	| One ; b
	| Two Int ; c
type R = R ; d
	one: Int ; e
	two: Str ; f
fn x ; g
	let r = ; h
		R ; i
			one = x ; j
			two = "a;\"b;" ; k
	match (Two 40) ; l
		One -> 0 ; m
		Two n -> ; n
			if (= (two r) "a;\"b;") ; o
				(+ n (+ (one r) 1)) ; p
			else ; q
				0 ; r`),
	})
	if err != nil {
		t.Fatal(err)
	}

	if v != Small(42) {
		t.Fatal(v)
	}
}
