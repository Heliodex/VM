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

// Both lowerings on the largest program there is, checked: the checker written in L3 and all it uses.
func BenchmarkL3Lower(b *testing.B) {
	l := newL3Lowering(b)

	units, ok := l.checking.units(FileLoader(l3Compiler3), "check.l3")
	if !ok {
		b.Fatal(l.checking.why)
	}

	checked := RunBody(l.checking.old, pipeList(units), Unlimited).Value.(*Con).Payload

	for _, stage := range []struct {
		name string
		program *Program
	}{{"inL2", l.old}, {"inL3", l.new}} {
		b.Run(stage.name, func(b *testing.B) {
			var o Outcome

			b.ReportAllocs()

			for b.Loop() {
				o = RunBody(stage.program, checked, Unlimited)
			}

			if o.Status != "value" {
				b.Fatal(o.Status, o.Message)
			}

			b.ReportMetric(float64(o.Steps), "steps")
		})
	}
}

// The whole front end of each compiler on the same work: the four programs that are the compiler written in L3, each file of which is lexed and parsed once for each program that has it. Lift, which both share, is not run.
func BenchmarkL3Whole(b *testing.B) {
	inL2, err := L3Stages()
	if err != nil {
		b.Fatal(err)
	}

	l2, err := SeedStages()
	if err != nil {
		b.Fatal(err)
	}

	seed, err := l3InL3Seed(inL2, l2)
	if err != nil {
		b.Fatal(err)
	}

	inL3, err := decodeL3Stages(seed)
	if err != nil {
		b.Fatal(err)
	}

	// The files of each program, in the order the pipeline loads them, and their texts.
	load := FileLoader(l3Compiler3)

	type file struct {
		unit l3Unit
		source Value
	}

	var programs [][]file

	for _, name := range l3StageNames {
		l := &l3Build{
			stages: func() (Stages, error) {
				return inL2, nil
			},
			load: load,
			done: map[string]bool{},
		}

		if err := l.file(name, ""); err != nil {
			b.Fatal(err)
		}

		var files []file

		for _, u := range l.units {
			text, found := load(u.path + ".l3")
			if u.std {
				std, err := stdFiles.ReadFile("std/" + u.path + ".l3")
				if err != nil {
					b.Fatal(err)
				}

				text, found = string(std), true
			}

			if !found {
				b.Fatal("no file ", u.path)
			}

			source, err := pipeSource(text)
			if err != nil {
				b.Fatal(err)
			}

			files = append(files, file{u, source})
		}

		programs = append(programs, files)
	}

	for _, compiler := range []struct {
		name string
		stages Stages
	}{{"inL2", inL2}, {"inL3", inL3}} {
		b.Run(compiler.name, func(b *testing.B) {
			var steps int64

			run := func(stage string, input Value) Value {
				o := RunBody(compiler.stages[stage], input, Unlimited)
				if o.Status != "value" {
					b.Fatal(stage, o.Status, o.Message)
				}

				steps += o.Steps

				return o.Value
			}
			ok := func(v Value) Value {
				con := v.(*Con)
				if con.Tag != 0 {
					b.Fatal(pipeText(con.Payload))
				}

				return con.Payload
			}

			b.ReportAllocs()

			for b.Loop() {
				steps = 0

				for _, files := range programs {
					units := make([]Value, len(files))

					for i, f := range files {
						u := f.unit
						u.decls = ok(run("parse", ok(run("lex", f.source))))

						var err error

						if units[i], err = u.value(); err != nil {
							b.Fatal(err)
						}
					}

					run("lower", ok(run("check", pipeList(units))))
				}
			}

			b.ReportMetric(float64(steps), "steps")
		})
	}
}

// The time to compile each version of the lowering, from source, with no cache.
func BenchmarkL3LowerCompile(b *testing.B) {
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
			if _, err := NewCompiler(l2, FileLoader("../l3/")).Compile("compiler/lower.l2"); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("inL3", func(b *testing.B) {
		for b.Loop() {
			if _, err := CompileL3(stages, l2, FileLoader(l3Compiler3), "lower.l3"); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// A whole compile, lift and link included, with no cache, by each compiler: of the word counter, and of the compiler written in L3.
func BenchmarkL3Program(b *testing.B) {
	inL2, err := L3Stages()
	if err != nil {
		b.Fatal(err)
	}

	l2, err := SeedStages()
	if err != nil {
		b.Fatal(err)
	}

	seed, err := l3InL3Seed(inL2, l2)
	if err != nil {
		b.Fatal(err)
	}

	inL3, err := decodeL3Stages(seed)
	if err != nil {
		b.Fatal(err)
	}

	for _, compiler := range []struct {
		name string
		stages Stages
	}{{"inL2", inL2}, {"inL3", inL3}} {
		b.Run("words/"+compiler.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				if _, err := CompileL3(compiler.stages, l2, FileLoader(l3Programs), "words.l3"); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("itself/"+compiler.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				if _, err := l3InL3Seed(compiler.stages, l2); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
