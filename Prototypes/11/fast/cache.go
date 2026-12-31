package fast

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"io"
	"os"
	"path/filepath"
	"sync"

	"proto11/fast/machine"
)

type (
	// Cache is a folder of compiled files.
	Cache struct {
		Dir string
	}

	keyHash struct {
		hash.Hash
	}
)

// The cache (../../10/DESIGN.md). What is compiled is stored under a key made from the compiler and the texts it is made from (compile.go, runtests.go). An entry is bytes, after a checksum.

// cacheVersion changes when what an entry holds does; a change to the compiler changes the key by itself.
const cacheVersion = 6

// CompilerID is the hash of the running program, which holds the whole L3 compiler: its Go code, the seeds and the standard library. /proc/self/exe is the file that is running even when another has since been built at its path.
var CompilerID = sync.OnceValues(func() ([]byte, error) {
	f, err := os.Open("/proc/self/exe")
	if err != nil {
		path, pathErr := os.Executable()
		if pathErr != nil {
			return nil, pathErr
		}

		if f, err = os.Open(path); err != nil {
			return nil, err
		}
	}

	defer f.Close()

	h := sha256.New()
	_, err = io.Copy(h, f)

	return h.Sum(nil), err
})

func (h keyHash) String() string {
	return hex.EncodeToString(h.Sum(nil))
}

// add hashes a part with its length, so that no two lists of parts hash the same bytes.
func (h keyHash) add(part []byte) {
	h.Write(binary.AppendUvarint(nil, uint64(len(part))))
	h.Write(part)
}

func newKeyHash() keyHash {
	return {
		Hash: sha256.New(),
	}
}

// checksum is what an entry starts with: a hash of its key and its bytes, so that one that was cut short, changed or renamed is not read as another value.
func checksum(key string, b []byte) []byte {
	k := newKeyHash()

	k.add([]byte(key))
	k.add(b)

	return k.Sum(nil)
}

// get gives the entry under a key. An entry that is missing or damaged is compiled again.
func (c *Cache) get(key string) ([]byte, bool) {
	b, err := os.ReadFile(filepath.Join(c.Dir, key))
	if err != nil || len(b) < sha256.Size || !bytes.Equal(b[:sha256.Size], checksum(key, b[sha256.Size:])) {
		return nil, false
	}

	return b[sha256.Size:], true
}

// getValue and putValue are get and put of a value (valuefmt.go). One that cannot be read is compiled again.
func (c *Cache) getValue(key string) (machine.Value, bool) {
	b, ok := c.get(key)
	if !ok {
		return nil, false
	}

	v, err := decodeValue(b)

	return v, err == nil
}

func (c *Cache) putValue(key string, v machine.Value) {
	if b, err := encodeValue(v); err == nil {
		c.put(key, b)
	}
}

// put stores an entry. It is written elsewhere and renamed, so that no reader sees part of one. A cache that cannot be written only costs time, so errors are dropped.
func (c *Cache) put(key string, b []byte) {
	if os.MkdirAll(c.Dir, 0o700) != nil {
		return
	}

	f, err := os.CreateTemp(c.Dir, "tmp-*")
	if err != nil {
		return
	}

	_, err = f.Write(append(checksum(key, b), b...))

	if closeErr := f.Close(); err != nil || closeErr != nil || os.Rename(f.Name(), filepath.Join(c.Dir, key)) != nil {
		os.Remove(f.Name())
	}
}
