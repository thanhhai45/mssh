package vault

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// ErrNoDeviceKey means this computer has no device key: it was deleted, or
// the database was copied here from another machine.
var ErrNoDeviceKey = errors.New("vault: this computer has no device key")

// DeviceKeyStore keeps the random key behind the device slot, somewhere other
// than the database
type DeviceKeyStore interface {
	Load() ([]byte, error)
	Save(key []byte) error
	Delete() error
}

// FileDeviceKey keeps the device key in a file readable by its owner only
type FileDeviceKey struct {
	path string
}

func NewFileDeviceKey(path string) FileDeviceKey {
	return FileDeviceKey{path: path}
}

func (file FileDeviceKey) Load() ([]byte, error) {
	key, err := os.ReadFile(file.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoDeviceKey
	}
	if err != nil {
		return nil, fmt.Errorf("vault: read device key: %w", err)
	}
	if len(key) != keySize {
		wipe(key)
		return nil, fmt.Errorf("vault: device key at %s is %d bytes, want %d", file.path, len(key), keySize)
	}

	return key, nil
}

// Save writes the key to a temporary file and renames it into place, so a
// crash half way leaves the old key or the new one, never half of one.
func (file FileDeviceKey) Save(key []byte) error {
	if len(key) != keySize {
		return fmt.Errorf("vault: device key must be %d bytes", keySize)
	}
	directory := filepath.Dir(file.path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("vault: create key directory: %w", err)
	}

	temporary, err := os.CreateTemp(directory, ".device-key-*")
	if err != nil {
		return fmt.Errorf("vault: create device key: %w", err)
	}

	temporaryPath := temporary.Name()
	// Removing after a successful rename fails harmlessly: the name is gone.
	defer func() { _ = os.Remove(temporaryPath) }()

	// CreateTemp already makes the file 0600; saying so agin keeps that true
	// if it ever changes
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("vault: restrict device key: %w", err)
	}
	if _, err := temporary.Write(key); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("vault: write device key: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("vault: flush device key: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("vault: close device key: %w", err)
	}
	if err := os.Rename(temporaryPath, file.path); err != nil {
		return fmt.Errorf("vault: put device key in place: %w", err)
	}
	return nil
}

func (file FileDeviceKey) Delete() error {
	err := os.Remove(file.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("vault: delete device key: %w", err)
	}
	return nil
}

// MemoryDeviceKey keeps the device key in memory, for tests.
type MemoryDeviceKey struct {
	mutex sync.Mutex
	key   []byte
}

func NewMemoryDeviceKey() *MemoryDeviceKey { return &MemoryDeviceKey{} }

func (memory *MemoryDeviceKey) Load() ([]byte, error) {
	memory.mutex.Lock()
	defer memory.mutex.Unlock()
	if memory.key == nil {
		return nil, ErrNoDeviceKey
	}
	return append([]byte(nil), memory.key...), nil
}

func (memory *MemoryDeviceKey) Save(key []byte) error {
	memory.mutex.Lock()
	defer memory.mutex.Unlock()
	memory.key = append([]byte(nil), key...)
	return nil
}

func (memory *MemoryDeviceKey) Delete() error {
	memory.mutex.Lock()
	defer memory.mutex.Unlock()
	memory.key = nil
	return nil
}
