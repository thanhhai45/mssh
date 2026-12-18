package vault

// Kinds of slot.Each is one way to open the vault
const (
	KindDevice     = "device"
	KindPassphrase = "passphrase"
	KindRecovery   = "recovery"
)

// Slot is one copy of the data key, wrapped by one key encryption key.
//
// It holds nothing secret on its own: WrappedDEK is ciphertext, and the key
// that opens it is either typed by the user or kept outside the database.
type Slot struct {
	ID         string
	Kind       string
	Label      string
	KDF        KDFParams
	WrappedDEK []byte
	CreatedAt  int64
	LastUsedAt int64 // 0: never used to unlock
}

// SlotInfo is what may leave this package for the UI: no wrapped key, no salt.
type SlotInfo struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	CreatedAt  int64  `json:"createdAt"`
	LastUsedAt int64  `json:"lastUsedAt"`
}

func (slot Slot) Info() SlotInfo {
	return SlotInfo{
		ID: slot.ID, Kind: slot.Kind, Label: slot.Label,
		CreatedAt: slot.CreatedAt, LastUsedAt: slot.LastUsedAt,
	}
}

// SlotStore is where slots are kept. The store package implements it on the
// SQLite database; tests use a map. The vault never sees SQL.
type SlotStore interface {
	ListVaultSlots() ([]Slot, error)
	InsertVaultSlot(slot Slot) error
	DeleteVaultSlot(id string) error
	TouchVaultSlot(id string, at int64) error
}

// slotAssociated binds a wrapped key to its own slot. Copying the WrappedDEK
// of one slot into another row makes it fail to open, instead of silently
// turning one kind of key into another.
func slotAssociated(id string, kind string) []byte {
	return []byte("mssh/vault-slot|" + id + "|" + kind)
}
