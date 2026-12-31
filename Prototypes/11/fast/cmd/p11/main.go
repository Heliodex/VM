// Command p11 compiles and runs L3 programs (../../../l3/SPEC.md) on Prototype 11.
//
//	p11 [-root dir] file.l3          runs the tests of the program's files
//	p11 [-root dir] file.l3 input    runs main on the input and writes the result
//	p11 [-root dir] -stdin file.l3   runs main on the standard input
//
// The tests are those of every file the program is made of, but the standard library's, and what a file's gave is kept until the file or one it uses changes.
//
// A test may take 10 seconds, or what -timeout says. The stack of a run may hold 1024 MB, or what -stack-mb says.
//
// Files are read under the root, which is the file's folder unless -root says otherwise. Compiled programs are kept in the user's cache folder, under p11; -nocache turns that off.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"proto11/fast"
	"proto11/fast/machine"
)

// build may be set with -ldflags; the tests use it to make another binary.
var build string

func fail(err error) {
	fmt.Fprintln(os.Stderr, "p11:", err)
	os.Exit(1)
}

// userCache is where compiled files are kept, or nil for nowhere.
func userCache(off bool) *fast.Cache {
	dir, err := os.UserCacheDir()
	if err != nil || off {
		return nil
	}

	return {
		Dir: filepath.Join(dir, "p11"),
	}
}

func main() {
	root := flag.String("root", "", "the folder files are read under (default: the file's)")
	noCache := flag.Bool("nocache", false, "compile every file and run every test, and keep nothing")
	stdin := flag.Bool("stdin", false, "run main on the standard input")
	limit := flag.Duration("timeout", fast.TestLimit, "the time a test may take, such as 30s or 2m")
	stack := flag.Int64("stack-mb", machine.StackLimit>>20, "the most megabytes the stack of a run may hold")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: p11 [-root dir] [-nocache] [-timeout d] [-stack-mb n] file.l3 [input]\n       p11 [-root dir] [-nocache] [-stack-mb n] -stdin file.l3")
	}

	flag.Parse()

	if flag.NArg() < 1 || flag.NArg() > 2 || *stdin && flag.NArg() != 1 || *limit <= 0 || *stack <= 0 || *stack > math.MaxInt64>>20 {
		flag.Usage()
		os.Exit(2)
	}

	machine.StackLimit = *stack << 20
	path := flag.Arg(0)

	if *root == "" {
		*root = filepath.Dir(path)
	}

	name, err := filepath.Rel(*root, path)
	if err != nil || strings.HasPrefix(name, "..") {
		fail(fmt.Errorf("%s is not under the root %s", path, *root))
	}

	if !strings.HasSuffix(name, ".l3") {
		fail(fmt.Errorf("%s does not end in .l3", path))
	}

	runL3(*root, filepath.ToSlash(name), flag.Args()[1:], *stdin, *limit, userCache(*noCache))
}
