package fast

// TestStatus is the outcome of a run as a test names it: the run's status, but not_data for a value that holds a function. A test cannot write such a value to compare with.
func TestStatus(o Outcome) string {
	if o.Status != "value" {
		return o.Status
	}

	left := []Value{o.Value}

	for len(left) > 0 {
		v := left[len(left)-1]
		left = left[:len(left)-1]

		switch x := v.(type) {
		case *Fn:
			return "not_data"
		case *Cell:
			left = append(left, x.Head, x.Tail)
		case *Con:
			left = append(left, x.Payload)
		case *Map:
			// A key never holds a function.
			x.Each(func(_, val Value) bool {
				left = append(left, val)

				return true
			})
		}
	}

	return "value"
}
