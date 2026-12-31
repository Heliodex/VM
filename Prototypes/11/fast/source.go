package fast

import (
	"os"
	"slices"
	"strings"
)

// What the Go code gives the compiler's stages, and how it reads their files.
type (
	// Loader gives the text of a file by its path, and false when there is none.
	Loader func(path string) (string, bool)

	// Stages are the stage programs of the compiler, by name.
	Stages map[string]*Program
)

// Unlimited is more fuel than a run can use.
const Unlimited = int64(1 << 60)

// FileLoader reads the files under a programs folder.
func FileLoader(root string) Loader {
	if root != "" && !strings.HasSuffix(root, "/") {
		root += "/"
	}

	return func(path string) (string, bool) {
		b, err := os.ReadFile(root + path)
		if err != nil {
			return "", false
		}

		return string(b), true
	}
}

func pipeList(items []Value) Value {
	var v Value = NIL

	for _, item := range slices.Backward(items) {
		v = &Cell{
			Head: item,
			Tail: v,
		}
	}

	return v
}

func tuple(items ...Value) Value {
	v := items[len(items)-1]

	for _, item := range slices.Backward(items[:len(items)-1]) {
		v = &Cell{
			Head: item,
			Tail: v,
		}
	}

	return v
}

// listItems are the items of a list.
func listItems(v Value) (items []Value) {
	for c, ok := v.(*Cell); ok; c, ok = c.Tail.(*Cell) {
		items = append(items, c.Head)
	}

	return
}
