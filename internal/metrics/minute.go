package metrics

import "time"

const minuteMs = int64(time.Minute / time.Millisecond)

type Minute struct {
	ConnectionID           string
	At                     int64
	CPU                    float64
	Memory                 float64
	DiskRoot               float64
	DiskRootUsedBytes      uint64
	DiskRootAvailableBytes uint64
	Received               float64
	Sent                   float64
}

type minuteAverage struct {
	start    int64
	count    int
	cpu      float64
	memory   float64
	received float64
	sent     float64
	diskRoot float64
	used     uint64
	free     uint64
}

func (average *minuteAverage) add(point Point, sample Sample) (Minute, bool) {
	bucket := point.At - point.At%minuteMs
	finished, done := Minute{}, false
	if average.count > 0 && bucket != average.start {
		finished, done = average.take()
	}
	if average.count == 0 {
		average.start = bucket
	}
	average.count++
	average.cpu += point.CPU
	average.memory += point.Memory
	average.received += point.Received
	average.sent += point.Sent
	average.diskRoot = point.DiskRoot
	if root, found := sample.Root(); found {
		average.used, average.free = root.UsedBytes, root.AvailableBytes
	}
	return finished, done
}

func (average *minuteAverage) take() (Minute, bool) {
	if average.count == 0 {
		return Minute{}, false
	}
	count := float64(average.count)
	minute := Minute{
		At:                     average.start,
		CPU:                    average.cpu / count,
		Memory:                 average.memory / count,
		DiskRoot:               average.diskRoot,
		DiskRootUsedBytes:      average.used,
		DiskRootAvailableBytes: average.free,
		Received:               average.received / count,
		Sent:                   average.sent / count,
	}
	*average = minuteAverage{}
	return minute, true
}
