package vault

import (
	"errors"
	"strings"
	"testing"
)

func TestPassphraseOpensTheSameVault(t *testing.T) {
	vault, slots, _ := newTestVault(t)
	where := []byte("connection_secrets|c1|password")
	blob, _ := vault.Seal([]byte("hunter2"), where)

	if _, err := vault.AddPassphrase("Passphrase", []byte("short")); err == nil {
		t.Error("accepted a 5-character passphrase")
	}
	if _, err := vault.AddPassphrase("Passphrase", []byte("correct horse battery")); err != nil {
		t.Fatalf("AddPassphrase: %v", err)
	}

	// Another computer: same slots, no device key.
	elsewhere := New(slots, NewMemoryDeviceKey())
	if err := elsewhere.UnlockWithPassphrase([]byte("wrong horse battery")); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("wrong passphrase: err = %v, want ErrWrongKey", err)
	}
	if err := elsewhere.UnlockWithPassphrase([]byte("correct horse battery")); err != nil {
		t.Fatalf("UnlockWithPassphrase: %v", err)
	}
	if plaintext, err := elsewhere.Open(blob, where); err != nil || string(plaintext) != "hunter2" {
		t.Errorf("Open = %q, %v", plaintext, err)
	}
}

func TestRecoveryCodeOpensTheVaultHoweverItIsTyped(t *testing.T) {
	vault, slots, _ := newTestVault(t)

	code, info, err := vault.AddRecoveryCode()
	if err != nil {
		t.Fatalf("AddRecoveryCode: %v", err)
	}
	if info.Kind != KindRecovery {
		t.Errorf("kind = %q", info.Kind)
	}
	if groups := strings.Split(code, "-"); len(groups) != 8 {
		t.Errorf("code %q has %d groups, want 8", code, len(groups))
	}

	typed := strings.ToLower(strings.ReplaceAll(code, "-", " ")) + "\r\n"
	if err := New(slots, NewMemoryDeviceKey()).UnlockWithRecoveryCode(typed); err != nil {
		t.Errorf("UnlockWithRecoveryCode(%q): %v", typed, err)
	}
}

func TestAddingASlotNeedsAnUnlockedVault(t *testing.T) {
	vault, _, _ := newTestVault(t)
	vault.Lock()
	if _, err := vault.AddPassphrase("Passphrase", []byte("correct horse battery")); !errors.Is(err, ErrLocked) {
		t.Errorf("err = %v, want ErrLocked", err)
	}
}

func TestRemoveSlot(t *testing.T) {
	vault, _, device := newTestVault(t)

	infos, _ := vault.ListSlots()
	deviceSlot := infos[0].ID

	vault.Lock()
	if err := vault.RemoveSlot(deviceSlot); !errors.Is(err, ErrLocked) {
		t.Fatalf("removing a slot while locked: err = %v, want ErrLocked", err)
	}
	if err := vault.UnlockWithDevice(); err != nil {
		t.Fatal(err)
	}

	if err := vault.RemoveSlot(deviceSlot); !errors.Is(err, ErrLastSlot) {
		t.Fatalf("removing the only slot: err = %v, want ErrLastSlot", err)
	}

	if _, err := vault.AddPassphrase("Passphrase", []byte("correct horse battery")); err != nil {
		t.Fatal(err)
	}
	if err := vault.RemoveSlot(deviceSlot); err != nil {
		t.Fatalf("RemoveSlot: %v", err)
	}
	if _, err := device.Load(); !errors.Is(err, ErrNoDeviceKey) {
		t.Error("the device key outlived its slot")
	}
	if infos, _ := vault.ListSlots(); len(infos) != 1 || infos[0].Kind != KindPassphrase {
		t.Errorf("slots left = %+v", infos)
	}
}
