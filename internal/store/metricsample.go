package store

import "fmt"

type MetricSample struct {
	ConnectionID           string
	At                     int64
	CPU                    float64
	Memory                 float64
	DiskRoot               float64
	DiskRootUsedBytes      int64
	DiskRootAvailableBytes int64
	Received               float64
	Sent                   float64
}

func (s *Store) RecordMetricSample(sample MetricSample) error {
	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO metric_samples
		 (connection_id, at, cpu, memory, disk_root, disk_root_used_bytes,
		  disk_root_available_bytes, received, sent)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sample.ConnectionID, sample.At, sample.CPU, sample.Memory, sample.DiskRoot,
		sample.DiskRootUsedBytes, sample.DiskRootAvailableBytes, sample.Received, sample.Sent,
	)
	if err != nil {
		return fmt.Errorf("record metric sample: %w", err)
	}
	return nil
}

func (s *Store) MetricSamples(connectionID string, since int64) ([]MetricSample, error) {
	rows, err := s.db.Query(
		`SELECT connection_id, at, cpu, memory, disk_root, disk_root_used_bytes,
		        disk_root_available_bytes, received, sent
		 FROM metric_samples
		 WHERE connection_id = ? AND at >= ?
		 ORDER BY at`,
		connectionID, since,
	)
	if err != nil {
		return nil, fmt.Errorf("list metric samples: %w", err)
	}
	defer rows.Close()

	samples := []MetricSample{}
	for rows.Next() {
		var sample MetricSample
		if err := rows.Scan(
			&sample.ConnectionID, &sample.At, &sample.CPU, &sample.Memory, &sample.DiskRoot,
			&sample.DiskRootUsedBytes, &sample.DiskRootAvailableBytes, &sample.Received, &sample.Sent,
		); err != nil {
			return nil, fmt.Errorf("read metric sample: %w", err)
		}
		samples = append(samples, sample)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list metric samples: %w", err)
	}
	return samples, nil
}

func (s *Store) PruneMetricSamples(before int64) (int64, error) {
	result, err := s.db.Exec(`DELETE FROM metric_samples WHERE at < ?`, before)
	if err != nil {
		return 0, fmt.Errorf("prune metric samples: %w", err)
	}
	return result.RowsAffected()
}

func (s *Store) PruneMetricSamplesOf(connectionID string, before int64) error {
	if _, err := s.db.Exec(
		`DELETE FROM metric_samples WHERE connection_id = ? AND at < ?`, connectionID, before,
	); err != nil {
		return fmt.Errorf("prune metric samples: %w", err)
	}
	return nil
}
