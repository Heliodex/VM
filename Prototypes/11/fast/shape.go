package fast

import (
	"fmt"

	"proto11/fast/machine"
)

// The values the compiler's stages give, read by the Go code, and those it makes for them. The compiler lays them out so: a tuple or record is the block of its fields, but of one the value itself, and a constructor the block of its tag and then its values. A value of another shape, which a damaged cache or a compiler at fault may give, panics with a badShape, which recoverShape turns into an error.

type badShape struct {
	msg string
}

func shapef(format string, args ...any) {
	panic(badShape{
		msg: fmt.Sprintf(format, args...),
	})
}

// recoverShape is deferred where values of the compiler's are read.
func recoverShape(err *error) {
	if p := recover(); p != nil {
		bad, ok := p.(badShape)
		if !ok {
			panic(p)
		}

		*err = fmt.Errorf("the compiler gave what cannot be read: %s", bad.msg)
	}
}

// record is a tuple or a record of these fields.
func record(fields ...machine.Value) machine.Value {
	if len(fields) == 1 {
		return fields[0]
	}

	return machine.BlockOf(fields...)
}

// ctor is a constructor's value.
func ctor(tag int, values ...machine.Value) machine.Value {
	return machine.BlockOf(append([]machine.Value{machine.Small(tag)}, values...)...)
}

// fieldsOf are the fields of a tuple or record of n.
func fieldsOf(v machine.Value, n int) []machine.Value {
	if n == 1 {
		return {v}
	}

	items, ok := machine.Items(v)
	if !ok || len(items) != n {
		shapef("a record of %d fields is %T of %d items", n, v, len(items))
	}

	return items
}

// tagOf is the tag of a constructor's value, and false for a value that can be none.
func tagOf(v machine.Value) (int, bool) {
	items, _ := machine.Items(v)
	if len(items) == 0 {
		return 0, false
	}

	tag, ok := items[0].(machine.Small)

	return int(tag), ok && tag >= 0
}

// valuesOf are the values of a constructor that has n of them.
func valuesOf(v machine.Value, n int) []machine.Value {
	items, ok := machine.Items(v)
	if !ok || len(items) != n+1 {
		shapef("a constructor of %d values is %T of %d items", n, v, len(items))
	}

	return items[1:]
}

func listOf(v machine.Value) []machine.Value {
	items, ok := machine.ListItems(v)
	if !ok {
		shapef("%T is no list", v)
	}

	return items
}

func textOf(v machine.Value) string {
	s, ok := v.(machine.Bytes)
	if !ok {
		shapef("%T is no Str", v)
	}

	return string(s)
}

// numberOf is a whole number from 0 up.
func numberOf(v machine.Value) int {
	n, ok := v.(machine.Small)
	if !ok || n < 0 {
		// Not the value itself: it may be of any depth.
		shapef("%T is no number from 0 up", v)
	}

	return int(n)
}
