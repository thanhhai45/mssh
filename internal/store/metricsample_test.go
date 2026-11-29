package store

import "testing"

func sampleAt(connectionID string, at int64, cpu float64) MetricSample {
	return MetricSample{
		ConnectionID: connectionID, At: at, CPU: cpu, Memory: 40, DiskRoot: 50,
		DiskRootUsedBytes: 5 << 30, DiskRootAvailableBytes: 5 << 30, Received: 1024, Sent: 512,
	}
}

func TestMetricSamplesComeBackInOrderFromSince(t *testing.T) {
	s := openTest(t)
	_, connection := newConnection(t, s)

	for _, at := range []int64{180_000, 60_000, 120_000} {
		if err := s.RecordMetricSample(sampleAt(connection.ID, at, float64(at/60_000))); err != nil {
			t.Fatalf("RecordMetricSample: %v", err)
		}
	}

	samples, err := s.MetricSamples(connection.ID, 120_000)
	if err != nil {
		t.Fatalf("MetricSamples: %v", err)
	}
	if len(samples) != 2 || samples[0].At != 120_000 || samples[1].At != 180_000 {
		t.Fatalf("got %+v, want the minutes at 120000 and 180000 in order", samples)
	}
	if samples[0] != sampleAt(connection.ID, 120_000, 2) {
		t.Errorf("a field did not survive the round trip: %+v", samples[0])
	}
}

func TestMetricSampleForTheSameMinuteReplacesTheOldOne(t *testing.T) {
	s := openTest(t)
	_, connection := newConnection(t, s)

	for _, cpu := range []float64{10, 30} {
		if err := s.RecordMetricSample(sampleAt(connection.ID, 60_000, cpu)); err != nil {
			t.Fatalf("RecordMetricSample: %v", err)
		}
	}

	samples, err := s.MetricSamples(connection.ID, 0)
	if err != nil {
		t.Fatalf("MetricSamples: %v", err)
	}
	if len(samples) != 1 || samples[0].CPU != 30 {
		t.Errorf("got %+v, want one row with the later CPU", samples)
	}
}

func TestMetricSamplesPrune(t *testing.T) {
	s := openTest(t)
	workspace, first := newConnection(t, s)
	second, err := s.CreateConnection(workspace.ID, ConnectionInput{Name: "web-2", Kind: KindSSH, Target: "10.0.0.2", Username: "deploy"})
	if err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	for _, connectionID := range []string{first.ID, second.ID} {
		for _, at := range []int64{60_000, 120_000} {
			if err := s.RecordMetricSample(sampleAt(connectionID, at, 1)); err != nil {
				t.Fatalf("RecordMetricSample: %v", err)
			}
		}
	}

	if err := s.PruneMetricSamplesOf(first.ID, 120_000); err != nil {
		t.Fatalf("PruneMetricSamplesOf: %v", err)
	}
	if samples, _ := s.MetricSamples(second.ID, 0); len(samples) != 2 {
		t.Errorf("pruning one machine touched another: %d rows left", len(samples))
	}

	removed, err := s.PruneMetricSamples(120_000)
	if err != nil {
		t.Fatalf("PruneMetricSamples: %v", err)
	}
	if removed != 1 {
		t.Errorf("removed %d rows, want 1", removed)
	}
	for _, connectionID := range []string{first.ID, second.ID} {
		if samples, _ := s.MetricSamples(connectionID, 0); len(samples) != 1 || samples[0].At != 120_000 {
			t.Errorf("%s kept %+v, want only the minute at 120000", connectionID, samples)
		}
	}
}

func TestMetricSamplesGoWithTheirConnection(t *testing.T) {
	s := openTest(t)
	_, connection := newConnection(t, s)
	if err := s.RecordMetricSample(sampleAt(connection.ID, 60_000, 1)); err != nil {
		t.Fatalf("RecordMetricSample: %v", err)
	}

	if err := s.DeleteConnection(connection.ID); err != nil {
		t.Fatalf("DeleteConnection: %v", err)
	}
	samples, err := s.MetricSamples(connection.ID, 0)
	if err != nil {
		t.Fatalf("MetricSamples: %v", err)
	}
	if len(samples) != 0 {
		t.Errorf("deleting the connection left %d samples", len(samples))
	}
}
