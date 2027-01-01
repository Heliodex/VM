package fast

import (
	"bytes"
	"errors"
	"io"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

// A program that writes each line it reads, with its number and the total length so far, through a state of its own.
const echoProgram = `use io
use str

loop : Int -> Int -> io.Step
loop n total = io.Step.Read (\line -> answer n total line)

answer : Int -> Int -> Option Str -> io.Step
answer n total match
	None => io.Step.Write "end\n" (io.Step.Read (\again -> if again is None then io.Step.Write "still\n" io.Step.Done else io.Step.Fail "a line"))
	Some "fail" => io.Step.Fail "asked to"
	Some "deep" => io.Step.Write (str.show_int (deep 1000000)) io.Step.Done
	Some line =>
		let now = total + str.length line
		io.Step.Write ` + "`{str.show_int (n + 1)} {str.show_int now} {line}\\n`" + ` (loop (n + 1) now)

deep : Int -> Int
deep n = if n == 0 then 0 else 1 + deep (n - 1)

pub main : Str -> io.Step
main argument = io.Step.Write argument (loop 0 0)
`

func compiledEcho(t *testing.T) *Compiled {
	t.Helper()

	c, err := compileL3(t, files(map[string]string{"a.l3": echoProgram}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	return c
}

// What a program has written is out before it waits for more of the input.
func TestActInterleaves(t *testing.T) {
	t.Parallel()

	c := compiledEcho(t)
	in, feed := io.Pipe()
	from, out := io.Pipe()
	done := make(chan error, 1)

	go func() {
		a, err := c.Act([]byte("> "), in, out, nil)
		if err == nil && (a.Failed || a.Outcome.Status != "value") {
			err = errors.New(a.Why + a.Outcome.Message)
		}

		out.Close()

		done <- err
	}()

	// A program that does not write before it reads leaves the test waiting, so the pipes are closed after a while.
	timer := time.AfterFunc(time.Minute, func() {
		feed.Close()
		from.Close()
	})

	defer timer.Stop()
	defer feed.Close()
	defer from.Close()

	expect := func(want string) {
		t.Helper()

		b := make([]byte, len(want))
		if _, err := io.ReadFull(from, b); err != nil || string(b) != want {
			t.Fatalf("%q %v, not %q", b, err, want)
		}
	}
	send := func(s string) {
		t.Helper()

		if _, err := io.WriteString(feed, s); err != nil {
			t.Fatal(err)
		}
	}

	expect("> ")
	send("ab\n")
	expect("1 2 ab\n")
	// A line in two parts, and one with a carriage return, which is kept.
	send("c")
	send("é\r\n")
	expect("2 5 cé\r\n")
	// The last line needs no newline.
	send("d")
	feed.Close()
	expect("3 6 d\nend\nstill\n")

	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// endless gives the same line over and over, without end.
type endless struct{}

func (endless) Read(p []byte) (int, error) {
	n := 0
	for n+2 <= len(p) {
		n += copy(p[n:], "x\n")
	}

	return n, nil
}

// counted gives n lines, and looks at what the heap holds along the way.
type counted struct {
	n, sent int
	held []uint64
}

func (c *counted) Read(p []byte) (int, error) {
	if c.sent == c.n {
		return 0, io.EOF
	}

	// A tenth of the lines apart.
	if c.sent%(c.n/10) == 0 {
		var m runtime.MemStats

		runtime.GC()
		runtime.ReadMemStats(&m)

		c.held = append(c.held, m.HeapAlloc)
	}

	c.sent++

	return copy(p, "x\n"), nil
}

// A program that reads any number of lines holds no more for having read many, and its stack does not grow.
func TestActManySteps(t *testing.T) {
	c := compiledEcho(t)

	smallStack(t, 1<<20)

	in := &counted{
		n: 100_000,
	}

	a, err := c.Act(nil, in, io.Discard, nil)
	if err != nil || a.Failed || a.Outcome.Status != "value" {
		t.Fatal(err, a.Why, a.Outcome.Status, a.Outcome.Message)
	}

	first, last := in.held[1], in.held[len(in.held)-1]
	if last > first+4<<20 {
		t.Errorf("the heap grew from %d to %d bytes", first, last)
	}
}

type full struct {
	room int
}

func (f *full) Write(p []byte) (int, error) {
	if len(p) > f.room {
		return 0, errors.New("no room")
	}

	f.room -= len(p)

	return len(p), nil
}

func TestActErrors(t *testing.T) {
	c := compiledEcho(t)
	act := func(arg, input string) (Acted, string, error) {
		var out bytes.Buffer

		a, err := c.Act([]byte(arg), strings.NewReader(input), &out, nil)

		return a, out.String(), err
	}

	for name, x := range map[string]struct {
		arg, input, out, err string
	}{
		"argument": {
			arg: "\xff",
			err: "the argument: the text is not valid UTF-8",
		},
		"line": {
			input: "a\n\xff\nb\n",
			out: "1 1 a\n",
			err: "the input: line 2 is not valid UTF-8",
		},
	} {
		if _, out, err := act(x.arg, x.input); err == nil || err.Error() != x.err || out != x.out {
			t.Errorf("%s: %v, %q", name, err, out)
		}
	}

	if a, out, err := act("", "a\nfail\nb\n"); err != nil || !a.Failed || a.Why != "asked to" || out != "1 1 a\n" {
		t.Error(err, a.Why, out)
	}

	// A later step stops as a run does, with what was written before it, and where it was.
	smallStack(t, 1<<20)

	if a, out, err := act("", "a\ndeep\n"); err != nil || a.Outcome.Status != "host_limit" || out != "1 1 a\n" || len(c.Places(a.Outcome)) == 0 {
		t.Error(err, a.Outcome.Status, out)
	}

	// The output is no longer taken: the program is not run on, though its input has no end.
	for _, room := range []int{0, 10_000} {
		if _, err := c.Act(nil, endless{}, &full{room: room}, nil); err == nil || err.Error() != "writing the output: no room" {
			t.Error(room, err)
		}
	}

	if _, err := c.Act(nil, iotest.ErrReader(errors.New("gone")), io.Discard, nil); err == nil || err.Error() != "the input: gone" {
		t.Error(err)
	}
}

// ReadAll gives the bytes as they are, after those that Read has had, and refuses what is not UTF-8.
func TestActReadAll(t *testing.T) {
	t.Parallel()

	c, err := compileL3(t, files(map[string]string{"a.l3": `use io

pub main : Str -> io.Step
main _ = io.Step.Read (\_ -> io.filter (\rest -> rest))
`}), "a.l3")
	if err != nil {
		t.Fatal(err)
	}

	for input, want := range map[string]string{
		"": "",
		"a": "",
		"a\nb\r\n\nc": "b\r\n\nc",
		"a\n\n\n": "\n\n",
	} {
		if _, text, _, err := c.onText(input, nil); err != nil || text != want {
			t.Errorf("%q: %q %v, not %q", input, text, err, want)
		}
	}

	if _, _, _, err := c.onText("a\n\xc3", nil); err == nil || err.Error() != "the input: the text is not valid UTF-8" {
		t.Error(err)
	}
}
