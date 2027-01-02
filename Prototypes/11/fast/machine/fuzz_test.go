package machine

import (
	"bytes"
	"encoding/hex"
	"sync/atomic"
	"testing"
	"time"
)

// No bytes crash the reader or the machine: they are refused, or they are a program, which is written as the same bytes and runs to an outcome. Go test -fuzz FuzzProgram ./machine tries more.
func FuzzProgram(f *testing.F) {
	for _, s := range []string{
		"00 01 01 04 06 06 01 00 07 00 00 00 00 06 00 08 00 01 00 03 01 02 00 08 01 01 00 00",
		"00 01 01 09 08 00 01 00 01 00 06 02 08 01 01 00 00 00 02 00 00 00 00",
		"00 01 01 05 06 08 06 07 00 02 01 61 00 00 04 0b 01 01 00 02 01 61 06 00 01 02 00 00 01 00 00 00 00",
	} {
		b, err := hex.DecodeString(string(bytes.ReplaceAll([]byte(s), []byte(" "), nil)))
		if err != nil {
			f.Fatal(err)
		}

		f.Add(b)
	}

	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := DecodeProgram(b)
		if err != nil {
			return
		}

		if again := EncodeProgram(p); !bytes.Equal(again, b) {
			t.Fatalf("% x written as % x", b, again)
		}

		var late atomic.Bool

		timer := time.AfterFunc(5*time.Millisecond, func() {
			late.Store(true)
		})

		defer timer.Stop()

		Run(p, {
			Late: &late,
		}, Small(3))
	})
}
