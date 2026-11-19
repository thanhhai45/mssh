package store

import (
	"database/sql"
	"errors"
	"fmt"
	"mssh/internal/secrets"
	"strings"
)

// Sealer encrypts and decrypts secrets. *vault.Vault is the one in use; the
// store only needs these two methods, and knows nothing about keys.
type Sealer interface {
	Seal(plaintext []byte, associated []byte) ([]byte, error)
	Open(blob []byte, associated []byte) ([]byte, error)
}

// ErrNoSealer means UseSealer was never called. Reading or writing a secret
// without one would mean plain text, so it is an error instead.
var ErrNoSealer = errors.New("store: no sealer attached, secrets are unavailable")

// UseSealer attaches the vault. main calls it once, before anything reads a
// secret, which is why the field needs no mutex.
func (s *Store) UseSealer(sealer Sealer) {
	s.sealer = sealer
}

// Names a secret is stored under. Constants rather than string literals at
// each call site: a typo would store a secret that nothing ever reads back,
// with no error anywhere - the 'keydow' bug, in the database this time.
const (
	SecretConnectionPassword = "password"
	SecretAWSSecretAccessKey = "aws_secret_access_key"
	SecretAWSSessionToken    = "aws_session_token"
)

// secretTable names one of the two secret tables and the column saying whose
// secret each row is.
type secretTable struct {
	name        string
	ownerColumn string
}

// These are the only two values secretTable ever takes. The helper below
// paste them into SQL, which is safe precisely because they are constants and
// never come from input.
var (
	connectionSecrets = secretTable{name: "connection_secrets", ownerColumn: "connection_id"}
	workspaceSecrets  = secretTable{name: "workspace_secrets", ownerColumn: "workspace_id"}
)

// secretAssociated names where a secret lives. Sealed with it, a secret
// copied to another row — another connection, another name — fails to open.
func secretAssociated(table secretTable, ownerID string, name string) []byte {
	return []byte(table.name + "|" + ownerID + "|" + name)
}

func (s *Store) getSecret(table secretTable, ownerID string, name string) (string, error) {
	if s.sealer == nil {
		return "", ErrNoSealer
	}

	var ciphertext []byte
	err := s.db.QueryRow(
		`SELECT ciphertext FROM `+table.name+
			` WHERE `+table.ownerColumn+` = ? AND name = ?`,
		ownerID, name,
	).Scan(&ciphertext)

	if errors.Is(err, sql.ErrNoRows) {
		// The owner and the name, never the value: an error is the most
		// likely thing in this program to end up in a log.
		return "", fmt.Errorf("%s %q of %s: %w", table.name, name, ownerID, ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("read secret: %w", err)
	}
	if ciphertext == nil {
		// A row from before 007 that EncryptLegacySecrets has not reached.
		return "", fmt.Errorf("%s %q of %s is not encrypted yet", table.name, name, ownerID)
	}

	plaintext, err := s.sealer.Open(ciphertext, secretAssociated(table, ownerID, name))
	if err != nil {
		return "", fmt.Errorf("%s %q of %s: %w", table.name, name, ownerID, err)
	}
	value := string(plaintext)
	clear(plaintext)
	return value, nil
}

func (s *Store) setSecret(table secretTable, ownerID string, name string, value string) error {
	if strings.TrimSpace(ownerID) == "" {
		return fmt.Errorf("owner id must not be empty")
	}
	if value == "" {
		// Storing "" would make Has say yes to a secret that is not there.
		// To remove a secret, call deleteSecret.
		return fmt.Errorf("refusing to store an empty secret")
	}
	if s.sealer == nil {
		return ErrNoSealer
	}

	ciphertext, err := s.sealer.Seal([]byte(value), secretAssociated(table, ownerID, name))
	if err != nil {
		return fmt.Errorf("seal secret: %w", err)
	}

	// value is written as '' and never holds anything again; see 007.
	_, err = s.db.Exec(
		`INSERT INTO `+table.name+` (`+table.ownerColumn+`, name, value, ciphertext, updated_at)
			VALUES (?, ?, '', ?, ?) ON CONFLICT(`+table.ownerColumn+`,name)
			DO UPDATE SET value = '', ciphertext = excluded.ciphertext, updated_at = excluded.updated_at`,
		ownerID, name, ciphertext, s.now(),
	)
	if err != nil {
		return fmt.Errorf("write secret: %w", err)
	}
	return nil
}

// deleteSecret is idempotent: removing something already absent is not an
// error, because the caller wanted it gone and it is.
func (s *Store) deleteSecret(table secretTable, ownerID string, name string) error {
	if _, err := s.db.Exec(
		`DELETE FROM `+table.name+` WHERE `+table.ownerColumn+` = ? AND name = ?`,
		ownerID, name,
	); err != nil {
		return fmt.Errorf("delete secret: %w", err)
	}
	return nil
}

func (s *Store) hasSecret(table secretTable, ownerID string, name string) bool {
	var exists bool
	err := s.db.QueryRow(
		`SELECT EXISTS(SELECT 1 FROM `+table.name+
			` WHERE `+table.ownerColumn+` = ? AND name = ?)`,
		ownerID, name,
	).Scan(&exists)
	return err == nil && exists
}

/* ---------------- workspace secrets ---------------- */

func (s *Store) GetWorkspaceSecret(workspaceID, name string) (string, error) {
	return s.getSecret(workspaceSecrets, workspaceID, name)
}

func (s *Store) SetWorkspaceSecret(workspaceID, name, value string) error {
	return s.setSecret(workspaceSecrets, workspaceID, name, value)
}

func (s *Store) DeleteWorkspaceSecret(workspaceID, name string) error {
	return s.deleteSecret(workspaceSecrets, workspaceID, name)
}

func (s *Store) HasWorkspaceSecret(workspaceID, name string) bool {
	return s.hasSecret(workspaceSecrets, workspaceID, name)
}

/*-------------------connection passwords, as a secrets.Vault------------------------*/

// ConnectionPasswords present connection_secrets through the secrets.Vault
// interface, so app.go goes on calling Get, Set, Delete and Has exactly as it
// did when the passwords lived in the keychain. Only main.go knows the backend changed
type ConnectionPasswords struct {
	store *Store
}

// Compile-time check, reported here rather than at the call site in main.go.
var _ secrets.Vault = ConnectionPasswords{}

func (s *Store) ConnectionPasswords() ConnectionPasswords {
	return ConnectionPasswords{store: s}
}

func (passwords ConnectionPasswords) Get(connectionID string) (string, error) {
	value, err := passwords.store.getSecret(connectionSecrets, connectionID, SecretConnectionPassword)

	if errors.Is(err, ErrNotFound) {
		// The vault contract promises secrets.ErrNotFound. store.ErrNotFound is
		// a different value, and errors.Is never matches one to the other.
		return "", fmt.Errorf("connection %s: %w", connectionID, secrets.ErrNotFound)
	}
	return value, err
}

func (passwords ConnectionPasswords) Set(connectionID, password string) error {
	return passwords.store.setSecret(
		connectionSecrets, connectionID, SecretConnectionPassword, password)
}

func (passwords ConnectionPasswords) Delete(connectionID string) error {
	return passwords.store.deleteSecret(
		connectionSecrets, connectionID, SecretConnectionPassword)
}

func (passwords ConnectionPasswords) Has(connectionID string) bool {
	return passwords.store.hasSecret(
		connectionSecrets, connectionID, SecretConnectionPassword)
}
