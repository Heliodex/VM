package fast

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// jsonInput is about 148 KB of JSON.
func jsonInput() []byte {
	r := rand.New(rand.NewPCG(33, 34))

	var value func(b *strings.Builder, depth int)

	value = func(b *strings.Builder, depth int) {
		switch kind := r.IntN(6); {
		case kind == 0 && depth < 5:
			b.WriteString("[")

			for i := range r.IntN(8) {
				if i > 0 {
					b.WriteString(", ")
				}

				value(b, depth+1)
			}

			b.WriteString("]")
		case kind == 1 && depth < 5:
			b.WriteString("{")

			for i := range r.IntN(8) {
				if i > 0 {
					b.WriteString(", ")
				}

				fmt.Fprintf(b, `"k%d": `, r.IntN(1_000))
				value(b, depth+1)
			}

			b.WriteString("}")
		case kind == 2:
			b.WriteString([]string{"true", "false", "null"}[r.IntN(3)])
		case kind == 3:
			b.WriteString(`"some text, é\n"`)
		default:
			fmt.Fprintf(b, "%d", r.IntN(1_000_000)-500_000)
		}
	}

	var b strings.Builder

	b.WriteString("[")

	for b.Len() < 148_000 {
		if b.Len() > 1 {
			b.WriteString(",\n")
		}

		value(&b, 1)
	}

	b.WriteString("]")

	return []byte(b.String())
}

// measure runs f three times after one more that is not counted, and reports the means.
func measure(t *testing.T, name string, f func() error) {
	t.Helper()

	const runs = 3

	var before, after runtime.MemStats

	if err := f(); err != nil {
		t.Fatal(name, err)
	}

	runtime.GC()
	runtime.ReadMemStats(&before)

	steps := totalSteps.Load()
	start := time.Now()

	for range runs {
		if err := f(); err != nil {
			t.Fatal(name, err)
		}
	}

	took := time.Since(start) / runs

	runtime.ReadMemStats(&after)

	counted := "not counted"

	if counting {
		counted = fmt.Sprintf("%.2f million", float64(totalSteps.Load()-steps)/runs/1e6)
	}

	t.Logf("%-12s steps %s, %.2f s, %.2f million allocations, %.0f MB, %d collections", name, counted, took.Seconds(), float64(after.Mallocs-before.Mallocs)/runs/1e6, float64(after.TotalAlloc-before.TotalAlloc)/runs/1e6, (after.NumGC-before.NumGC)/runs)
}

// The measurements of ../MEASUREMENTS.md, of this machine and compiler: P11_MEASURE=1 go test -count=1 -run Measure -v. Steps are counted only with -tags p11count, which slows the machine a little, so times are taken without it.

// wordsInput is about 418 KB of words.
func wordsInput() []byte {
	r := rand.New(rand.NewPCG(31, 32))
	words := make([]string, 4_000)

	for i := range words {
		var b strings.Builder

		for range 1 + r.IntN(10) {
			b.WriteByte(byte('a' + r.IntN(26)))
		}

		words[i] = b.String()
	}

	var b strings.Builder

	for b.Len() < 418_000 {
		b.WriteString(words[r.IntN(len(words))])
		b.WriteString([]string{" ", " ", " ", ", ", ". ", "\n"}[r.IntN(6)])
	}

	return []byte(b.String())
}

func TestMeasure(t *testing.T) {
	if os.Getenv("P11_MEASURE") == "" {
		t.Skip("set P11_MEASURE=1")
	}

	stages, err := L3Stages()
	if err != nil {
		t.Fatal(err)
	}

	measure(t, "self-compile", func() error {
		_, err := l3SelfSeed(stages, l3Compiler)

		return err
	})

	for _, p := range []struct {
		name string
		input []byte
	}{
		{
			name: "words",
			input: wordsInput(),
		},
		{
			name: "json",
			input: jsonInput(),
		},
	} {
		c, err := CompileL3(stages, FileLoader(l3Programs), p.name+".l3")
		if err != nil {
			t.Fatal(err)
		}

		measure(t, p.name, func() error {
			o, err := c.Main(p.input)
			if err == nil && o.Status != "value" {
				err = fmt.Errorf("%s %s", o.Status, o.Message)
			}

			if err == nil {
				if text, failed := L3Output(o.Value); failed {
					err = fmt.Errorf("the program failed: %s", text)
				}
			}

			return err
		})
	}
}
