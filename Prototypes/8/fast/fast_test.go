package fast

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The cases are written by gen/gen.luau, with the outcome the Luau reference gives for each. Every case must give the same status, the same value bytes or the same message, and with the jets off the same steps, and the program and input must read and write back to the same bytes.

const casesFile = "testdata/cases.txt"

// TestPruneJetEnds checks that the jet for prune gives up on a variable bound to itself, rather than going round for ever.
func TestPruneJetEnds(t *testing.T) {
	self := &Con{
		Tag: 0,
		Payload: Small(0),
	}
	bound := &Con{
		Tag: 1,
		Payload: self,
	}
	trie, ok := setBWalk(emptyTrie, 0, bound)

	if !ok {
		t.Fatal("setB gave up")
	}

	if _, ok := pruneWalk(trie, self); ok {
		t.Fatal("the jet gave an answer for a cycle")
	}
}

// readCases gives the lines of the cases file that are cases (not comments and not blank), as fields.
func readCases(t *testing.T) [][]string {
	t.Helper()

	f, err := os.Open(casesFile)
	if err != nil {
		t.Fatalf("open %s: %v", casesFile, err)
	}

	defer f.Close()

	var out [][]string

	sc := bufio.NewScanner(f)

	sc.Buffer(make([]byte, 1<<20), 1<<30)

	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.Split(line, "\t")
		if len(fields) != 9 {
			t.Fatalf("a case with %d fields: %q", len(fields), line)
		}

		out = append(out, fields)
	}

	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}

	return out
}

func unhex(t *testing.T, s string) []byte {
	t.Helper()

	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("bad hex %q: %v", s, err)
	}

	return b
}

func checkCases(t *testing.T) {
	cases := readCases(t)

	t.Logf("%d cases", len(cases))

	for _, c := range cases {
		name, mode, progHex, inHex, fuelS, status, stepsS, valHex, msg := c[0], c[1], c[2], c[3], c[4], c[5], c[6], c[7], c[8]

		t.Run(name, func(t *testing.T) {
			progBytes := unhex(t, progHex)

			prog, err := DecodeProgram(progBytes)
			if err != nil {
				t.Fatalf("the program does not read: %v", err)
			}

			again, err := EncodeProgram(prog)
			if err != nil || !bytes.Equal(again, progBytes) {
				t.Fatalf("the program does not write back to its bytes: %v", err)
			}

			inBytes := unhex(t, inHex)

			input, err := DecodeValue(inBytes)
			if err != nil {
				t.Fatalf("the input does not read: %v", err)
			}

			if back, err := EncodeValue(input); err != nil || !bytes.Equal(back, inBytes) {
				t.Fatalf("the input does not write back to its bytes: %v", err)
			}

			fuel, err := strconv.ParseInt(fuelS, 10, 64)
			if err != nil {
				t.Fatal(err)
			}

			var out Outcome

			if mode == "body" {
				out = RunBody(prog.Body, input, fuel)
			} else {
				out = Run(prog, input, fuel)
			}

			wantSteps, err := strconv.ParseInt(stepsS, 10, 64)
			if err != nil {
				t.Fatal(err)
			}

			// A jet costs one step, so with the jets on a run may end where the spec's would be out of fuel.
			if JetsOn && status == "out_of_fuel" {
				return
			}

			if out.Status != status {
				t.Fatalf("status %s, want %s (message %q)", out.Status, status, out.Message)
			}

			if !JetsOn && out.Steps != wantSteps {
				t.Fatalf("steps %d, want %d", out.Steps, wantSteps)
			}

			switch status {
			case "value":
				got, err := EncodeValue(out.Value)
				if err != nil {
					t.Fatalf("the value has no binary form: %v", err)
				}

				if hex.EncodeToString(got) != valHex {
					t.Fatalf("value %x, want %s", got, valHex)
				}
			case "error":
				if out.Message != msg {
					t.Fatalf("message %q, want %q", out.Message, msg)
				}
			}
		})
	}
}

// TestCases runs every case with the jets on, as the machine runs by default.
func TestCases(t *testing.T) {
	JetsOn = true

	checkCases(t)
}

// TestCasesWithoutJets runs every case with the jets off: the spec code alone, which must also give the same steps.
func TestCasesWithoutJets(t *testing.T) {
	JetsOn = false

	defer func() {
		JetsOn = true
	}()

	checkCases(t)
}
