package fast

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"proto11/fast/machine"
)

// The host of a program: main gives a Step of std/io.l3, which is acted out here, one Step at a time. The machine knows nothing of it. Only the Step at hand is kept, so that a program may go on for any number of them.

// The constructors of io.l3's Step, by tag.
const (
	stepDone = iota
	stepFail
	stepWrite
	stepRead
	stepReadAll
)

// The constructors of the prelude's Option, by tag.
const (
	optionSome = iota
	optionNone
)

type (
	// Acted is how a program that was acted out ended.
	Acted struct {
		// Outcome is that of the last application: its status is "value" when the program got to Done or Fail.
		Outcome machine.Outcome
		// Failed is whether it got to Fail, and Why the text of that.
		Failed bool
		Why string
	}

	// flushing writes out what the program has written before more of the input is waited for.
	flushing struct {
		r io.Reader
		w *bufio.Writer
	}

	// input is what a program reads.
	input struct {
		r *bufio.Reader
		// ended is set at the end, after which nothing more is read: a terminal would wait for more.
		ended bool
		lines int
	}
)

func (f flushing) Read(p []byte) (int, error) {
	if err := f.w.Flush(); err != nil {
		return 0, err
	}

	return f.r.Read(p)
}

// line is the next line, without its newline, and false at the end.
func (in *input) line() (string, bool, error) {
	if in.ended {
		return "", false, nil
	}

	s, err := in.r.ReadString('\n')
	if err == io.EOF {
		in.ended, err = true, nil
	}

	if err != nil || s == "" {
		return "", false, err
	}

	in.lines++

	s = strings.TrimSuffix(s, "\n")
	if !utf8.ValidString(s) {
		return "", false, fmt.Errorf("line %d is not valid UTF-8", in.lines)
	}

	return s, true, nil
}

// rest is all that has not been read.
func (in *input) rest() (string, error) {
	if in.ended {
		return "", nil
	}

	b, err := io.ReadAll(in.r)
	in.ended = true

	if err == nil && !utf8.Valid(b) {
		err = errors.New("the text is not valid UTF-8")
	}

	return string(b), err
}

// Act runs main on the argument, and acts out the Step it gives: what it reads comes from in, and what it writes goes to out, which has all of it before more of in is waited for, and when Act returns. A nil late sets no time limit. An error is of the host: the argument, the input or the output.
func (c *Compiled) Act(arg []byte, in io.Reader, out io.Writer, late *atomic.Bool) (a Acted, err error) {
	if !c.HasMain {
		return a, errors.New("the file has no pub main")
	}

	if !utf8.Valid(arg) {
		return a, errors.New("the argument: the text is not valid UTF-8")
	}

	defer recoverShape(&err)

	w := bufio.NewWriter(out)
	from := &input{
		r: bufio.NewReader(flushing{in, w}),
	}
	// written is the error of the output, which every flush gives again.
	written := func() error {
		if err := w.Flush(); err != nil {
			return fmt.Errorf("writing the output: %w", err)
		}

		return nil
	}

	run, o := machine.Start(c.Program, machine.Limits{
		Late: late,
		Stack: c.Stack,
	}, record(machine.Small(-1), machine.Bytes(arg)))
	step := o.Value

	for o.Status == "value" {
		// The first Step would keep all those that follow it.
		o.Value = nil
		tag, ok := tagOf(step)

		if !ok {
			shapef("a Step is %T", step)
		}

		var (
			next machine.Value
			given machine.Value
		)

		switch tag {
		case stepDone:
			a.Outcome = o

			return a, written()
		case stepFail:
			a.Outcome, a.Failed, a.Why = o, true, textOf(valuesOf(step, 1)[0])

			return a, written()
		case stepWrite:
			parts := valuesOf(step, 2)
			if _, err := w.WriteString(textOf(parts[0])); err != nil {
				return a, written()
			}

			step = parts[1]

			continue
		case stepRead:
			next = valuesOf(step, 1)[0]
			s, ok, err := from.line()
			if err != nil {
				if e := written(); e != nil {
					return a, e
				}

				return a, fmt.Errorf("the input: %w", err)
			}

			given = ctor(optionNone)
			if ok {
				given = ctor(optionSome, machine.Bytes(s))
			}
		case stepReadAll:
			next = valuesOf(step, 1)[0]
			s, err := from.rest()
			if err != nil {
				if e := written(); e != nil {
					return a, e
				}

				return a, fmt.Errorf("the input: %w", err)
			}

			given = machine.Bytes(s)
		default:
			shapef("a Step has tag %d", tag)
		}

		o = run.Apply(next, given)
		step = o.Value
	}

	a.Outcome = o

	return a, written()
}
