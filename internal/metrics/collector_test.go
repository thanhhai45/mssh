package metrics

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mssh/internal/transport"
)

type fakeRunner struct {
	output  func(call int) ([]byte, error)
	delay   time.Duration
	calls   atomic.Int32
	running atomic.Int32
	most    atomic.Int32
}

func (runner *fakeRunner) Run(ctx context.Context, command string, stdin io.Reader) ([]byte, []byte, error) {
	call := int(runner.calls.Add(1))
	open := runner.running.Add(1)
	defer runner.running.Add(-1)
	for {
		most := runner.most.Load()
		if open <= most || runner.most.CompareAndSwap(most, open) {
			break
		}
	}
	if command != Command {
		return nil, nil, fmt.Errorf("unexpected command %q", command)
	}
	if runner.delay > 0 {
		select {
		case <-time.After(runner.delay):
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	output, err := runner.output(call)
	return output, nil, err
}

func (runner *fakeRunner) Stream(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not used")
}

func busyOutput(call int) ([]byte, error) {
	return fmt.Appendf(nil,
		"Linux\n@@stat\ncpu  %d 0 0 %d 0 0 0 0\n@@meminfo\nMemTotal: 1000 kB\nMemAvailable: 750 kB\n"+
			"@@df\nFilesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sda1 100 40 60 40%% /\n",
		call*10, call*30), nil
}

type recorder struct {
	mutex   sync.Mutex
	updates []Update
}

func (recorder *recorder) publish(update Update) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.updates = append(recorder.updates, update)
}

func (recorder *recorder) states() []string {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	states := make([]string, len(recorder.updates))
	for index, update := range recorder.updates {
		states[index] = update.State
	}
	return states
}

func (recorder *recorder) last() (Update, bool) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if len(recorder.updates) == 0 {
		return Update{}, false
	}
	return recorder.updates[len(recorder.updates)-1], true
}

func newTestCollector(t *testing.T, runnerFor RunnerFor) (*Collector, *recorder) {
	t.Helper()
	published := &recorder{}
	collector := NewCollector(runnerFor, published.publish, func(Minute) {})
	collector.interval = time.Millisecond
	collector.timeout = time.Second
	var ticks atomic.Int64
	collector.now = func() time.Time {
		return start.Add(time.Duration(ticks.Add(1)) * 3 * time.Second)
	}
	t.Cleanup(collector.StopAll)
	return collector, published
}

