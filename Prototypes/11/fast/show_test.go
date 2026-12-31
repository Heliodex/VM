package fast

import (
	"encoding/hex"
	"fmt"
)

// show writes a value for comparison, a function by its definition's number.
func show(v Value) string {
	switch x := v.(type) {
	case *Block:
		out := "block"

		for _, f := range x.Fields {
			out += " " + show(f)
		}

		return "(" + out + ")"
	case *Cell:
		return "[" + show(x.Head) + " . " + show(x.Tail) + "]"
	case *Fn:
		s := fmt.Sprintf("fn %d", x.Def.Index)

		for _, a := range x.Args {
			s += " " + show(a)
		}

		return "(" + s + ")"
	}

	b, err := EncodeValue(v)
	if err != nil {
		return err.Error()
	}

	return hex.EncodeToString(b)
}
