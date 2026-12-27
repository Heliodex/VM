package fast

import "encoding/hex"

// Jets (SPEC.md section 7). A jet is native code that replaces the body of one law. The machine chooses it by the law's content hash (fast/README.md "Keys"), so a program never names a jet: it has the law or it does not.
//
// The rules (decision 19):
//
//   - A jet gives the body's value. It handles only the inputs it has checked, and gives up on anything else (ok false), so the body runs and every error is the spec's.
//   - A jet ends on every input. Fuel is what stops a program that would not end, and a jet's loop is not charged, so a jet that could go round for ever bounds itself and gives up.
//   - A jet costs one step, the entry, whatever it does.
//   - The jet table is fixed in the build. A program cannot add to it.

// jetFn runs a law's body natively on its arguments. It gives the result, or ok false when the body must run instead.
type jetFn func(args []Value) (result Value, ok bool)

var (
	// JetsOn turns the table on. The tests run with it off as well, to show that the spec code alone gives the same results.
	JetsOn = true

	// jets is the table of jets, by the content hash of the law each replaces.
	jets = map[[32]byte]jetFn{}
)

// jetFor is the jet of a law, or nil when the law has none. The answer is kept on the law: a law is looked up once, and the table is not changed after init.
func jetFor(l *Law) jetFn {
	if l.jetKnown {
		return l.jet
	}

	l.jetKnown = true

	if len(jets) == 0 {
		return nil
	}

	h, err := LawHash(l)
	if err != nil {
		return nil
	}

	l.jet = jets[h]

	return l.jet
}

func register(lawHash string, fn jetFn) {
	b, err := hex.DecodeString(lawHash)
	if err != nil || len(b) != 32 {
		panic("fast: a jet's hash is not 32 bytes of hex: " + lawHash)
	}

	var h [32]byte

	copy(h[:], b)

	jets[h] = fn
}

func init() {
	// stP (the checker): match st, St p -> p. Any other value is an error in the body, so it is left to the body.
	register("b3f7179f4bbb8eab72fca40836c377e63c856e3e621d7a5fda33ae6bd10b7f89", func(args []Value) (Value, bool) {
		if c, ok := args[0].(*Con); ok && c.Tag == 0 {
			return c.Payload, true
		}

		return nil, false
	})
}
