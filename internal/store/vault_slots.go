package store

import (
	"encoding/json"
	"fmt"

	"mssh/internal/vault"
)

// The store keeps the vault's slots; the vault decides what they mean.
var _ vault.SlotStore = (*Store)(nil)

func (s *Store) ListVaultSlots() ([]vault.Slot, error) {
	rows, err := s.db.Query(`
		SELECT id, kind, label, kdf_params, wrapped_dek, created_at, last_used_at
		FROM vault_key_slots ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("list vault slots: %w", err)
	}
	defer rows.Close()

	var slots []vault.Slot
	for rows.Next() {
		var slot vault.Slot
		var kdfJSON string
		if err := rows.Scan(&slot.ID, &slot.Kind, &slot.Label, &kdfJSON,
			&slot.WrappedDEK, &slot.CreatedAt, &slot.LastUsedAt); err != nil {
			return nil, fmt.Errorf("read vault slot: %w", err)
		}
		if err := json.Unmarshal([]byte(kdfJSON), &slot.KDF); err != nil {
			return nil, fmt.Errorf("vault slot %s: kdf_params: %w", slot.ID, err)
		}
		slots = append(slots, slot)
	}
	return slots, rows.Err()
}

func (s *Store) InsertVaultSlot(slot vault.Slot) error {
	kdfJSON, err := json.Marshal(slot.KDF)
	if err != nil {
		return fmt.Errorf("encode kdf_params: %w", err)
	}
	if _, err := s.db.Exec(`
		INSERT INTO vault_key_slots (id, kind, label, kdf_params, wrapped_dek, created_at, last_used_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		slot.ID, slot.Kind, slot.Label, string(kdfJSON), slot.WrappedDEK, slot.CreatedAt, slot.LastUsedAt,
	); err != nil {
		return fmt.Errorf("insert vault slot: %w", err)
	}
	return nil
}

func (s *Store) DeleteVaultSlot(id string) error {
	result, err := s.db.Exec(`DELETE FROM vault_key_slots WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete vault slot: %w", err)
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return fmt.Errorf("vault slot %s: %w", id, ErrNotFound)
	}
	return nil
}

func (s *Store) TouchVaultSlot(id string, at int64) error {
	if _, err := s.db.Exec(`UPDATE vault_key_slots SET last_used_at = ? WHERE id = ?`, at, id); err != nil {
		return fmt.Errorf("touch vault slot: %w", err)
	}
	return nil
}
