CREATE TABLE log_sources (
    id            TEXT    PRIMARY KEY,
    connection_id TEXT    NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
    name          TEXT    NOT NULL,
    kind          TEXT    NOT NULL,
    target        TEXT    NOT NULL,
    use_sudo      INTEGER NOT NULL DEFAULT 0,
    highlight     INTEGER NOT NULL DEFAULT 1,
    position      INTEGER NOT NULL,
    created_at    INTEGER NOT NULL
);

CREATE INDEX log_sources_by_connection ON log_sources (connection_id, position);
