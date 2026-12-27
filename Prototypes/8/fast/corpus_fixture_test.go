package fast

import (
	"bufio"
	"os"
	"slices"
	"strings"
	"testing"
)

type (
	corpusImport struct {
		name, file string
		raw []byte
	}

	// A file of testdata/corpus2500_desugar.txt: the frozen stage programs and sources that the converter test compiles (convert_test.go).

	corpusFile struct {
		name string
		raw []byte
		imports []corpusImport
	}

	corpusData struct {
		programs map[string]*Law
		files []*corpusFile
	}
)

const (
	fuelCheck = int64(1e10)

	// Fuel of each stage (gen/corpus.luau, the same as the Phase 0 harness).
	fuelLayout = int64(1e10)
	fuelLex = int64(1e8)
	fuelParse = int64(5e8)
	fuelDesugar = int64(1e11)
)

// bytesOf is a string of bytes as a machine list of integers (the reference's bytesValue).
func bytesOf(b []byte) Value {
	var v Value = NIL

	for _, v0 := range slices.Backward(b) {
		v = &Cell{
			Head: Small(v0),
			Tail: v,
		}
	}

	return v
}

// listOf is a list of values, in order.
func listOf(items []Value) Value {
	var v Value = NIL

	for _, item := range slices.Backward(items) {
		v = &Cell{
			Head: item,
			Tail: v,
		}
	}

	return v
}

// payloadOf is a stage's result payload, when the stage went through (a tagged result of tag 0).
func payloadOf(o Outcome) (Value, bool) {
	if o.Status != "value" {
		return nil, false
	}

	c, ok := o.Value.(*Con)
	if !ok || c.Tag != 0 {
		return nil, false
	}

	return c.Payload, true
}

func readCorpus(t *testing.T) corpusData {
	t.Helper()

	const path = "testdata/corpus2500_desugar.txt"

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer f.Close()

	data := corpusData{
		programs: {},
	}

	var cur *corpusFile

	sc := bufio.NewScanner(f)

	sc.Buffer(make([]byte, 1<<20), 1<<30)

	for sc.Scan() {
		switch line := sc.Text(); {
		case strings.HasPrefix(line, "# program "):
			fields := strings.Fields(line)

			prog, err := DecodeProgram(unhex(t, fields[3]))
			if err != nil {
				t.Fatalf("program %s: %v", fields[2], err)
			}

			data.programs[fields[2]] = prog
		case strings.HasPrefix(line, "file "):
			fields := strings.Fields(line)
			cur = {
				name: fields[1],
				raw: unhex(t, fields[2]),
			}
			data.files = append(data.files, cur)
		case strings.HasPrefix(line, "import "):
			fields := strings.Fields(line)
			cur.imports = append(cur.imports, {
				name: fields[2],
				file: fields[3],
				raw: unhex(t, fields[4]),
			})
		}
	}

	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}

	return data
}