func always(runner transport.CommandRunner) RunnerFor {
	return func(string) (transport.CommandRunner, error) { return runner, nil }
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func lastState(published *recorder, state string) func() bool {
	return func() bool {
		update, found := published.last()
		return found && update.State == state
	}
}

func TestCollectorPublishesLiveSamples(t *testing.T) {
	collector, published := newTestCollector(t, always(&fakeRunner{output: busyOutput}))
	collector.Start("machine")

	waitFor(t, "three updates", func() bool { return len(published.states()) >= 3 })
	published.mutex.Lock()
	updates := append([]Update(nil), published.updates[:3]...)
	published.mutex.Unlock()

	for index, update := range updates {
		if update.ConnectionID != "machine" || update.State != StateLive || update.Sample == nil {
			t.Fatalf("update %d = %+v", index, update)
		}
	}
	if updates[0].Sample.CPUPercent != nil || updates[0].Point != nil {
		t.Error("the first sample has a CPU percent or a point")
	}
	if updates[1].Point == nil || !near(updates[1].Point.CPU, 25) {
		t.Errorf("second point %+v, want CPU 25", updates[1].Point)
	}
	if cpu := updates[1].Sample.CPUPercent; cpu == nil || !near(*cpu, 25) {
		t.Errorf("second sample CPU %v, want 25", cpu)
	}

	latest, found := collector.Latest("machine")
	if !found || latest.Sample == nil {
		t.Fatal("no latest update")
	}
	history := collector.History("machine")
	if len(history) == 0 {
		t.Fatal("no history")
	}
	point := history[0]
	if !near(point.CPU, 25) || !near(point.Memory, 25) || !near(point.DiskRoot, 40) {
		t.Errorf("point %+v, want CPU 25, memory 25, disk 40", point)
	}
}

func TestCollectorStartsOnceForAMachine(t *testing.T) {
	runner := &fakeRunner{output: busyOutput, delay: 5 * time.Millisecond}
	collector, _ := newTestCollector(t, always(runner))

	for range 5 {
		collector.Start("machine")
	}
	waitFor(t, "ten runs", func() bool { return runner.calls.Load() >= 10 })
	if most := runner.most.Load(); most != 1 {
		t.Fatalf("%d commands ran at once for one machine, want 1", most)
	}
}

func TestCollectorKeepsTheLastThreeHundredPoints(t *testing.T) {
	runner := &fakeRunner{output: busyOutput}
	collector, _ := newTestCollector(t, always(runner))
	collector.Start("machine")

	waitFor(t, "more runs than the history holds", func() bool { return runner.calls.Load() > historySize+20 })
	history := collector.History("machine")
	if len(history) != historySize {
		t.Fatalf("history holds %d points, want %d", len(history), historySize)
	}
	collector.mutex.Lock()
	capacity := cap(collector.machines["machine"].points)
	collector.mutex.Unlock()
	if capacity != historySize {
		t.Errorf("the ring holds room for %d points, want %d", capacity, historySize)
	}
	for index := 1; index < len(history); index++ {
		if history[index].At <= history[index-1].At {
			t.Fatalf("point %d at %d is not after %d", index, history[index].At, history[index-1].At)
		}
	}
}

func TestCollectorStopsWhenTheMachineHasNoSession(t *testing.T) {
	runner := &fakeRunner{output: busyOutput}
	var asked atomic.Int32
	collector, published := newTestCollector(t, func(string) (transport.CommandRunner, error) {
		if asked.Add(1) > 3 {
			return nil, errors.New("connection machine has no open session")
		}
		return runner, nil
	})
	collector.Start("machine")

	waitFor(t, "the stopped update", lastState(published, StateStopped))
	if collector.History("machine") != nil {
		t.Error("history kept after the machine stopped")
	}
	if _, found := collector.Latest("machine"); found {
		t.Error("latest kept after the machine stopped")
	}
	if calls := runner.calls.Load(); calls != 3 {
		t.Errorf("%d runs, want 3", calls)
	}
}

func TestCollectorKeepsGoingWhenAnotherTerminalOpens(t *testing.T) {
	runner := &fakeRunner{output: busyOutput}
	var collector *Collector
	var asked atomic.Int32
	collector, published := newTestCollector(t, func(string) (transport.CommandRunner, error) {
		if asked.Add(1) == 2 {
			collector.Start("machine")
			return nil, errors.New("connection machine has no open session")
		}
		return runner, nil
	})
	collector.Start("machine")

	waitFor(t, "runs after the gap", func() bool { return runner.calls.Load() >= 3 })
	for _, state := range published.states() {
		if state == StateStopped {
			t.Fatal("the collector stopped although a terminal opened again")
		}
	}
}

func TestCollectorStopsForConnectionsWithoutCommands(t *testing.T) {
	collector, published := newTestCollector(t, func(string) (transport.CommandRunner, error) {
		return nil, transport.ErrNoCommands
	})
	collector.Start("machine")

	waitFor(t, "the no-commands update", lastState(published, StateNoCommands))
	update, _ := published.last()
	if !strings.Contains(update.Message, "SSM-SSH") {
		t.Errorf("message %q", update.Message)
	}
}

func TestCollectorStopsOnOtherSystems(t *testing.T) {
	runner := &fakeRunner{output: func(int) ([]byte, error) { return readTestdata(t, "darwin.txt"), nil }}
	collector, published := newTestCollector(t, always(runner))
	collector.Start("machine")

	waitFor(t, "the unsupported update", lastState(published, StateUnsupported))
	time.Sleep(20 * time.Millisecond)
	if calls := runner.calls.Load(); calls != 1 {
		t.Errorf("%d runs on a Mac, want 1", calls)
	}
}

func TestCollectorReportsStaleAndRecovers(t *testing.T) {
	runner := &fakeRunner{output: func(call int) ([]byte, error) {
		if call == 2 {
			return nil, errors.New("connection reset")
		}
		return busyOutput(call)
	}}
	collector, published := newTestCollector(t, always(runner))
	collector.Start("machine")

	waitFor(t, "four updates", func() bool { return len(published.states()) >= 4 })
	states := published.states()[:4]
	want := []string{StateLive, StateStale, StateLive, StateLive}
	for index := range want {
		if states[index] != want[index] {
			t.Fatalf("states %v, want %v", states, want)
		}
	}
}

func TestCollectorGivesUpOnASlowCommand(t *testing.T) {
	runner := &fakeRunner{output: busyOutput, delay: time.Hour}
	collector, published := newTestCollector(t, always(runner))
	collector.timeout = 20 * time.Millisecond
	collector.Start("machine")

	waitFor(t, "the stale update", lastState(published, StateStale))
	update, _ := published.last()
	if !strings.Contains(update.Message, "deadline") {
		t.Errorf("message %q", update.Message)
	}
}

func TestStopAllEndsEveryMachine(t *testing.T) {
	before := runtime.NumGoroutine()
	runner := &fakeRunner{output: busyOutput, delay: time.Hour}
	published := &recorder{}
	collector := NewCollector(always(runner), published.publish, func(Minute) {})
	collector.interval = time.Millisecond

	for index := range 3 {
		collector.Start(fmt.Sprintf("machine%d", index))
	}
	waitFor(t, "three runs", func() bool { return runner.running.Load() == 3 })

	stopped := make(chan struct{})
	go func() {
		collector.StopAll()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("StopAll did not return")
	}

	collector.Start("late")
	waitFor(t, "goroutines to end", func() bool { return runtime.NumGoroutine() <= before })
	if states := published.states(); len(states) != 0 {
		t.Errorf("updates after StopAll: %v", states)
	}
}

func BenchmarkCollectorTick(b *testing.B) {
	output := readTestdata(b, "ubuntu-8core.txt")
	runner := &fakeRunner{output: func(int) ([]byte, error) { return output, nil }}
	collector := NewCollector(always(runner), func(Update) {}, func(Minute) {})
	current := &machine{}
	collector.machines["machine"] = current
	var previous *Snapshot
	var average minuteAverage
	b.ReportAllocs()
	for b.Loop() {
		collector.tick(context.Background(), "machine", current, &previous, &average)
	}
}
