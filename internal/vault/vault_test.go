package vault

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// newTestVault returns an initialized, unlocked vault, its slot store and its
// device key, with the cheap KDF so passphrase tests stay fast.
func newTestVault(t *testing.T) (*Vault, *memorySlots, *MemoryDeviceKey) {
	t.Helper()
	slots := &memorySlots{}
	device := NewMemoryDeviceKey()
	vault := New(slots, device)
	vault.kdf = fastKDF
	if err := vault.Initialize(); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	return vault, slots, device
}

func TestInitializeMakesOneDeviceSlotAndUnlocks(t *testing.T) {
	vault, slots, _ := newTestVault(t)

	if vault.IsLocked() {
		t.Error("locked straight after Initialize")
	}
	list, _ := slots.ListVaultSlots()
	if len(list) != 1 || list[0].Kind != KindDevice {
		t.Fatalf("slots = %+v, want one device slot", list)
	}
	if err := vault.Initialize(); !errors.Is(err, ErrAlreadyInitialized) {
		t.Errorf("second Initialize: err = %v, want ErrAlreadyInitialized", err)
	}
}

func TestSecretsSurviveLockAndUnlock(t *testing.T) {
	vault, slots, device := newTestVault(t)
	where := []byte("workspace_secrets|w1|aws_secret_access_key")

	blob, err := vault.Seal([]byte("wJalrXUtnFEMI"), where)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}

	vault.Lock()
	if _, err := vault.Open(blob, where); !errors.Is(err, ErrLocked) {
		t.Fatalf("Open while locked: err = %v, want ErrLocked", err)
	}
	if _, err := vault.Seal([]byte("x"), where); !errors.Is(err, ErrLocked) {
		t.Fatalf("Seal while locked: err = %v, want ErrLocked", err)
	}

	// A new Vault over the same slots and key: the app restarting.
	restarted := New(slots, device)
	if err := restarted.UnlockWithDevice(); err != nil {
		t.Fatalf("UnlockWithDevice: %v", err)
	}
	plaintext, err := restarted.Open(blob, where)
	if err != nil {
		t.Fatalf("Open after restart: %v", err)
	}
	if string(plaintext) != "wJalrXUtnFEMI" {
		t.Errorf("opened %q", plaintext)
	}
}

func TestUnlockWithoutTheDeviceKey(t *testing.T) {
	vault, slots, device := newTestVault(t)
	vault.Lock()
	_ = device.Delete()

	restarted := New(slots, device)
	if err := restarted.UnlockWithDevice(); !errors.Is(err, ErrNoDeviceKey) {
		t.Errorf("err = %v, want ErrNoDeviceKey", err)
	}
	if !restarted.IsLocked() {
		t.Error("unlocked without a key")
	}
}

func TestUnlockWithAnotherComputersKey(t *testing.T) {
	_, slots, _ := newTestVault(t)

	stranger := NewMemoryDeviceKey()
	key, _ := randomKey()
	_ = stranger.Save(key)

	if err := New(slots, stranger).UnlockWithDevice(); !errors.Is(err, ErrWrongKey) {
		t.Errorf("err = %v, want ErrWrongKey", err)
	}
}

func TestFileDeviceKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mssh", "device.key")
	file := NewFileDeviceKey(path)

	if _, err := file.Load(); !errors.Is(err, ErrNoDeviceKey) {
		t.Fatalf("Load before Save: err = %v, want ErrNoDeviceKey", err)
	}

	key, _ := randomKey()
	if err := file.Save(key); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := file.Load()
	if err != nil || string(loaded) != string(key) {
		t.Fatalf("Load = %x, %v; want what was saved", loaded, err)
	}

	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Errorf("device key mode = %o, want 600", mode)
		}
	}

	if err := os.WriteFile(path, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Load(); err == nil {
		t.Error("loaded a 5-byte key")
	}

	if err := file.Delete(); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := file.Delete(); err != nil {
		t.Errorf("second Delete: %v", err)
	}
}
