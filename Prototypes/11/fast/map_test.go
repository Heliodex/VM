package fast

import (
	"testing"
)

// map.remove takes a key out and leaves the map it was given as it was, and a key that is not there takes nothing out.
func TestMapRemove(t *testing.T) {
	t.Parallel()

	const source = `use int
use list
use map

; The keys from 0 below n, put in an order far from theirs: 7919 is prime to n.
filled : Positive -> Map Int Int
filled n = list.fold (\m k -> map.put m (int.value (k * 7919 % n)) k) map.empty (list.range 0 (int.value n))

without : [Int] -> Map Int Int -> Map Int Int
without gone m = list.fold map.remove m gone

keys : Map k v -> [k]
keys m = list.map (\(k, _) -> k) (map.entries m)

test map.entries (map.remove (map.put (map.put map.empty 1 "a") 2 "b") 1) == [(2, "b")]
test map.remove (map.put map.empty 1 "a") 2 == map.put map.empty 1 "a"
test map.remove (map.remove (map.put map.empty "a" 1) "a") "a" == map.empty
test not (map.has (map.remove (map.put map.empty (1, [2]) 3) (1, [2])) (1, [2]))
test map.get (map.put (map.remove (map.put map.empty 1 2) 1) 1 3) 1 == Some 3

test
	let m = filled 100
	let less = map.remove m 50
	map.has m 50 and not (map.has less 50) and list.length (keys less) == 99

test keys (without (list.range 0 1000) (filled 2000)) == list.range 1000 2000
test without (list.range 0 1000) (filled 1000) == map.empty

test for put : [Int], out : [Int]
	let m = list.fold (\sofar k -> map.put sofar k k) map.empty put
	keys (without out m) == list.filter (\k -> not (list.contains k out)) (keys m)
`

	c, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	for i, test := range c.Tests {
		if o, values, _ := c.RunTest(i); !Passed(o) {
			t.Errorf("line %d: %s %s %s", test.Line, o.Status, o.Message, values)
		}
	}
}
