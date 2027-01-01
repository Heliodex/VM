package fast

import (
	"strings"
	"testing"

	"proto11/fast/machine"
)

const deepSum = `use io
use str

upTo : Int -> [Int] -> [Int]
upTo n found = if n == 0 then found else upTo (n - 1) (n :: found)

sum : [Int] -> Int
sum match
	[] => 0
	x :: rest => x + sum rest

pub main : Str -> io.Step
main _ = io.Step.Write (str.show_int (sum (upTo 1000000 []))) io.Step.Done
`

// compiledMain compiles a program and runs its main on a text, and gives what it wrote.
func compiledMain(t *testing.T, source, input string) (machine.Outcome, string) {
	t.Helper()

	c, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	o, text, _, err := c.onText(input, nil)
	if err != nil {
		t.Fatal(err)
	}

	return o, text
}

// A recursion that is not a tail call goes a million deep within the usual limit, and so does .. on a long string.
func TestDeepRecursion(t *testing.T) {
	t.Parallel()

	if o, text := compiledMain(t, deepSum, ""); o.Status != "value" {
		t.Fatal(o.Status, o.Message)
	} else if text != "500000500000" {
		t.Error(text)
	}

	long := strings.Repeat("x", 500_000)

	if o, text := compiledMain(t, "use io\npub main : Str -> io.Step\nmain _ = io.filter (\\s -> s .. s)\n", long); o.Status != "value" {
		t.Fatal(o.Status, o.Message)
	} else if text != long+long {
		t.Error(len(text))
	}
}

// smallStack sets the limit of every run's stack for the length of a test, which must not be run beside others.
func smallStack(t *testing.T, bytes int64) {
	t.Helper()

	was := machine.StackLimit
	machine.StackLimit = bytes

	t.Cleanup(func() {
		machine.StackLimit = was
	})
}

// A run that goes over the limit ends, and says the limit and how to change it. A loop of tail calls, over-applied calls among them, uses the stack of one.
func TestStackLimit(t *testing.T) {
	const loop = `use io
use str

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

pub main : Str -> io.Step
main _ = io.filter (\_ -> str.show_int (count 1000000 0 + spin 100000 0 + over 1000000))
`

	smallStack(t, 1<<20)

	if o, _ := compiledMain(t, deepSum, ""); o.Status != "host_limit" || o.Message != "the run's stack is over its limit of 1 MB; -stack-mb changes the limit" {
		t.Error(o.Status, o.Message)
	}

	if o, _ := compiledMain(t, loop, ""); o.Status != "value" {
		t.Error(o.Status, o.Message)
	}
}
