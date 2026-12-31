package fast

import "encoding/json"

// Running the tests of an L3 program, file by file. A test is pure, and a property's values come from a fixed seed, so what a file's tests give depends only on the compiler and on the text of the file and of those it uses, however indirectly: with a cache, the result is kept under those (build.compile). A file that only uses it, and one it has nothing to do with, are not in the key.
type (
	// Report is what the tests of one file gave.
	Report struct {
		File string
		Total int
		Failures []Failure
		// Cached is whether it was read from the cache, and the tests not run.
		Cached bool `json:"-"`
	}

	// Failure is a test that did not pass: its line, how its run ended, the values a property failed for, and where a run that stopped was.
	Failure struct {
		Line int
		Status, Message, Values string
		At []Place
		// Compared is the comparison that was False, where the test's value is that of one.
		Compared *Compared `json:",omitempty"`
	}
)

// runFile gives the report on the tests from first to end, which are a file's.
func (c *Compiled) runFile(first, end int) Report {
	key := c.Tests[first].results

	if c.cache != nil {
		if b, ok := c.cache.get(key); ok {
			var r Report
			if json.Unmarshal(b, &r) == nil {
				r.Cached = true

				return r
			}
		}
	}

	// A run that the host's own limit or the clock stopped may end otherwise on another machine.
	keep := true
	r := Report{
		File: c.Tests[first].File,
		Total: end - first,
	}

	for i := first; i < end; i++ {
		o, values, clocked := c.RunTest(i)
		if Passed(o) {
			continue
		}

		keep = keep && o.Status != "host_limit" && !clocked
		f := Failure{
			Line: c.Tests[i].Line,
			Status: o.Status,
			Message: o.Message,
			Values: values,
			At: c.Places(o),
		}

		// A value that cannot be read leaves the failure as it is, with why.
		var err error
		if f.Compared, err = c.Compared(i, o); err != nil {
			keep = false
			f.Message = err.Error()
		}

		r.Failures = append(r.Failures, f)
	}

	if c.cache != nil && keep {
		// A cache that cannot be written only costs time.
		if b, err := json.Marshal(r); err == nil {
			c.cache.put(key, b)
		}
	}

	return r
}

// RunTests runs the tests of the program's files, but the standard library's, in the order the files were loaded: those of a file come after those of the files it uses.
func (c *Compiled) RunTests() (reports []Report) {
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
