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

func TestCheckPassphraseLeavesTheVaultAsItWas(t *testing.T) {
	vault, _, _ := newTestVault(t)

	if err := vault.CheckPassphrase([]byte("correct horse battery")); !errors.Is(err, ErrWrongKey) {
		t.Errorf("no passphrase slot yet: err = %v, want ErrWrongKey", err)
	}
	if _, err := vault.AddPassphrase("Passphrase", []byte("correct horse battery")); err != nil {
		t.Fatal(err)
	}

	for _, locked := range []bool{false, true} {
		if locked {
			vault.Lock()
		}
		if err := vault.CheckPassphrase([]byte("wrong horse battery")); !errors.Is(err, ErrWrongKey) {
			t.Errorf("locked=%v, wrong passphrase: err = %v, want ErrWrongKey", locked, err)
		}
		if err := vault.CheckPassphrase([]byte("correct horse battery")); err != nil {
			t.Errorf("locked=%v, right passphrase: %v", locked, err)
		}
		if vault.IsLocked() != locked {
			t.Errorf("locked=%v: IsLocked became %v", locked, vault.IsLocked())
		}
	}

	infos, _ := vault.ListSlots()
	for _, info := range infos {
		if info.Kind == KindPassphrase && info.LastUsedAt != 0 {
			t.Error("CheckPassphrase marked the slot as used")
		}
	}
}

func TestAddDeviceSlot(t *testing.T) {
	vault, _, _ := newTestVault(t)

	if _, err := vault.AddDeviceSlot(); !errors.Is(err, ErrDeviceSlotExists) {
		t.Fatalf("second device slot: err = %v, want ErrDeviceSlotExists", err)
	}

	infos, _ := vault.ListSlots()
	if _, err := vault.AddPassphrase("Passphrase", []byte("correct horse battery")); err != nil {
		t.Fatal(err)
	}
	if err := vault.RemoveSlot(infos[0].ID); err != nil {
		t.Fatal(err)
	}
	if has, err := vault.HasDeviceSlot(); err != nil || has {
		t.Fatalf("HasDeviceSlot after removing it = %v, %v", has, err)
	}

	vault.Lock()
	if _, err := vault.AddDeviceSlot(); !errors.Is(err, ErrLocked) {
		t.Fatalf("while locked: err = %v, want ErrLocked", err)
	}
	if err := vault.UnlockWithPassphrase([]byte("correct horse battery")); err != nil {
		t.Fatal(err)
	}

	info, err := vault.AddDeviceSlot()
	if err != nil {
		t.Fatalf("AddDeviceSlot: %v", err)
	}
	if info.Kind != KindDevice {
		t.Errorf("kind = %q", info.Kind)
	}
	if has, err := vault.HasDeviceSlot(); err != nil || !has {
		t.Fatalf("HasDeviceSlot = %v, %v", has, err)
	}

	vault.Lock()
	if err := vault.UnlockWithDevice(); err != nil {
		t.Errorf("UnlockWithDevice with the new slot: %v", err)
	}
}

func TestTurningAppLockOnAndOff(t *testing.T) {
	vault, _, _ := newTestVault(t)
	where := []byte("connection_secrets|c1|password")
	blob, err := vault.Seal([]byte("hunter2"), where)
	if err != nil {
		t.Fatal(err)
	}

	passphrase, err := vault.AddPassphrase("Passphrase", []byte("correct horse battery"))
	if err != nil {
		t.Fatal(err)
	}
	_, recovery, err := vault.AddRecoveryCode()
	if err != nil {
		t.Fatal(err)
	}
	infos, _ := vault.ListSlots()
	for _, info := range infos {
		if info.Kind == KindDevice {
			if err := vault.RemoveSlot(info.ID); err != nil {
				t.Fatal(err)
			}
		}
	}

	vault.Lock()
	if err := vault.UnlockWithDevice(); err == nil {
		t.Fatal("the device key still opens the vault after app lock was turned on")
	}
	if err := vault.UnlockWithPassphrase([]byte("correct horse battery")); err != nil {
		t.Fatal(err)
	}

	if _, err := vault.AddDeviceSlot(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{passphrase.ID, recovery.ID} {
		if err := vault.RemoveSlot(id); err != nil {
			t.Fatal(err)
		}
	}

	vault.Lock()
	if err := vault.UnlockWithDevice(); err != nil {
		t.Fatalf("UnlockWithDevice after app lock was turned off: %v", err)
	}
	if plaintext, err := vault.Open(blob, where); err != nil || string(plaintext) != "hunter2" {
		t.Errorf("Open = %q, %v", plaintext, err)
	}
	if infos, _ := vault.ListSlots(); len(infos) != 1 || infos[0].Kind != KindDevice {
		t.Errorf("slots left = %+v", infos)
	}
}
