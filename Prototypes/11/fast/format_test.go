package fast

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"proto11/fast/machine"
)

// formatWork is something left to write: a value, or text that stands between values.
type formatWork struct {
	v machine.Value
	text string
}

// formatValue is a value as text: an integer, ~ for the block of none, [a b] for a list, bytes in quotes when they are UTF-8 and in hexadecimal when not, ⟨a b⟩ for any other block, {key: value} for a map and <fn> for a function. It goes by the value alone, so a constructor or a tuple that looks like a list is written as one.
//
// What is left to write is kept in a slice, not on Go's stack, so a value of any depth can be written.
func formatValue(v machine.Value) string {
	var b strings.Builder

	todo := []formatWork{
		{
			v: v,
		},
	}
	// add puts work on the slice, so that it comes off it in the order given.
	add := func(work ...formatWork) {
		for _, w := range slices.Backward(work) {
			todo = append(todo, w)
		}
	}
	// all is the items with a space between each two, and a bracket at each end.
	all := func(open string, items []machine.Value, end string) {
		todo = append(todo, {
			text: end,
		})

		for i, item := range slices.Backward(items) {
			todo = append(todo, {
				v: item,
			})

			if i > 0 {
				todo = append(todo, {
					text: " ",
				})
			}
		}

		todo = append(todo, {
			text: open,
		})
	}

	for len(todo) > 0 {
		next := todo[len(todo)-1]
		todo = todo[:len(todo)-1]

		switch x := next.v.(type) {
		case nil:
			b.WriteString(next.text)
		case *machine.Pair:
			var (
				items []machine.Value
				cur machine.Value = x
			)

			for {
				c, ok := cur.(*machine.Pair)
				if !ok {
					break
				}

				items = append(items, c[0])
				cur = c[1]
			}

			if cur == machine.Nil {
				all("[", items, "]")
				continue
			}

			// A chain of pairs that does not end in a list's end, written at once, so that it is walked once.
			todo = append(todo, {
				text: strings.Repeat("⟩", len(items)),
			}, {
				v: cur,
			})

			for _, item := range slices.Backward(items) {
				add({
					text: "⟨",
				}, {
					v: item,
				}, {
					text: " ",
				})
			}
		case *machine.Block:
			all("⟨", x.Items, "⟩")
		case machine.Bytes:
			if utf8.ValidString(string(x)) {
				b.WriteString(quoted(string(x)))
			} else {
				fmt.Fprintf(&b, "<% x>", string(x))
			}
		case *machine.Fn:
			b.WriteString("<fn>")
		case *machine.Map:
			work := []formatWork{
				{
					text: "{",
				},
			}

			x.Each(func(key, val machine.Value) bool {
				if len(work) > 1 {
					work = append(work, {
						text: ", ",
					})
				}

				work = append(work, {
					v: key,
				}, {
					text: ": ",
				}, {
					v: val,
				})

				return true
			})
			add(append(work, {
				text: "}",
			})...)
		case machine.NilT:
			b.WriteString("~")
		default:
			fmt.Fprint(&b, x)
		}
	}

	return b.String()
}
