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

// The module cache (../../10/DESIGN.md). A compiled file is stored under a key made from the compiler, the file's text, and the interfaces of its imports, not their code: an edit to a body compiles one file again, and an edit to a type also compiles the files that import it. An entry is a value in the machine's binary format.

// cacheVersion changes when the pipeline or what an entry holds does; a change to the stages changes the key by itself.
const cacheVersion = 4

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

func (h keyHash) value(v Value) error {
	b, err := EncodeValue(v)

	h.add(b)

	return err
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
func (c *Cache) get(key string) (Value, bool) {
	b, err := os.ReadFile(filepath.Join(c.Dir, key))
	if err != nil || len(b) < sha256.Size || !bytes.Equal(b[:sha256.Size], checksum(key, b[sha256.Size:])) {
		return nil, false
	}

	v, err := DecodeValue(b[sha256.Size:])

	return v, err == nil
}

// put stores an entry. It is written elsewhere and renamed, so that no reader sees part of one. A cache that cannot be written only costs time, so errors are dropped.
func (c *Cache) put(key string, v Value) {
	b, err := EncodeValue(v)
	if err != nil || os.MkdirAll(c.Dir, 0o700) != nil {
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
