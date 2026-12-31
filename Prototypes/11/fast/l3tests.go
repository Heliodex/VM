package fast

import "encoding/json"

// Running the tests of an L3 program, file by file. A test is pure, and a property's values come from a fixed seed, so what a file's tests give depends only on the compiler and on the text of the file and of those it uses, however indirectly: with a cache, the result is kept under those (l3Build.compile). A file that only uses it, and one it has nothing to do with, are not in the key.
type (
	// L3Report is what the tests of one file gave.
	L3Report struct {
		File     string
		Total    int
		Failures []L3Failure
		// Cached is whether it was read from the cache, and the tests not run.
		Cached bool `json:"-"`
	}

	// L3Failure is a test that did not pass: its line, how its run ended, the values a property failed for, and where a run that stopped was.
	L3Failure struct {
		Line                    int
		Status, Message, Values string
		At                      []L3Place
	}

	// L3Place is where a function is written. File is "" when that is not known.
	L3Place struct {
		File string
		Line int
	}
)

// runFile gives the report on the tests from first to end, which are a file's.
func (c *L3Compiled) runFile(first, end int) L3Report {
	key := c.Tests[first].results

	if c.cache != nil {
		if v, ok := c.cache.get(key); ok {
			var r L3Report
			if json.Unmarshal([]byte(pipeText(v)), &r) == nil {
				r.Cached = true

				return r
			}
		}
	}

	// A run that the host's own limit or the clock stopped may end otherwise on another machine.
	keep := true
	r := L3Report{
		File:  c.Tests[first].File,
		Total: end - first,
	}

	for i := first; i < end; i++ {
		o, values, machine := c.RunTest(i)
		if Passed(o) {
			continue
		}

		keep = keep && o.Status != "host_limit" && !machine
		f := L3Failure{
			Line:    c.Tests[i].Line,
			Status:  o.Status,
			Message: o.Message,
			Values:  values,
		}

		for _, def := range o.At {
			file, line := c.Place(def)
			f.At = append(f.At, L3Place{
				File: file,
				Line: line,
			})
		}

		r.Failures = append(r.Failures, f)
	}

	if c.cache != nil && keep {
		// A cache that cannot be written only costs time.
		if b, err := json.Marshal(r); err == nil {
			if v, err := StringValue(b); err == nil {
				c.cache.put(key, v)
			}
		}
	}

	return r
}

// RunTests runs the tests of the program's files, but the standard library's, in the order the files were loaded: those of a file come after those of the files it uses.
func (c *L3Compiled) RunTests() (reports []L3Report) {
	for first := 0; first < len(c.Tests); {
		end := first + 1

		for end < len(c.Tests) && c.Tests[end].File == c.Tests[first].File {
			end++
		}

		reports = append(reports, c.runFile(first, end))
		first = end
	}

	return reports
}
