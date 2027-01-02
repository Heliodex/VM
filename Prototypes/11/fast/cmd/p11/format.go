package main

import (
	"fmt"
	"os"

	"proto11/fast"
)

// formatFile is whether formatting changes the file, which it then does unless check is set.
func formatFile(path string, check bool) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}

	was, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}

	is, err := fast.Format(string(was))
	if err != nil || is == string(was) {
		return false, err
	}

	if check {
		return true, nil
	}

	return true, os.WriteFile(path, []byte(is), info.Mode().Perm())
}

// formatFiles formats each file in place, or with check writes the names of those that are not formatted. A file that cannot be formatted is left as it is, and the command fails.
func formatFiles(paths []string, check bool) {
	var failed bool

	for _, path := range paths {
		switch changed, err := formatFile(path, check); {
		case err != nil:
			fmt.Fprintf(os.Stderr, "p11: %s: %v\n", path, err)

			failed = true
		case changed && check:
			fmt.Println(path)

			failed = true
		}
	}

	if failed {
		os.Exit(1)
	}
}
