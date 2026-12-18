CREATE TABLE metric_samples (
    connection_id             TEXT    NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
    at                        INTEGER NOT NULL,
    cpu                       REAL    NOT NULL,
    memory                    REAL    NOT NULL,
    disk_root                 REAL    NOT NULL,
    disk_root_used_bytes      INTEGER NOT NULL,
    disk_root_available_bytes INTEGER NOT NULL,
    received                  REAL    NOT NULL,
    sent                      REAL    NOT NULL,
    PRIMARY KEY (connection_id, at)
) WITHOUT ROWID;
