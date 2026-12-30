package fast

import "testing"

// A whole compile, lift and link included, with no cache: of the word counter, and of the compiler itself.
func BenchmarkL3Compile(b *testing.B) {
	stages, err := L3Stages()
	if err != nil {
		b.Fatal(err)
	}

	b.Run("words", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			if _, err := CompileL3(stages, FileLoader(l3Programs), "words.l3"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("itself", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			if _, err := l3SelfSeed(stages, l3Compiler); err != nil {
				b.Fatal(err)
			}
		}
	})
}
