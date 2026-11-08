package vault

import (
	"crypto/rand"
	"fmt"
	"runtime/debug"

	"golang.org/x/crypto/argon2"
)

const (
	// AlgorithmArgon2id derives a key from something a person types.
	AlgorithmArgon2id = "argon2id"
	// AlgorithmNone means the slot's secret already is a random 32-byte key,
	// so there is nothing to stretch. Used by the device slot.
	AlgorithmNone = "none"
	saltSize      = 16
)

// KDFParams records how a slot's ket was derived, next to the slot, so the
// cast can be raised later without breaking slots made before
type KDFParams struct {
	Algorithm string `json:"alg"`
	Time      uint32 `json:"t,omitempty"`
	MemoryKiB uint32 `json:"m,omitempty"`
	Threads   uint8  `json:"p,omitempty"`
	Salt      []byte `json:"salt,omitempty"` // encoding/json writes []byte as base64
}

// DefaultKDF is what a new passphrase or recovery slot gets: RFC 9106's
// setting for machines short on memory, about 0.05 s and 64 MiB on an M2.
// The memory is the point: it is what makes guessing on a GPU expensive.
var DefaultKDF = KDFParams{
	Algorithm: AlgorithmArgon2id,
	Time:      3,
	MemoryKiB: 64 * 1024,
	Threads:   4,
}

// Limits on parameters read back from the database. Anyone who can edit the
// file could otherwise ask for 4 TiB and make every unlock crash the app.
const (
	maximumTime      = 20
	maximumMemoryKiB = 2 * 1024 * 1024 // 2 GiB
)

// withFreshSalt returns a copy of base carrying a new randow salt. every slot
// gets its own salt, so two slots with the same passphrase still derive
// different keys.
func withFreshSalt(base KDFParams) (KDFParams, error) {
	params := base
	params.Salt = make([]byte, saltSize)
	if _, err := rand.Read(params.Salt); err != nil {
		return KDFParams{}, fmt.Errorf("vault: read random salt: %w", err)
	}
	return params, nil
}

// deriveKey turns a typed secret into a 32-byte key encryption key.
func deriveKey(secret []byte, params KDFParams) ([]byte, error) {
	if params.Algorithm != AlgorithmArgon2id {
		return nil, fmt.Errorf("vault: cannot derive with %q", params.Algorithm)
	}
	if len(params.Salt) < saltSize {
		return nil, fmt.Errorf("vault: salt is %d bytes, want at least %d", len(params.Salt), saltSize)
	}
	// argon2.IDKey panics on a zero time or thread count, so they are checked
	// here, where a bad value becomes an error instead of a crash.
	if params.Time < 1 || params.Time > maximumTime ||
		params.MemoryKiB < 8*uint32(params.Threads) || params.MemoryKiB > maximumMemoryKiB ||
		params.Threads < 1 {
		return nil, fmt.Errorf("vault: argon2id parameters out of range: t=%d m=%d p=%d", params.Time, params.MemoryKiB, params.Threads)
	}

	key := argon2.IDKey(secret, params.Salt, params.Time, params.MemoryKiB, params.Threads, keySize)
	// Argon2 has just used MemoryKiB of scratch memory. Give it back to the
	// operating system nowl otherwise the process keeps it for minutes.
	debug.FreeOSMemory()
	return key, nil
}
