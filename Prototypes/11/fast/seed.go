package fast

import (
	_ "embed"
	"sync"
)

var (
	//go:embed testdata/seed.p11
	seed []byte
	// SeedStages are the compiler's stages, from the seed built into the program.
	SeedStages = sync.OnceValues(func() (Stages, error) {
		return DecodeStages(seed)
	})
)
