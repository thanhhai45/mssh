-- Secrets stop being plain text.
--
-- One random data key encrypts every secret. It is never stored as it is:
-- each row here holds it wrapped by one key encryption key — a random key kept
-- in a file outside this database, a passphrase, a recovery code. Any one row
-- opens the vault. See internal/vault and docs/VAULT.md.

CREATE TABLE vault_key_slots (
    id           TEXT    PRIMARY KEY,
    kind         TEXT    NOT NULL,  -- device | passphrase | recovery
    label        TEXT    NOT NULL,
    kdf_params   TEXT    NOT NULL,  -- JSON: algorithm, cost and salt
    wrapped_dek  BLOB    NOT NULL,
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER NOT NULL DEFAULT 0
);

-- The encrypted value. value stays, because SQLite cannot drop a NOT NULL
-- column without rebuilding the table, and rebuilding a table other tables
-- cascade from is exactly what 005 warns about. From here on value is always
-- '' and nothing reads it. NULL here means "written by a version before 007,
-- not encrypted yet"; the first start of this version encrypts those rows.
ALTER TABLE connection_secrets ADD COLUMN ciphertext BLOB;
ALTER TABLE workspace_secrets  ADD COLUMN ciphertext BLOB;
