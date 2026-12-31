package fast

import (
	"testing"
)

// list.range, list.filter_map, list.try_map and list.try_fold: what they give, where the last two stop, and that a long list does not nest the run.
func TestListFunctions(t *testing.T) {
	t.Parallel()

	const source = `use list

even : Int -> Option Int
even n = if n % 2 == 0 then Some (n / 2) else None

; It does not end on a number above 3, which is not to be reached after an Err.
small : Int -> Result Int Int
small n = if n < 3 then Ok (n * 10) else if n == 3 then Err n else small n

add : Int -> Int -> Result Int Int
add total n =
	let ten = small n ?
	Ok (total * 100 + ten)

test list.range 0 4 == [0, 1, 2, 3] and list.range -2 1 == [-2, -1, 0]
test list.range 3 3 == [] and list.range 3 1 == []
test list.filter_map even [1, 2, 3, 4, 5, 6] == [1, 2, 3] and list.filter_map even [] == [] and list.filter_map even [1] == []
test list.try_map small [] == Ok [] and list.try_map small [2, 0, 1] == Ok [20, 0, 10]
test list.try_map small [1, 3, 4] == Err 3
test list.try_fold add 0 [] == Ok 0 and list.try_fold add 0 [1, 2] == Ok 1020
test list.try_fold add 0 [1, 3, 4] == Err 3

test list.length (list.range 0 200000) == 200000
test list.length (list.filter_map even (list.range 0 200000)) == 100000
test list.try_map (\n -> if n >= 0 then Ok n else Err n) (list.range 0 200000) == Ok (list.range 0 200000)
test list.try_fold (\a n -> if n >= 0 then Ok (a + n) else Err n) 0 (list.range 0 200000) == Ok 19999900000
`

	c, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	for i, test := range c.Tests {
		if o, _, _ := c.RunTest(i); !Passed(o) {
			t.Errorf("line %d: %s %s", test.Line, o.Status, o.Message)
		}
	}
}
