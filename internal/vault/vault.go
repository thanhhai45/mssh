// Package vault encrypts the secrets mssh keeps on disk.
//
// One random data key (the DEK) encrypts every secret. The DEK itself is
// stored only wrapped — encrypted — once per slot, each slot by a different
// key encryption key: a random key kept outside the database, a passphrase,
// a recovery code. Any one slot opens the vault; adding or removing a slot
// never re-encrypts a secret.
package vault

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

var (
	ErrLocked             = errors.New("vault is locked")
	ErrWrongKey           = errors.New("vault: that key does not open this vault")
	ErrAlreadyInitialized = errors.New("vault: already initialized")
	ErrLastSlot           = errors.New("vault: refusing to remove the last way to open it")
	ErrDeviceSlotExists   = errors.New("vault: this computer already has a device slot")
)

type Vault struct {
	mutex  sync.RWMutex
	slots  SlotStore
	device DeviceKeyStore
	dek    []byte // nil while locked

	kdf   KDFParams // what new passphrase and recovery slots use
	now   func() int64
	newID func() string
}

func New(slots SlotStore, device DeviceKeyStore) *Vault {
	return &Vault{
		slots:  slots,
		device: device,
		kdf:    DefaultKDF,
		now:    func() int64 { return time.Now().Unix() },
		newID:  uuid.NewString,
	}
}

// Initialized reports whether a data key exists yet.
func (vault *Vault) Initialized() (bool, error) {
	slots, err := vault.slots.ListVaultSlots()
	if err != nil {
		return false, err
	}
	return len(slots) > 0, nil
}

// Initialize makes the data key and its first slot, a device slot, and leaves
// the vault unlocked. It runs once, on a database that has no slots.
func (vault *Vault) Initialize() error {
	vault.mutex.Lock()
	defer vault.mutex.Unlock()

	existing, err := vault.slots.ListVaultSlots()
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return ErrAlreadyInitialized
	}

	dek, err := randomKey()
	if err != nil {
		return err
	}
	if _, err := vault.addDeviceSlotLocked(dek); err != nil {
		wipe(dek)
		return err
	}

	vault.dek = dek
	return nil
}

// UnlockWithDevice opens the vault with the key kept on this computer.
func (vault *Vault) UnlockWithDevice() error {
	deviceKey, err := vault.device.Load()
	if err != nil {
		return err
	}
	defer wipe(deviceKey)

	return vault.unlock(KindDevice, func(Slot) ([]byte, error) {
		return append([]byte(nil), deviceKey...), nil
	})
}

// unlock tries every slot of one kind. keyFor derives that slot's key
// encryption key; unlock wipes it after use.
func (vault *Vault) unlock(kind string, keyFor func(Slot) ([]byte, error)) error {
	vault.mutex.Lock()
	defer vault.mutex.Unlock()

	if vault.dek != nil {
		return nil
	}

	dek, slot, err := vault.findSlotKey(kind, keyFor)
	if err != nil {
		return err
	}

	vault.dek = dek
	// Losing the timestamp is not worth failing an unlock over.
	_ = vault.slots.TouchVaultSlot(slot.ID, vault.now())
	return nil
}

func (vault *Vault) findSlotKey(kind string, keyFor func(Slot) ([]byte, error)) ([]byte, Slot, error) {
	slots, err := vault.slots.ListVaultSlots()
	if err != nil {
		return nil, Slot{}, err
	}

	tried := false
	for _, slot := range slots {
		if slot.Kind != kind {
			continue
		}
		tried = true

		kek, err := keyFor(slot)
		if err != nil {
			return nil, Slot{}, err
		}
		dek, err := openWithKey(kek, slot.WrappedDEK, slotAssociated(slot.ID, slot.Kind))
		wipe(kek)
		if errors.Is(err, ErrCorrupt) {
			continue // another slot of the same kind may match
		}
		if err != nil {
			return nil, Slot{}, err
		}
		return dek, slot, nil
	}

	if !tried {
		return nil, Slot{}, fmt.Errorf("%w: there is no %s slot", ErrWrongKey, kind)
	}
	return nil, Slot{}, ErrWrongKey
}

func (vault *Vault) addDeviceSlotLocked(dek []byte) (Slot, error) {
	deviceKey, err := randomKey()
	if err != nil {
		return Slot{}, err
	}
	defer wipe(deviceKey)

	if err := vault.device.Save(deviceKey); err != nil {
		return Slot{}, err
	}
	return vault.addSlotLocked(dek, KindDevice, "This computer", KDFParams{Algorithm: AlgorithmNone}, deviceKey)
}

func (vault *Vault) hasSlotKind(kind string) (bool, error) {
	slots, err := vault.slots.ListVaultSlots()
	if err != nil {
		return false, err
	}
	for _, slot := range slots {
		if slot.Kind == kind {
			return true, nil
		}
	}
	return false, nil
}

// Lock forgets the data key. Every Seal and Open fails until the next unlock.
func (vault *Vault) Lock() {
	vault.mutex.Lock()
	defer vault.mutex.Unlock()
	wipe(vault.dek)
	vault.dek = nil
}

func (vault *Vault) IsLocked() bool {
	vault.mutex.RLock()
	defer vault.mutex.RUnlock()
	return vault.dek == nil
}

// Seal encrypts plaintext with the data key. associated says where the result
// will be stored; the same bytes must be given to Open.
func (vault *Vault) Seal(plaintext []byte, associated []byte) ([]byte, error) {
	vault.mutex.RLock()
	defer vault.mutex.RUnlock()
	if vault.dek == nil {
		return nil, ErrLocked
	}
	return sealWithKey(vault.dek, plaintext, associated)
}

func (vault *Vault) Open(blob []byte, associated []byte) ([]byte, error) {
	vault.mutex.RLock()
	defer vault.mutex.RUnlock()
	if vault.dek == nil {
		return nil, ErrLocked
	}
	return openWithKey(vault.dek, blob, associated)
}

// addSlotLocked wraps dek with kek into a new slot and stores it. The caller
// holds the mutex.
func (vault *Vault) addSlotLocked(dek []byte, kind string, label string, params KDFParams, kek []byte) (Slot, error) {
	slot := Slot{
		ID:        vault.newID(),
		Kind:      kind,
		Label:     label,
		KDF:       params,
		CreatedAt: vault.now(),
	}
	wrapped, err := sealWithKey(kek, dek, slotAssociated(slot.ID, slot.Kind))
	if err != nil {
		return Slot{}, err
	}
	slot.WrappedDEK = wrapped
	if err := vault.slots.InsertVaultSlot(slot); err != nil {
		return Slot{}, err
	}
	return slot, nil
}
