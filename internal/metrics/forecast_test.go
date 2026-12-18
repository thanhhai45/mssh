package metrics

import (
	"math"
	"testing"
	"time"
)

const gib = 1 << 30

func growing(hours int, usedAtStart, perHour, size uint64) []DiskUsage {
	usage := make([]DiskUsage, 0, hours*60+1)
	for minute := 0; minute <= hours*60; minute++ {
		used := usedAtStart + perHour*uint64(minute)/60
		usage = append(usage, DiskUsage{
			At:             start.Add(time.Duration(minute) * time.Minute).UnixMilli(),
			UsedBytes:      used,
			AvailableBytes: size - used,
		})
	}
	return usage
}

func TestForecastFull(t *testing.T) {
	usage := growing(24, 50*gib, gib/24, 100*gib)
	forecast, found := ForecastFull(usage)
	if !found {
		t.Fatal("no forecast for a disk that grows a gigabyte a day")
	}
	if math.Abs(forecast.DaysUntilFull-49) > 0.1 {
		t.Errorf("DaysUntilFull = %.2f, want about 49", forecast.DaysUntilFull)
	}
}

func TestForecastFullStaysQuiet(t *testing.T) {
	steady := growing(24, 50*gib, 0, 100*gib)
	shrinking := growing(24, 50*gib, 0, 100*gib)
	for index := range shrinking {
		shrinking[index].UsedBytes -= uint64(index) * 1024
	}
	cases := map[string][]DiskUsage{
		"nothing":           nil,
		"one point":         growing(0, 50*gib, gib, 100*gib),
		"under six hours":   growing(5, 50*gib, gib, 100*gib),
		"steady":            steady,
		"shrinking":         shrinking,
		"more than a year":  growing(24, 50*gib, 1024, 100*gib),
		"same moment twice": {{At: 0, UsedBytes: 1}, {At: 0, UsedBytes: 2}},
	}
	for name, usage := range cases {
		if forecast, found := ForecastFull(usage); found {
			t.Errorf("%s: forecast %.1f days, want none", name, forecast.DaysUntilFull)
		}
	}
}

func TestForecastFullAtSixHours(t *testing.T) {
	if _, found := ForecastFull(growing(6, 50*gib, gib, 100*gib)); !found {
		t.Error("six hours of growth should be enough")
	}
}
