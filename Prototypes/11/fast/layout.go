package fast

import "fmt"

// How the compiler lays its values out, which the Go code that reads or makes them goes by: a tuple or record is its fields, and a constructor is its tag and its values.

// record is a tuple or a record of these fields: the block of them, but of one the value itself.
func record(fields ...Value) Value {
	if len(fields) == 1 {
		return fields[0]
	}

	return block(fields)
}

// ctor is a constructor's value: the block of its tag and then its values.
func ctor(tag int, values ...Value) Value {
	return block(append([]Value{Small(tag)}, values...))
}

// fieldsOf are the fields of a tuple or record of n.
func fieldsOf(v Value, n int) []Value {
	if n == 1 {
		return []Value{v}
	}

	if w, ok := width(v); !ok || w != n {
		panic(badModule{
			msg: fmt.Sprintf("a record of %d fields is %T of %d items", n, v, w),
		})
	}

	out := make([]Value, n)

	for i := range out {
		out[i], _ = item(v, i)
	}

	return out
}

// tagOf is the tag of a constructor's value, and false for a value that can be none.
func tagOf(v Value) (int, bool) {
	first, ok := item(v, 0)
	if !ok {
		return 0, false
	}

	tag, ok := first.(Small)

	return int(tag), ok && tag >= 0
}

// valuesOf are the values of a constructor that has n of them.
func valuesOf(v Value, n int) []Value {
	if w, ok := width(v); !ok || w != n+1 {
		panic(badModule{
			msg: fmt.Sprintf("a constructor of %d values is %T of %d items", n, v, w),
		})
	}

	out := make([]Value, n)

	for i := range out {
		out[i], _ = item(v, i+1)
	}

	return out
}
