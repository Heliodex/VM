package fast

import (
	"regexp"
	"slices"
	"strings"
)

// The generators write a record's value or type with its } on a line of its own, and laid writes it as the language has it: one item to a line, with the brackets round it broken as they then must be. A text that it cannot make sense of is left as it is.

type laidToken struct {
	text string
	line, start, end int
}

type laidPair struct {
	open, close int
	commas []int
	with int // -1 for none
}

var laidPattern = regexp.MustCompile("^(\"(\\\\.|[^\"\\\\\n])*\"|'(\\\\.|[^'\\\\\n])*'|`(\\\\.|[^`\\\\\n])*`|[A-Za-z0-9_]+|(?s:.))")

func laidTokens(src string) (out []laidToken) {
	for i, line := 0, 0; i < len(src); {
		switch src[i] {
		case '\n':
			line++
			i++
		case ' ', '\t', '\r':
			i++
		case ';':
			if j := strings.IndexByte(src[i:], '\n'); j >= 0 {
				i += j
			} else {
				i = len(src)
			}
		default:
			t := laidPattern.FindString(src[i:])
			out = append(out, {
				text: t,
				line: line,
				start: i,
				end: i + len(t),
			})
			i += len(t)
		}
	}

	return out
}

var laidClosers = map[string]string{
	"(": ")",
	"[": "]",
	"{": "}",
}

// laidPairs are the brackets, in the order they open, or false when they do not match.
func laidPairs(ts []laidToken) (out []laidPair, ok bool) {
	var open []laidPair

	for k, t := range ts {
		switch t.text {
		case "(", "[", "{":
			open = append(open, {
				open: k,
				with: -1,
			})
		case ")", "]", "}":
			if len(open) == 0 || laidClosers[ts[open[len(open)-1].open].text] != t.text {
				return nil, false
			}

			p := open[len(open)-1]
			open, p.close = open[:len(open)-1], k
			out = append(out, p)
		case ",":
			if len(open) > 0 {
				open[len(open)-1].commas = append(open[len(open)-1].commas, k)
			}
		case "with":
			if len(open) > 0 {
				open[len(open)-1].commas, open[len(open)-1].with = nil, k
			}
		}
	}

	slices.SortFunc(out, func(a, b laidPair) int {
		return a.open - b.open
	})

	return out, true
}

func laidLineStart(src string, at int) int {
	return strings.LastIndexByte(src[:at], '\n') + 1
}

func laidIndent(src string, at int) (n int) {
	for i := laidLineStart(src, at); i < len(src) && src[i] == '\t'; i++ {
		n++
	}

	return n
}

func laidBreak(src string, at, indent int) string {
	return strings.TrimRight(src[:at], " \t") + "\n" + strings.Repeat("\t", indent) + src[at:]
}

func laidSetIndent(src string, at, indent int) string {
	from := laidLineStart(src, at)

	return src[:from] + strings.Repeat("\t", indent) + strings.TrimLeft(src[from:], " \t")
}

// laidShift moves the lines that start after from and up to to by delta tabs.
func laidShift(src string, from, to, delta int) string {
	lines := strings.Split(src[from:to], "\n")

	for i := 1; i < len(lines); i++ {
		rest := strings.TrimLeft(lines[i], " \t")
		if rest != "" {
			tabs := strings.Count(lines[i][:len(lines[i])-len(rest)], "\t")
			lines[i] = strings.Repeat("\t", max(0, tabs+delta)) + rest
		}
	}

	return src[:from] + strings.Join(lines, "\n") + src[to:]
}

// laidStep mends the first thing that is not as it should be.
func laidStep(src string) string {
	ts := laidTokens(src)

	pairs, ok := laidPairs(ts)
	if !ok {
		return src
	}

	opener := map[int]int{}
	for _, p := range pairs {
		opener[p.close] = p.open
	}

	first := func(k int) bool {
		return k == 0 || ts[k-1].line != ts[k].line
	}
	head := func(k int) int {
		for !first(k) {
			k--
		}

		return k
	}

	for _, p := range pairs {
		o, c := ts[p.open], ts[p.close]
		items := o.text != "(" || len(p.commas) > 0
		trailing := len(p.commas) > 0 && p.commas[len(p.commas)-1] == p.close-1

		if o.line == c.line {
			if items && trailing {
				return src[:ts[p.close-1].start] + strings.TrimLeft(src[ts[p.close-1].end:], " \t")
			}

			continue
		}

		indent := laidIndent(src, o.start)

		if items {
			var starts []int

			begin := p.open + 1
			if p.with >= 0 {
				begin = p.with + 1
			}

			for _, k := range append([]int{begin}, p.commas...) {
				if k != begin {
					k++
				}

				if k < p.close {
					starts = append(starts, k)
				}
			}

			if len(starts) > 0 && !trailing {
				at := ts[p.close-1].end

				return src[:at] + "," + src[at:]
			}

			for n := len(starts) - 1; n >= 0; n-- {
				k, end := starts[n], p.close-1
				if n < len(p.commas) {
					end = p.commas[n]
				}

				now := laidIndent(src, ts[k].start)

				switch {
				case !first(k):
					return laidBreak(laidShift(src, ts[k].start, ts[end].end, indent+1-now), ts[k].start, indent+1)
				case now != indent+1:
					return laidSetIndent(laidShift(src, ts[k].start, ts[end].end, indent+1-now), ts[k].start, indent+1)
				}
			}
		}

		opensHere := func(k int) bool {
			from, closes := opener[k]

			return closes && ts[from].line == o.line
		}

		switch good := opensHere(head(p.close)); {
		case good && laidIndent(src, c.start) != indent, !good && first(p.close):
			return laidSetIndent(src, c.start, indent)
		case !good:
			return laidBreak(src, c.start, indent)
		}

		for _, q := range pairs {
			inner := ts[q.close]
			if q.open <= p.open || q.close >= p.close || ts[q.open].line != o.line || inner.line == o.line || inner.line == c.line {
				continue
			}

			at := slices.Index(ts, inner)
			if opensHere(head(at)) && ts[p.close-1].line == inner.line {
				return src[:ts[p.close-1].end] + src[c.start:]
			}
		}
	}

	return src
}

var laidSpace = regexp.MustCompile(`,[ \t]+\n`)

func laid(src string) string {
	out := src

	for range 2_000 {
		next := laidStep(out)
		if next == out {
			return laidSpace.ReplaceAllString(out, ",\n")
		}

		out = next
	}

	return src
}
