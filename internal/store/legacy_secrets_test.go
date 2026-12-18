package store

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The point of 007: after the first start, the password is nowhere in the
// files on disk — not in the database, not in its write-ahead log.
func TestLegacySecretsLeaveNoPlainTextOnDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	s := openTestAt(t, path)
	workspace, connection := newConnection(t, s)

	// Write the way a version before 007 did: plain text, no ciphertext.
	const password = "correct-horse-battery-staple-1966"
	const awsSecret = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
	if _, err := s.db.Exec(
		`INSERT INTO connection_secrets (connection_id, name, value, updated_at) VALUES (?, ?, ?, 0)`,
		connection.ID, SecretConnectionPassword, password); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(
		`INSERT INTO workspace_secrets (workspace_id, name, value, updated_at) VALUES (?, ?, ?, 0)`,
		workspace.ID, SecretAWSSecretAccessKey, awsSecret); err != nil {
		t.Fatal(err)
	}

	encrypted, err := s.EncryptLegacySecrets()
	if err != nil {
		t.Fatalf("EncryptLegacySecrets: %v", err)
	}
	if encrypted != 2 {
		t.Errorf("encrypted %d rows, want 2", encrypted)
	}

	// Still readable through the store...
	got, err := s.ConnectionPasswords().Get(connection.ID)
	if err != nil || got != password {
		t.Fatalf("Get = %q, %v; want the original password", got, err)
	}
	gotAWS, err := s.GetWorkspaceSecret(workspace.ID, SecretAWSSecretAccessKey)
	if err != nil || gotAWS != awsSecret {
		t.Fatalf("GetWorkspaceSecret = %q, %v", gotAWS, err)
	}

	// ...and nowhere in the bytes on disk.
	for _, file := range []string{path, path + "-wal"} {
		content, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{password, awsSecret} {
			if bytes.Contains(content, []byte(secret)) {
				t.Errorf("%s still contains %q", filepath.Base(file), secret)
			}
		}
	}

	// Running again finds nothing to do, and does not VACUUM for nothing.
	if again, err := s.EncryptLegacySecrets(); err != nil || again != 0 {
		t.Errorf("second run = %d, %v; want 0, nil", again, err)
	}
}

func TestNewSecretsAreNeverPlainText(t *testing.T) {
	s := openTest(t)
	_, connection := newConnection(t, s)

	if err := s.ConnectionPasswords().Set(connection.ID, "hunter2"); err != nil {
		t.Fatal(err)
	}

	var value string
	var ciphertext []byte
	if err := s.db.QueryRow(
		`SELECT value, ciphertext FROM connection_secrets WHERE connection_id = ?`, connection.ID,
	).Scan(&value, &ciphertext); err != nil {
		t.Fatal(err)
	}
	if value != "" {
		t.Errorf("value column = %q, want empty", value)
	}
	if len(ciphertext) == 0 || bytes.Contains(ciphertext, []byte("hunter2")) {
		t.Errorf("ciphertext = %x", ciphertext)
	}
}

// A blob moved to another connection's row must not open there.
func TestASecretCopiedToAnotherRowDoesNotOpen(t *testing.T) {
	s := openTest(t)
	workspace, first := newConnection(t, s)
	second, err := s.CreateConnection(workspace.ID, ConnectionInput{
		Name: "web-2", Kind: KindSSH, Target: "10.0.0.2", Username: "deploy",
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := s.ConnectionPasswords().Set(first.ID, "first-password"); err != nil {
		t.Fatal(err)
	}
	if err := s.ConnectionPasswords().Set(second.ID, "second-password"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`
		UPDATE connection_secrets SET ciphertext =
			(SELECT ciphertext FROM connection_secrets WHERE connection_id = ?)
		WHERE connection_id = ?`, first.ID, second.ID); err != nil {
		t.Fatal(err)
	}

	if got, err := s.ConnectionPasswords().Get(second.ID); err == nil {
		t.Errorf("second connection opened the first one's password: %q", got)
	}
}

func TestWithoutASealerSecretsAreRefused(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "bare.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	if err := s.SetWorkspaceSecret("w", SecretAWSSecretAccessKey, "x"); err != ErrNoSealer {
		t.Errorf("Set without sealer: err = %v, want ErrNoSealer", err)
	}
	if _, err := s.EncryptLegacySecrets(); err != ErrNoSealer {
		t.Errorf("EncryptLegacySecrets without sealer: err = %v, want ErrNoSealer", err)
	}
}
