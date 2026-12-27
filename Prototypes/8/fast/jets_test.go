package fast

import (
	"encoding/hex"
	"testing"
)

// laws gives the hash of every law in a tree of forms, including the laws inside laws.
func laws(t *testing.T, n *Node, seen map[[32]byte]bool) {
	t.Helper()

	if n == nil {
		return
	}

	if n.Op == OpLit {
		if l, ok := n.Lit.(*Law); ok {
			h, err := LawHash(l)
			if err != nil {
				t.Fatal(err)
			}

			seen[h] = true

			laws(t, l.Body, seen)
		}
	}

	for _, k := range n.Kids {
		laws(t, k, seen)
	}

	laws(t, n.Else, seen)
}

// TestJetsAreUsed checks that every jet names a law of the current compiler (the seed's stages). A jet whose hash is no longer there is never used, and nothing else would fail.
func TestJetsAreUsed(t *testing.T) {
	stages, err := SeedStages()
	if err != nil {
		t.Fatal(err)
	}

	seen := map[[32]byte]bool{}

	for _, law := range stages {
		laws(t, law.Body, seen)
	}

	for h := range jets {
		if !seen[h] {
			t.Errorf("the jet for %s names no law of the compiler", hex.EncodeToString(h[:4]))
		}
	}
}
