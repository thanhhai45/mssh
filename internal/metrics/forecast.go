package metrics

import "time"

const (
	forecastNeeds   = 6 * time.Hour
	forecastHorizon = 365
	dayMs           = float64(24 * time.Hour / time.Millisecond)
)

type DiskUsage struct {
	At             int64
	UsedBytes      uint64
	AvailableBytes uint64
}

type Forecast struct {
	DaysUntilFull float64 `json:"daysUntilFull"`
}

func ForecastFull(usage []DiskUsage) (Forecast, bool) {
	if len(usage) < 2 {
		return Forecast{}, false
	}
	first, last := usage[0], usage[len(usage)-1]
	if last.At-first.At < forecastNeeds.Milliseconds() {
		return Forecast{}, false
	}

	var meanX, meanY float64
	for _, point := range usage {
		meanX += float64(point.At - first.At)
		meanY += float64(point.UsedBytes)
	}
	count := float64(len(usage))
	meanX, meanY = meanX/count, meanY/count

	var covariance, variance float64
	for _, point := range usage {
		x := float64(point.At-first.At) - meanX
		covariance += x * (float64(point.UsedBytes) - meanY)
		variance += x * x
	}
	if variance == 0 {
		return Forecast{}, false
	}
	bytesPerDay := covariance / variance * dayMs
	if bytesPerDay <= 0 {
		return Forecast{}, false
	}
	days := float64(last.AvailableBytes) / bytesPerDay
	if days > forecastHorizon {
		return Forecast{}, false
	}
	return Forecast{DaysUntilFull: days}, true
}
