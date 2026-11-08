package vault

import (
	"crypto/rand"
	"errors"
	"fmt"

	"golang.org/x/crypto/chacha20poly1305"
)

// A sealed blob is laid out as
//
//	byte 0       format version
//	byte 1       algorithm
//	bytes 2..25  nonce, 24 bytes
//	bytes 26..   ciphertext, then the 16-byte Poly1305 tag
//
// The two header bytes let a later version change the algorithm and still
// read what this one wrote.

const (
	formatVersion1      byte = 0x01
	algorithmXChaCha20  byte = 0x01
	headerSize               = 2
	keySize                  = chacha20poly1305.KeySize
	nonceSize                = chacha20poly1305.NonceSizeX
	minimumSealedLength      = headerSize + nonceSize + chacha20poly1305.Overhead
)

// ErrCorrupt means a blob could not be opened: it was changed, it was sealed
// with another key, or it was sealed for another place (see associated data).
// The three are deliberately one error: telling them apart would tell an
// attacker which guess was closer.
var ErrCorrupt = errors.New("vault: sealed data is corrupt or does not belong here")

// sealWithKey encrypts plaintext under key and binds it to associated.
//
// associated is not encrypted and not stored. It must be given agian, byte for byte.
// to open the blob. The vault uses it to say whwre a secret lives, so a
// blob copied to another row no lower opens.
func sealWithKey(key []byte, plaintext []byte, associated []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("vault: create cipher: %w", err)
	}

	// One allocation for the whole blob: Seal 	appends into the spare capacity
	blob := make([]byte, headerSize+nonceSize, headerSize+nonceSize+len(plaintext)+aead.Overhead())
	blob[0] = formatVersion1
	blob[1] = algorithmXChaCha20

	nonce := blob[headerSize : headerSize+nonceSize]
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("vault: read random nonce: %w", err)
	}

	return aead.Seal(blob, nonce, plaintext, authenticated(blob[:headerSize], associated)), nil
}

// openWithKey reverses sealWithKey. It returns ErrCorrupt for anything that
// does not authenticate, and never a partial plaintext
func openWithKey(key []byte, blob []byte, associated []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("vault: create cipher: %w", err)
	}

	if len(blob) < minimumSealedLength {
		return nil, ErrCorrupt
	}
	if blob[0] != formatVersion1 || blob[1] != algorithmXChaCha20 {
		return nil, fmt.Errorf("%w: unknown format %d, algorithm %d", ErrCorrupt, blob[0], blob[1])
	}

	nonce := blob[headerSize : headerSize+nonceSize]
	ciphertext := blob[headerSize+nonceSize:]

	plaintext, err := aead.Open(nil, nonce, ciphertext, authenticated(blob[:headerSize], associated))
	if err != nil {
		return nil, ErrCorrupt
	}
	return plaintext, nil
}

// authenticated is the header followed by the caller's associated data. The
// header is authenticated too, so nobody can relabel a blob as another format.
func authenticated(header []byte, associated []byte) []byte {
	combined := make([]byte, 0, len(header)+len(associated))
	combined = append(combined, header...)
	return append(combined, associated...)
}

// randomKey returns a fresh 32-byte key from the operating system's CSPRNG
func randomKey() ([]byte, error) {
	key := make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("vault: read random key: %w", err)
	}
	return key, nil
}

// wipe overwrites a key in place, Go's garbage collector may already have
// copied it elsewhere, so this narrows the window rather than closing it.
func wipe(secret []byte) {
	clear(secret)
}
