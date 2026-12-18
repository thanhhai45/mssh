package store

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

type LogSourceKind string

const (
	LogSourceFile    LogSourceKind = "file"
	LogSourceSystemd LogSourceKind = "systemd"
	LogSourceDocker  LogSourceKind = "docker"
)

var ErrInvalidLogSource = errors.New("invalid log source")

var unitOrContainerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9@._:-]*$`)

const maxLogSourceTarget = 1024

type LogSource struct {
	ID           string        `json:"id"`
	ConnectionID string        `json:"connectionId"`
	Name         string        `json:"name"`
	Kind         LogSourceKind `json:"kind"`
	Target       string        `json:"target"`
	UseSudo      bool          `json:"useSudo"`
	Highlight    bool          `json:"highlight"`
	Position     int           `json:"position"`
	CreatedAt    int64         `json:"createdAt"`
}

type LogSourceInput struct {
	Name      string        `json:"name"`
	Kind      LogSourceKind `json:"kind"`
	Target    string        `json:"target"`
	UseSudo   bool          `json:"useSudo"`
	Highlight bool          `json:"highlight"`
}

func invalidLogSource(format string, arguments ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidLogSource, fmt.Sprintf(format, arguments...))
}

func (input LogSourceInput) normalize() (LogSourceInput, error) {
	input.Target = strings.TrimSpace(input.Target)
	input.Name = strings.TrimSpace(input.Name)

	if input.Target == "" {
		return input, invalidLogSource("the target cannot be empty")
	}
	if len(input.Target) > maxLogSourceTarget {
		return input, invalidLogSource("the target is longer than %d bytes", maxLogSourceTarget)
	}
	if strings.ContainsAny(input.Target, "\n\r\x00") {
		return input, invalidLogSource("the target cannot hold a line break or a NUL byte")
	}

	switch input.Kind {
	case LogSourceFile:
		if !strings.HasPrefix(input.Target, "/") {
			return input, invalidLogSource("a log file needs an absolute path, like /var/log/syslog")
		}
	case LogSourceSystemd, LogSourceDocker:
		if !unitOrContainerName.MatchString(input.Target) {
			return input, invalidLogSource(
				"%q is not a %s name: use letters, digits and @ . _ : - and start with a letter or digit",
				input.Target, input.Kind)
		}
	default:
		return input, invalidLogSource("unknown kind %q", input.Kind)
	}

	if input.Name == "" {
		input.Name = input.Target
	}
	if strings.ContainsAny(input.Name, "\n\r\x00") {
		return input, invalidLogSource("the name cannot hold a line break or a NUL byte")
	}
	return input, nil
}

func (input LogSourceInput) Normalized() (LogSourceInput, error) {
	return input.normalize()
}

const logSourceColumns = `id, connection_id, name, kind, target, use_sudo, highlight, position, created_at`

func logSourceScanTargets(source *LogSource) []any {
	return []any{
		&source.ID, &source.ConnectionID, &source.Name, &source.Kind, &source.Target,
		&source.UseSudo, &source.Highlight, &source.Position, &source.CreatedAt,
	}
}

func (s *Store) ListLogSources(connectionID string) ([]LogSource, error) {
	rows, err := s.db.Query(
		`SELECT `+logSourceColumns+` FROM log_sources WHERE connection_id = ? ORDER BY position, created_at`,
		connectionID,
	)
	if err != nil {
		return nil, fmt.Errorf("list log sources: %w", err)
	}
	defer rows.Close()

	sources := []LogSource{}
	for rows.Next() {
		var source LogSource
		if err := rows.Scan(logSourceScanTargets(&source)...); err != nil {
			return nil, fmt.Errorf("read log source: %w", err)
		}
		sources = append(sources, source)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list log sources: %w", err)
	}
	return sources, nil
}

func (s *Store) GetLogSource(id string) (LogSource, error) {
	var source LogSource
	err := s.db.QueryRow(
		`SELECT `+logSourceColumns+` FROM log_sources WHERE id = ?`, id,
	).Scan(logSourceScanTargets(&source)...)
	if errors.Is(err, sql.ErrNoRows) {
		return LogSource{}, fmt.Errorf("log source %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return LogSource{}, fmt.Errorf("get log source: %w", err)
	}
	return source, nil
}

func (s *Store) CreateLogSource(connectionID string, input LogSourceInput) (LogSource, error) {
	input, err := input.normalize()
	if err != nil {
		return LogSource{}, err
	}
	if _, err := s.GetConnection(connectionID); err != nil {
		return LogSource{}, err
	}

	source := LogSource{
		ID:           uuid.NewString(),
		ConnectionID: connectionID,
		Name:         input.Name,
		Kind:         input.Kind,
		Target:       input.Target,
		UseSudo:      input.UseSudo,
		Highlight:    input.Highlight,
		CreatedAt:    s.now(),
	}
	if err := s.db.QueryRow(
		`INSERT INTO log_sources (`+logSourceColumns+`)
		 VALUES (?, ?, ?, ?, ?, ?, ?,
		         (SELECT COALESCE(MAX(position) + 1, 0) FROM log_sources WHERE connection_id = ?), ?)
		 RETURNING position`,
		source.ID, source.ConnectionID, source.Name, source.Kind, source.Target,
		source.UseSudo, source.Highlight, connectionID, source.CreatedAt,
	).Scan(&source.Position); err != nil {
		return LogSource{}, fmt.Errorf("insert log source: %w", err)
	}
	return source, nil
}

func (s *Store) UpdateLogSource(id string, input LogSourceInput) (LogSource, error) {
	input, err := input.normalize()
	if err != nil {
		return LogSource{}, err
	}
	result, err := s.db.Exec(
		`UPDATE log_sources SET name = ?, kind = ?, target = ?, use_sudo = ?, highlight = ? WHERE id = ?`,
		input.Name, input.Kind, input.Target, input.UseSudo, input.Highlight, id,
	)
	if err != nil {
		return LogSource{}, fmt.Errorf("update log source: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil {
		return LogSource{}, fmt.Errorf("update log source: %w", err)
	} else if changed == 0 {
		return LogSource{}, fmt.Errorf("log source %s: %w", id, ErrNotFound)
	}
	return s.GetLogSource(id)
}

func (s *Store) DeleteLogSource(id string) error {
	result, err := s.db.Exec(`DELETE FROM log_sources WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete log source: %w", err)
	}
	if deleted, err := result.RowsAffected(); err != nil {
		return fmt.Errorf("delete log source: %w", err)
	} else if deleted == 0 {
		return fmt.Errorf("log source %s: %w", id, ErrNotFound)
	}
	return nil
}
