package store

import (
	"fmt"
)

// EncryptLegacySecrets encrypts every secret written before migration 007 and
// blanks its plain-text copy, all in one transaction. It returns how many rows
// it changed; on a database that has none, it does nothing at all.
//
// Blanking a column does not remove the old bytes from the file: SQLite leaves
// them in freed space and in the write-ahead log. So after the transaction the
// whole file is rebuilt (VACUUM) and the log emptied, and only then is the
// plain text really gone.
func (s *Store) EncryptLegacySecrets() (int, error) {
	if s.sealer == nil {
		return 0, ErrNoSealer
	}

	type legacyRow struct {
		ownerID string
		name    string
		value   string
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	encrypted := 0
	for _, table := range []secretTable{connectionSecrets, workspaceSecrets} {
		// Read everything first and close the rows: the updates below run on
		// the same connection, and an open result set would be in their way.
		rows, err := tx.Query(
			`SELECT ` + table.ownerColumn + `, name, value FROM ` + table.name +
				` WHERE ciphertext IS NULL`)
		if err != nil {
			return 0, fmt.Errorf("read legacy secrets: %w", err)
		}
		var legacy []legacyRow
		for rows.Next() {
			var row legacyRow
			if err := rows.Scan(&row.ownerID, &row.name, &row.value); err != nil {
				rows.Close()
				return 0, fmt.Errorf("read legacy secret: %w", err)
			}
			legacy = append(legacy, row)
		}
		// Next returns false on an error too, not only at the end. Without
		// this check a read that fails halfway would encrypt only some rows
		// and report success.
		if err := rows.Err(); err != nil {
			rows.Close()
			return 0, fmt.Errorf("read legacy secrets: %w", err)
		}
		if err := rows.Close(); err != nil {
			return 0, err
		}

		for _, row := range legacy {
			ciphertext, err := s.sealer.Seal([]byte(row.value), secretAssociated(table, row.ownerID, row.name))
			if err != nil {
				return 0, fmt.Errorf("seal %s %q of %s: %w", table.name, row.name, row.ownerID, err)
			}
			if _, err := tx.Exec(
				`UPDATE `+table.name+` SET ciphertext = ?, value = ''
					WHERE `+table.ownerColumn+` = ? AND name = ?`,
				ciphertext, row.ownerID, row.name,
			); err != nil {
				return 0, fmt.Errorf("write %s %q of %s: %w", table.name, row.name, row.ownerID, err)
			}
			encrypted++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	if encrypted == 0 {
		return 0, nil
	}

	// VACUUM cannot run inside a transaction, which is why it comes after.
	if _, err := s.db.Exec(`VACUUM`); err != nil {
		return encrypted, fmt.Errorf("vacuum after encrypting: %w", err)
	}
	if _, err := s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return encrypted, fmt.Errorf("checkpoint after encrypting: %w", err)
	}
	return encrypted, nil
}
