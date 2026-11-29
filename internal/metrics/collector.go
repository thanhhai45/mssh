package metrics

import (
	"context"
	"errors"
	"sync"
	"time"

	"mssh/internal/transport"
)

const (
	collectInterval = 3 * time.Second
	collectTimeout  = 5 * time.Second
	historySize     = 300
)

const (
	StateLive        = "live"
	StateStale       = "stale"
	StateUnsupported = "unsupported"
	StateNoCommands  = "no-commands"
	StateStopped     = "stopped"
)

type Point struct {
	At       int64   `json:"at"`
	CPU      float64 `json:"cpu"`
	Memory   float64 `json:"memory"`
	DiskRoot float64 `json:"diskRoot"`
	Received float64 `json:"received"`
	Sent     float64 `json:"sent"`
	Load1    float64 `json:"load1"`
}

type Update struct {
	ConnectionID string  `json:"connectionId"`
	State        string  `json:"state"`
	Message      string  `json:"message"`
	Sample       *Sample `json:"sample"`
	Point        *Point  `json:"point"`
}

type RunnerFor func(connectionID string) (transport.CommandRunner, error)

type Collector struct {
	runnerFor RunnerFor
	publish   func(Update)
	record    func(Minute)
	interval  time.Duration
	timeout   time.Duration
	now       func() time.Time

	mutex    sync.Mutex
	machines map[string]*machine
	closed   bool
	running  sync.WaitGroup
}

type machine struct {
	cancel       context.CancelFunc
	startedAgain bool
	latest       Update
	hasLatest    bool
	points       []Point
	oldest       int
}

func NewCollector(runnerFor RunnerFor, publish func(Update), record func(Minute)) *Collector {
	return &Collector{
		runnerFor: runnerFor,
		publish:   publish,
		record:    record,
		interval:  collectInterval,
		timeout:   collectTimeout,
		now:       time.Now,
		machines:  make(map[string]*machine),
	}
}

func (collector *Collector) Start(connectionID string) {
	collector.mutex.Lock()
	defer collector.mutex.Unlock()

	if collector.closed {
		return
	}
	if existing := collector.machines[connectionID]; existing != nil {
		existing.startedAgain = true
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	current := &machine{cancel: cancel}
	collector.machines[connectionID] = current
	collector.running.Add(1)
	go collector.collect(ctx, connectionID, current)
}

func (collector *Collector) History(connectionID string) []Point {
	collector.mutex.Lock()
	defer collector.mutex.Unlock()

	current := collector.machines[connectionID]
	if current == nil {
		return nil
	}
	history := make([]Point, 0, len(current.points))
	history = append(history, current.points[current.oldest:]...)
	return append(history, current.points[:current.oldest]...)
}

func (collector *Collector) Latest(connectionID string) (Update, bool) {
	collector.mutex.Lock()
	defer collector.mutex.Unlock()

	current := collector.machines[connectionID]
	if current == nil || !current.hasLatest {
		return Update{}, false
	}
	return current.latest, true
}

func (collector *Collector) StopAll() {
	collector.mutex.Lock()
	collector.closed = true
	for connectionID, current := range collector.machines {
		current.cancel()
		delete(collector.machines, connectionID)
	}
	collector.mutex.Unlock()
	collector.running.Wait()
}

func (collector *Collector) collect(ctx context.Context, connectionID string, current *machine) {
	defer collector.running.Done()
	defer current.cancel()

	ticker := time.NewTicker(collector.interval)
	defer ticker.Stop()

	var average minuteAverage
	defer collector.save(connectionID, &average)

	var previous *Snapshot
	for {
		if collector.tick(ctx, connectionID, current, &previous, &average) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (collector *Collector) tick(ctx context.Context, connectionID string, current *machine, previous **Snapshot, average *minuteAverage) bool {
	runner, err := collector.runnerFor(connectionID)
	if errors.Is(err, transport.ErrNoCommands) {
		return collector.finish(connectionID, current, StateNoCommands, false)
	}
	if err != nil {
		return collector.finish(connectionID, current, StateStopped, true)
	}

	runContext, cancel := context.WithTimeout(ctx, collector.timeout)
	stdout, _, err := runner.Run(runContext, Command, nil)
	cancel()
	if ctx.Err() != nil {
		return true
	}
	if err != nil {
		collector.report(connectionID, current, Update{State: StateStale, Message: err.Error()}, nil)
		return false
	}

	sample, snapshot, err := Parse(*previous, stdout, collector.now())
	if err != nil {
		return collector.finish(connectionID, current, StateUnsupported, false)
	}
	*previous = &snapshot

	point, valid := pointOf(sample)
	if !valid {
		collector.report(connectionID, current, Update{State: StateLive, Sample: &sample}, nil)
		return false
	}
	collector.report(connectionID, current, Update{State: StateLive, Sample: &sample}, &point)
	if minute, done := average.add(point, sample); done {
		collector.keep(connectionID, minute)
	}
	return false
}

func (collector *Collector) save(connectionID string, average *minuteAverage) {
	if minute, done := average.take(); done {
		collector.keep(connectionID, minute)
	}
}

func (collector *Collector) keep(connectionID string, minute Minute) {
	minute.ConnectionID = connectionID
	collector.record(minute)
}

func (collector *Collector) report(connectionID string, current *machine, update Update, point *Point) {
	update.ConnectionID = connectionID

	collector.mutex.Lock()
	defer collector.mutex.Unlock()

	if collector.machines[connectionID] != current {
		return
	}
	current.startedAgain = false
	if point != nil {
		current.add(*point)
		update.Point = point
	}
	if update.Sample != nil {
		current.latest, current.hasLatest = update, true
	}
	collector.publish(update)
}

func (collector *Collector) finish(connectionID string, current *machine, state string, mayContinue bool) bool {
	collector.mutex.Lock()
	defer collector.mutex.Unlock()

	if collector.machines[connectionID] != current {
		return true
	}
	if mayContinue && current.startedAgain {
		current.startedAgain = false
		return false
	}
	delete(collector.machines, connectionID)
	collector.publish(Update{ConnectionID: connectionID, State: state, Message: messages[state]})
	return true
}

var messages = map[string]string{
	StateUnsupported: ErrNotLinux.Error(),
	StateNoCommands:  "this connection kind cannot run commands; use SSM-SSH for metrics",
}

func (current *machine) add(point Point) {
	if current.points == nil {
		current.points = make([]Point, 0, historySize)
	}
	if len(current.points) < historySize {
		current.points = append(current.points, point)
		return
	}
	current.points[current.oldest] = point
	current.oldest = (current.oldest + 1) % historySize
}

func pointOf(sample Sample) (Point, bool) {
	if sample.CPUPercent == nil {
		return Point{}, false
	}
	point := Point{At: sample.At.UnixMilli(), CPU: *sample.CPUPercent, Load1: sample.Load[0]}
	if sample.MemoryTotalBytes > 0 {
		point.Memory = float64(sample.MemoryUsedBytes) * 100 / float64(sample.MemoryTotalBytes)
	}
	if root, found := sample.Root(); found {
		point.DiskRoot = root.UsedPercent()
	}
	if sample.ReceivedPerSecond != nil && sample.SentPerSecond != nil {
		point.Received, point.Sent = *sample.ReceivedPerSecond, *sample.SentPerSecond
	}
	return point, true
}
