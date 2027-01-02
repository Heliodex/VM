package fast

import (
	"bytes"
	"strings"
	"sync/atomic"

	"proto11/fast/machine"
)

// actOn is onText with this argument.
func (c *Compiled) actOn(argument, input string, late *atomic.Bool) (o machine.Outcome, text string, failed bool, err error) {
	var out bytes.Buffer

	a, err := c.Act([]byte(argument), strings.NewReader(input), &out, late)

	return a.Outcome, out.String() + a.Why, a.Failed, err
}

// onText acts out main, with the argument "", on the input. It gives what the program wrote, and after it the text of a Fail.
func (c *Compiled) onText(input string, late *atomic.Bool) (o machine.Outcome, text string, failed bool, err error) {
	return c.actOn("", input, late)
}

// filtering is a program that filters its input through out, a Str -> Str that the source defines.
func filtering(source string) string {
	return "use io\n" + source + "\npub main : Str -> io.Step\nmain _ = io.filter out\n"
}
