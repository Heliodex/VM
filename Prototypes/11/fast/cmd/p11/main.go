// Command p11 compiles and runs L3 programs (../../../l3/SPEC.md) on Prototype 11.
//
//	p11 [-root dir] file.l3       runs the tests of the program's files
//	p11 [-root dir] file.l3 arg   runs main on the argument, which may be "", and does what it says on the standard input and output
//	p11 -fmt file.l3 ...          rewrites the files as L3's formatter writes them (../../../l3/FORMAT.md)
//	p11 -fmt-check file.l3 ...    writes the names of those it would change, and fails if there are any
//
// The tests are those of every file the program is made of, but the standard library's, and what a file's gave is kept until the file or one it uses changes.
//
// A test may take 10 seconds, or what -timeout says. The stack of a run may hold 1024 MB, or what -stack-mb says.
//
// Memory is collected when the heap is three times what is live, or what GOGC says: GOGC=100 takes less memory and more time.
//
// Files are read under the root, which is the file's folder unless -root says otherwise. Compiled programs are kept in the user's cache folder, under p11; -nocache turns that off.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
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

// gcPercent is how far the heap grows past what is live before it is collected again, unless GOGC says otherwise. Runs keep little and make much, so Go's 100 collects often; 200 takes less time for more memory.
const gcPercent = 200

func main() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(gcPercent)
	}

	root := flag.String("root", "", "the folder files are read under (default: the file's)")
	noCache := flag.Bool("nocache", false, "compile every file and run every test, and keep nothing")
	limit := flag.Duration("timeout", fast.TestLimit, "the time a test may take, such as 30s or 2m")
	stack := flag.Int64("stack-mb", machine.StackLimit>>20, "the most megabytes the stack of a run may hold")
	format := flag.Bool("fmt", false, "format the files in place")
	checkFormat := flag.Bool("fmt-check", false, "list the files that are not formatted, and change none")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: p11 [-root dir] [-nocache] [-timeout d] [-stack-mb n] file.l3 [argument]\n       p11 -fmt|-fmt-check file.l3 ...")
	}

	flag.Parse()

	if *format || *checkFormat {
		if flag.NArg() < 1 || *format && *checkFormat {
			flag.Usage()
			os.Exit(2)
		}

		formatFiles(flag.Args(), *checkFormat)

		return
	}

	if flag.NArg() < 1 || flag.NArg() > 2 || *limit <= 0 || *stack <= 0 || *stack > math.MaxInt64>>20 {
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

	runL3(*root, filepath.ToSlash(name), flag.Args()[1:], *limit, userCache(*noCache))
}
