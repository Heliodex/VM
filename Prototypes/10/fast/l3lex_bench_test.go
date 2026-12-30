package fast

import (
	"strings"
	"testing"
)

// lexWork is a long source: the L3 files of the library, the programs and the compiler in L3, over and over.
func lexWork(t testing.TB) string {
	t.Helper()

	var all strings.Builder

	for name, text := range repoSources(t) {
		if strings.HasSuffix(name, ".l3") && strings.Contains(name, "10/l3/programs/json") {
			all.WriteString(text)
		}
	}

	return strings.Repeat(all.String(), 8)
}

func BenchmarkL3Lex(b *testing.B) {
	old, new := l3Stage(b, "lex")
	text := lexWork(b)

	source, err := pipeSource(text)
	if err != nil {
		b.Fatal(err)
	}

	for _, stage := range []struct {
		name string
		program *Program
	}{{"inL2", old}, {"inL3", new}} {
		b.Run(stage.name, func(b *testing.B) {
			var o Outcome

			b.SetBytes(int64(len(text)))

			for b.Loop() {
				o = RunBody(stage.program, source, Unlimited)
			}

			b.ReportMetric(float64(o.Steps), "steps")
		})
	}
}

// The time to compile each version of the stage, from source, with no cache.
func BenchmarkL3LexCompile(b *testing.B) {
	stages, err := L3Stages()
	if err != nil {
		b.Fatal(err)
	}

	l2, err := SeedStages()
	if err != nil {
		b.Fatal(err)
	}

	b.Run("inL2", func(b *testing.B) {
		for b.Loop() {
			if _, err := NewCompiler(l2, FileLoader("../l3/")).Compile("compiler/lex.l2"); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("inL3", func(b *testing.B) {
		for b.Loop() {
			if _, err := CompileL3(stages, l2, FileLoader(l3Compiler3), "lex.l3"); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// Both parsers on the tokens of the same source as BenchmarkL3Lex's.
func BenchmarkL3Parse(b *testing.B) {
	old, new := l3Stage(b, "parse")
	stages, err := L3Stages()
	if err != nil {
		b.Fatal(err)
	}

	// The same files over and over define names twice, which the parser does not mind.
	text := lexWork(b)

	source, err := pipeSource(text)
	if err != nil {
		b.Fatal(err)
	}

	lexed := RunBody(stages["lex"], source, Unlimited).Value.(*Con)
	if lexed.Tag != 0 {
		b.Fatal(pipeText(lexed.Payload))
	}

	for _, stage := range []struct {
		name string
		program *Program
	}{{"inL2", old}, {"inL3", new}} {
		b.Run(stage.name, func(b *testing.B) {
			var o Outcome

			b.SetBytes(int64(len(text)))

			for b.Loop() {
				o = RunBody(stage.program, lexed.Payload, Unlimited)
			}

			if o.Status != "value" || o.Value.(*Con).Tag != 0 {
				b.Fatal(o.Status, l3Shown(o.Value))
			}

			b.ReportMetric(float64(o.Steps), "steps")
		})
	}
}

// The time to compile each version of the parser, from source, with no cache.
func BenchmarkL3ParseCompile(b *testing.B) {
	stages, err := L3Stages()
	if err != nil {
		b.Fatal(err)
	}

	l2, err := SeedStages()
	if err != nil {
		b.Fatal(err)
	}

	b.Run("inL2", func(b *testing.B) {
		for b.Loop() {
			if _, err := NewCompiler(l2, FileLoader("../l3/")).Compile("compiler/parse.l2"); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("inL3", func(b *testing.B) {
		for b.Loop() {
			if _, err := CompileL3(stages, l2, FileLoader(l3Compiler3), "parse.l3"); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// Both checkers on the largest program there is: the checker written in L3 and all it uses.
func BenchmarkL3Check(b *testing.B) {
	c := newL3Checking(b)

	units, ok := c.units(FileLoader(l3Compiler3), "check.l3")
	if !ok {
		b.Fatal(c.why)
	}

	input := pipeList(units)

	for _, stage := range []struct {
		name string
		program *Program
	}{{"inL2", c.old}, {"inL3", c.new}} {
		b.Run(stage.name, func(b *testing.B) {
			var o Outcome

			b.ReportAllocs()

			for b.Loop() {
				o = RunBody(stage.program, input, Unlimited)
			}

			if o.Status != "value" || o.Value.(*Con).Tag != 0 {
				b.Fatal(o.Status, l3Shown(o.Value))
			}

			b.ReportMetric(float64(o.Steps), "steps")
		})
	}
}

// The time to compile each version of the checker, from source, with no cache.
func BenchmarkL3CheckCompile(b *testing.B) {
	stages, err := L3Stages()
	if err != nil {
		b.Fatal(err)
	}

	l2, err := SeedStages()
	if err != nil {
		b.Fatal(err)
	}

	b.Run("inL2", func(b *testing.B) {
		for b.Loop() {
			if _, err := NewCompiler(l2, FileLoader("../l3/")).Compile("compiler/check.l2"); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("inL3", func(b *testing.B) {
		for b.Loop() {
			if _, err := CompileL3(stages, l2, FileLoader(l3Compiler3), "check.l3"); err != nil {
				b.Fatal(err)
			}
		}
	})
}
