package store

import (
	"bytes"
	"errors"
	"testing"

	"mssh/internal/vault"
)

func TestVaultSlotsRoundTrip(t *testing.T) {
	s := openTest(t)

	slot := vault.Slot{
		ID:    "slot-1",
		Kind:  vault.KindPassphrase,
		Label: "Passphrase",
		KDF: vault.KDFParams{
			Algorithm: vault.AlgorithmArgon2id, Time: 3, MemoryKiB: 65536, Threads: 4,
			Salt: []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
		},
		WrappedDEK: []byte{0xde, 0xad, 0xbe, 0xef},
		CreatedAt:  1700000000,
	}
	if err := s.InsertVaultSlot(slot); err != nil {
		t.Fatalf("InsertVaultSlot: %v", err)
	}
	if err := s.TouchVaultSlot("slot-1", 1700000500); err != nil {
		t.Fatalf("TouchVaultSlot: %v", err)
	}

	slots, err := s.ListVaultSlots()
	if err != nil {
		t.Fatalf("ListVaultSlots: %v", err)
	}
	// From round 5 on, openTest initializes a vault, so there is a device slot too.
	var got vault.Slot
	for _, slot := range slots {
		if slot.ID == "slot-1" {
			got = slot
		}
	}
	if got.ID != "slot-1" || got.Kind != vault.KindPassphrase || got.LastUsedAt != 1700000500 ||
		!bytes.Equal(got.WrappedDEK, slot.WrappedDEK) || !bytes.Equal(got.KDF.Salt, slot.KDF.Salt) ||
		got.KDF.MemoryKiB != 65536 {
		t.Errorf("read back %+v", got)
	}

	if err := s.DeleteVaultSlot("slot-1"); err != nil {
		t.Fatalf("DeleteVaultSlot: %v", err)
	}
	if err := s.DeleteVaultSlot("slot-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting twice: err = %v, want ErrNotFound", err)
	}
}
