package vault

import (
	"crypto/rand"
	"encoding/base32"
	"fmt"
	"strings"
	"unicode"
)

const (
	minimumPassphraseLength = 12
	recoveryCodeBytes       = 20 // 160 bits: 32 base32 characters, no padding
	recoveryGroupSize       = 4
)

// AddPassphrase adds a slot opened by a passphrase. The vault must be unlocked:
// a new slot wraps the data key, and only an unlocked vault has it.
func (vault *Vault) AddPassphrase(label string, passphrase []byte) (SlotInfo, error) {
	if len([]rune(string(passphrase))) < minimumPassphraseLength {
		return SlotInfo{}, fmt.Errorf("vault: a passphrase needs at least %d characters", minimumPassphraseLength)
	}
	return vault.addTypedSlot(KindPassphrase, label, passphrase)
}

// UnlockWithPassphrase tries the passphrase against every passphrase slot.
func (vault *Vault) UnlockWithPassphrase(passphrase []byte) error {
	return vault.unlock(KindPassphrase, func(slot Slot) ([]byte, error) {
		return deriveKey(passphrase, slot.KDF)
	})
}

func (vault *Vault) CheckPassphrase(passphrase []byte) error {
	vault.mutex.RLock()
	defer vault.mutex.RUnlock()

	dek, _, err := vault.findSlotKey(KindPassphrase, func(slot Slot) ([]byte, error) {
		return deriveKey(passphrase, slot.KDF)
	})
	if err != nil {
		return err
	}
	wipe(dek)
	return nil
}

// AddRecoveryCode makes a random recovery code and a slot it opens. The code
// is returned once, to be shown once; the vault keeps no copy of it.
func (vault *Vault) AddRecoveryCode() (string, SlotInfo, error) {
	raw := make([]byte, recoveryCodeBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", SlotInfo{}, fmt.Errorf("vault: read random recovery code: %w", err)
	}
	compact := base32.StdEncoding.EncodeToString(raw)
	wipe(raw)

	info, err := vault.addTypedSlot(KindRecovery, "Recovery code", []byte(compact))
	if err != nil {
		return "", SlotInfo{}, err
	}
	return groupRecoveryCode(compact), info, nil
}

// UnlockWithRecoveryCode accepts the code however it was copied down: any
// case, with or without dashes and spaces.
func (vault *Vault) UnlockWithRecoveryCode(code string) error {
	compact := []byte(normalizeRecoveryCode(code))
	defer wipe(compact)
	return vault.unlock(KindRecovery, func(slot Slot) ([]byte, error) {
		return deriveKey(compact, slot.KDF)
	})
}

// ListSlots describes every slot without the wrapped key or the salt.
func (vault *Vault) ListSlots() ([]SlotInfo, error) {
	slots, err := vault.slots.ListVaultSlots()
	if err != nil {
		return nil, err
	}
	infos := make([]SlotInfo, 0, len(slots))
	for _, slot := range slots {
		infos = append(infos, slot.Info())
	}
	return infos, nil
}

func (vault *Vault) AddDeviceSlot() (SlotInfo, error) {
	vault.mutex.Lock()
	defer vault.mutex.Unlock()

	if vault.dek == nil {
		return SlotInfo{}, ErrLocked
	}
	exists, err := vault.hasSlotKind(KindDevice)
	if err != nil {
		return SlotInfo{}, err
	}
	if exists {
		return SlotInfo{}, ErrDeviceSlotExists
	}

	slot, err := vault.addDeviceSlotLocked(vault.dek)
	if err != nil {
		return SlotInfo{}, err
	}
	return slot.Info(), nil
}

func (vault *Vault) HasDeviceSlot() (bool, error) {
	vault.mutex.RLock()
	defer vault.mutex.RUnlock()
	return vault.hasSlotKind(KindDevice)
}

// RemoveSlot deletes one way of opening the vault, never the last one: with no
// slot left, the data key and every secret would be gone for good. Removing
// the device slot also deletes the device key, which opened nothing else.
//
// Only an unlocked vault may lose a slot: whoever sits at a locked app must
// not be able to take away the owner's ways back in.
func (vault *Vault) RemoveSlot(id string) error {
	vault.mutex.Lock()
	defer vault.mutex.Unlock()

	if vault.dek == nil {
		return ErrLocked
	}
	slots, err := vault.slots.ListVaultSlots()
	if err != nil {
		return err
	}
	var target *Slot
	for index := range slots {
		if slots[index].ID == id {
			target = &slots[index]
		}
	}
	if target == nil {
		return fmt.Errorf("vault: no slot %s", id)
	}
	if len(slots) == 1 {
		return ErrLastSlot
	}

	if err := vault.slots.DeleteVaultSlot(id); err != nil {
		return err
	}
	if target.Kind == KindDevice {
		return vault.device.Delete()
	}
	return nil
}

// addTypedSlot derives a key from secret with a fresh salt and wraps the data
// key with it.
func (vault *Vault) addTypedSlot(kind string, label string, secret []byte) (SlotInfo, error) {
	vault.mutex.Lock()
	defer vault.mutex.Unlock()

	if vault.dek == nil {
		return SlotInfo{}, ErrLocked
	}
	params, err := withFreshSalt(vault.kdf)
	if err != nil {
		return SlotInfo{}, err
	}
	kek, err := deriveKey(secret, params)
	if err != nil {
		return SlotInfo{}, err
	}
	defer wipe(kek)

	slot, err := vault.addSlotLocked(vault.dek, kind, label, params, kek)
	if err != nil {
		return SlotInfo{}, err
	}
	return slot.Info(), nil
}

// groupRecoveryCode writes ABCDEFGH… as ABCD-EFGH-…, easier to copy by hand.
func groupRecoveryCode(compact string) string {
	var groups []string
	for start := 0; start < len(compact); start += recoveryGroupSize {
		end := min(start+recoveryGroupSize, len(compact))
		groups = append(groups, compact[start:end])
	}
	return strings.Join(groups, "-")
}

func normalizeRecoveryCode(code string) string {
	code = strings.ToUpper(code)
	return strings.Map(func(character rune) rune {
		// Any white space, \r included: a code pasted from a Windows file
		// ends in \r\n.
		if character == '-' || unicode.IsSpace(character) {
			return -1 // drop it
		}
		return character
	}, code)
}
