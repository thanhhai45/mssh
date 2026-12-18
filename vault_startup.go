package main

import (
	"errors"
	"log"
	"path/filepath"

	"mssh/internal/store"
	"mssh/internal/vault"
)

// openVault returns the vault that encrypts every secret, unlocked when it can
// be, and attaches it to the store.
//
// The first start of a version with a vault creates one. Every start after
// that opens it with the device key. When the key is missing — deleted, or the
// database was copied from another computer — the app still starts: the vault
// stays locked, saved passwords read as errors and the password dialog asks
// for them, and nothing is lost until someone chooses to reset.
func openVault(st *store.Store, dbPath string) *vault.Vault {
	deviceKey := vault.NewFileDeviceKey(filepath.Join(filepath.Dir(dbPath), "device.key"))
	secretsVault := vault.New(st, deviceKey)

	initialized, err := secretsVault.Initialized()
	if err != nil {
		log.Fatalf("mssh: vault: %v", err)
	}

	hasDevice, err := secretsVault.HasDeviceSlot()
	if err != nil {
		log.Fatalf("mssh: vault: %v", err)
	}

	if !initialized {
		if err := secretsVault.Initialize(); err != nil {
			log.Fatalf("mssh: vault: create: %v", err)
		}
		log.Printf("mssh: vault: created")
	} else if !hasDevice {
		log.Printf("mssh: vault: locked, waiting for passphrase")
	} else if err := secretsVault.UnlockWithDevice(); err != nil {
		if errors.Is(err, vault.ErrNoDeviceKey) || errors.Is(err, vault.ErrWrongKey) {
			log.Printf("mssh: vault: stays locked: %v", err)
		} else {
			log.Fatalf("mssh: vault: %v", err)
		}
	}

	st.UseSealer(secretsVault)

	if !secretsVault.IsLocked() {
		if count, err := st.EncryptLegacySecrets(); err != nil {
			log.Printf("mssh: vault: encrypting saved secrets: %v", err)
		} else if count > 0 {
			log.Printf("mssh: vault: encrypted %d secret(s) saved by an earlier version", count)
		}
	}
	return secretsVault
}
