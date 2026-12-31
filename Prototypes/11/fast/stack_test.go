package fast

import (
	"fmt"
	"strings"
	"testing"
)

// smallStack sets the limit of every run's stack for the length of a test, which must not be run beside others.
func smallStack(t *testing.T, bytes int64) {
	t.Helper()

	was := StackLimit
	StackLimit = bytes

	t.Cleanup(func() {
		StackLimit = was
	})
}

// compiledMain compiles a program and runs its main on a text.
func compiledMain(t *testing.T, source, input string) Outcome {
	t.Helper()

	c, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	o, err := c.Main([]byte(input))
	if err != nil {
		t.Fatal(err)
	}

	return o
}

const deepSum = `use str

upTo : Int -> [Int] -> [Int]
upTo n found = if n == 0 then found else upTo (n - 1) (n :: found)

sum : [Int] -> Int
sum xs =
	match xs
		[] => 0
		x :: rest => x + sum rest

pub main : Str -> Str
main _ = str.show_int (sum (upTo 1000000 []))
`

// A recursion that is not a tail call goes a million deep within the usual limit, and so does .. on a long string.
func TestDeepRecursion(t *testing.T) {
	t.Parallel()

	if o := compiledMain(t, deepSum, ""); o.Status != "value" {
		t.Fatal(o.Status, o.Message)
	} else if text, _ := L3Output(o.Value); text != "500000500000" {
		t.Error(text)
	}

	long := strings.Repeat("x", 500_000)

	if o := compiledMain(t, "pub main : Str -> Str\nmain s = s .. s\n", long); o.Status != "value" {
		t.Fatal(o.Status, o.Message)
	} else if text, _ := L3Output(o.Value); text != long+long {
		t.Error(len(text))
	}
}

// A run that goes over the limit ends, and says the limit and how to change it. A loop of tail calls, over-applied calls among them, uses the stack of one.
func TestStackLimit(t *testing.T) {
	smallStack(t, 1<<20)

	if o := compiledMain(t, deepSum, ""); o.Status != "host_limit" || o.Message != "the run's stack is over its limit of 1 MB; -stack-mb changes the limit" {
		t.Error(o.Status, o.Message)
	}

	const loop = `use str

count : Int -> Int -> Int
count n found = if n == 0 then found else count (n - 1) (found + 1)

pick : Int -> Int -> Int -> Int
pick _ = count

spin : Int -> Int -> Int
spin n found = if n == 0 then found else spin (pick 0 1 (n - 2)) (found + 1)

choose : Int -> Int -> Int
choose _ = over

over : Int -> Int
over n = if n == 0 then 0 else choose 0 (n - 1)

pub main : Str -> Str
main _ = str.show_int (count 1000000 0 + spin 100000 0 + over 1000000)
`

	if o := compiledMain(t, loop, ""); o.Status != "value" {
		t.Error(o.Status, o.Message)
	}
}

// Values and forms a million deep: comparing them, taking them as keys, writing and reading them crash nothing.
func TestMillionDeep(t *testing.T) {
	t.Parallel()

	const depth = 1_000_000

	// Deep in the head of its cells and in its constructors' payloads.
	deep := func(last Value) Value {
		v := last

		for i := range depth {
			if i%2 == 0 {
				v = &Cell{
					Head: v,
					Tail: NIL,
				}
			} else {
				v = &Con{
					Tag:     1,
					Payload: v,
				}
			}
		}

		return v
	}
	a, b, c := deep(Small(1)), deep(Small(1)), deep(Small(2))

	if same, msg := deepEqual(a, b); !same || msg != "" {
		t.Error("not equal", msg)
	}

	if same, _ := deepEqual(a, c); same {
		t.Error("equal")
	}

	if !isKey(a) || order(a, b) != 0 || order(a, c) != -1 {
		t.Error("keys")
	}

	var nested Value = Small(1)

	for range depth {
		nested = (*Map)(nil).Put(Small(0), nested)
	}

	if same, msg := deepEqual(nested, nested); !same {
		t.Error("maps", msg)
	}

	bytes, err := EncodeValue(a)
	if err != nil {
		t.Fatal(err)
	}

	back, err := DecodeValue(bytes)
	if err != nil {
		t.Fatal(err)
	}

	if same, _ := deepEqual(a, back); !same {
		t.Error("read back another value")
	}

	// A body of forms as deep: the sum of a million ones.
	body := lit(Small(0))

	for range depth {
		body = op(0, body, lit(Small(1)))
	}

	d := table(1)
	d[0].Body = body
	out := runTable(t, d, NIL)

	if out.Status != "value" || fmt.Sprint(out.Value) != fmt.Sprint(depth) {
		t.Error(out.Status, out.Message, out.Value)
	}
}
