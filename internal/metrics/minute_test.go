package metrics

import (
	"math"
	"sync"
	"testing"
	"time"
)

func rootSample(used, available uint64) Sample {
	return Sample{Disks: []Disk{{Mount: "/", UsedBytes: used, AvailableBytes: available}}}
}

func TestMinuteAverageClosesAMinuteWhenTheNextBegins(t *testing.T) {
	var average minuteAverage
	base := start.UnixMilli()

	for index, cpu := range []float64{10, 20, 30} {
		point := Point{At: base + int64(index)*20_000, CPU: cpu, Memory: 50, DiskRoot: 40, Received: cpu * 10, Sent: 1}
		if _, done := average.add(point, rootSample(uint64(index), 100)); done {
			t.Fatalf("point %d closed a minute that was still going", index)
		}
	}

	minute, done := average.add(Point{At: base + 60_000, CPU: 90}, rootSample(9, 9))
	if !done {
		t.Fatal("the first point of a new minute did not close the old one")
	}
	want := Minute{At: base, CPU: 20, Memory: 50, DiskRoot: 40, DiskRootUsedBytes: 2, DiskRootAvailableBytes: 100, Received: 200, Sent: 1}
	if minute != want {
		t.Errorf("got %+v, want %+v", minute, want)
	}

	rest, done := average.take()
	if !done || rest.At != base+60_000 || rest.CPU != 90 {
		t.Errorf("the new minute should hold only the last point, got %+v", rest)
	}
	if _, done := average.take(); done {
		t.Error("take on an empty average returned a minute")
	}
}

func TestMinuteAverageStartsOnTheMinute(t *testing.T) {
	var average minuteAverage
	at := start.Add(90 * time.Second).UnixMilli()
	average.add(Point{At: at}, Sample{})
	minute, _ := average.take()
	if minute.At != start.Add(time.Minute).UnixMilli() {
		t.Errorf("At = %d, want the start of the minute", minute.At)
	}
}

type minutes struct {
	mutex sync.Mutex
	list  []Minute
}

func (kept *minutes) add(minute Minute) {
	kept.mutex.Lock()
	defer kept.mutex.Unlock()
	kept.list = append(kept.list, minute)
}

func (kept *minutes) all() []Minute {
	kept.mutex.Lock()
	defer kept.mutex.Unlock()
	return append([]Minute(nil), kept.list...)
}

func TestCollectorKeepsOneMinuteAtATimeAndTheRestOnStop(t *testing.T) {
	kept := &minutes{}
	collector, _ := newTestCollector(t, always(&fakeRunner{output: busyOutput}))
	collector.record = kept.add
	collector.Start("machine")

	waitFor(t, "two whole minutes", func() bool { return len(kept.all()) >= 2 })
	collector.StopAll()

	all := kept.all()
	first := all[0]
	if first.ConnectionID != "machine" || first.At != start.UnixMilli() {
		t.Errorf("first minute %+v", first)
	}
	if math.Abs(first.CPU-25) > 0.001 || math.Abs(first.Memory-25) > 0.001 || math.Abs(first.DiskRoot-40) > 0.001 {
		t.Errorf("averages %+v, want CPU 25, memory 25, disk 40", first)
	}
	if first.DiskRootUsedBytes != 40*1024 || first.DiskRootAvailableBytes != 60*1024 {
		t.Errorf("root disk %d used, %d available", first.DiskRootUsedBytes, first.DiskRootAvailableBytes)
	}
	for index := 1; index < len(all); index++ {
		if all[index].At-all[index-1].At != minuteMs {
			t.Errorf("minutes %d and %d are not one minute apart", index-1, index)
		}
	}
}
