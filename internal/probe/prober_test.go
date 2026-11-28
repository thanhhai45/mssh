package probe

import (
	"context"
	"errors"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mssh/internal/transport"
)

type fakeRunner struct {
	machine       []byte
	machineErr    error
	updates       []byte
	releaseUpdate chan struct{}
	probes        atomic.Int32
	updateChecks  atomic.Int32
}

func (runner *fakeRunner) Run(ctx context.Context, command string, stdin io.Reader) ([]byte, []byte, error) {
	switch command {
	case Command:
		runner.probes.Add(1)
		return runner.machine, nil, runner.machineErr
	case UpdatesCommand:
		runner.updateChecks.Add(1)
		if runner.releaseUpdate != nil {
			select {
			case <-runner.releaseUpdate:
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			}
		}
		return runner.updates, nil, nil
	}
	return nil, nil, errors.New("unexpected command")
}

func (runner *fakeRunner) Stream(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not used")
}

type reports struct {
	mutex sync.Mutex
	seen  []Report
}

func (published *reports) publish(report Report) {
	published.mutex.Lock()
	defer published.mutex.Unlock()
	published.seen = append(published.seen, report)
}

func (published *reports) last() Report {
	published.mutex.Lock()
	defer published.mutex.Unlock()
	if len(published.seen) == 0 {
		return Report{}
	}
	return published.seen[len(published.seen)-1]
}

func (published *reports) count() int {
	published.mutex.Lock()
	defer published.mutex.Unlock()
	return len(published.seen)
}

func newTestProber(t *testing.T, runner transport.CommandRunner) (*Prober, *reports) {
	t.Helper()
	published := &reports{}
	prober := NewProber(func(string) (transport.CommandRunner, error) { return runner, nil }, published.publish)
	t.Cleanup(prober.StopAll)
	return prober, published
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

func settled(published *reports) func() bool {
	return func() bool {
		last := published.last()
		return last.State != "" && last.State != StateProbing && !last.CheckingUpdates
	}
}

func TestProbeDescribesTheMachineThenCountsUpdates(t *testing.T) {
	runner := &fakeRunner{
		machine:       readTestdata(t, "ubuntu-ec2.txt"),
		updates:       []byte("apt\nListing...\ncurl/noble-updates 8.5.0 amd64 [upgradable from: 8.4.0]\n"),
		releaseUpdate: make(chan struct{}),
	}
	prober, published := newTestProber(t, runner)
	prober.Probe("machine")

	waitFor(t, "the machine", func() bool { return published.last().State == StateReady })
	report, _ := prober.Report("machine")
	if report.Machine == nil || report.Machine.InstanceType != "t3.xlarge" || !report.CheckingUpdates || report.Updates != nil {
		t.Fatalf("report before the updates %+v", report)
	}
	published.mutex.Lock()
	first := published.seen[0].State
	published.mutex.Unlock()
	if first != StateProbing {
		t.Errorf("first report %q, want probing", first)
	}

	close(runner.releaseUpdate)
	waitFor(t, "the updates", settled(published))
	report, _ = prober.Report("machine")
	if report.Updates == nil || report.Updates.Count != 1 || report.Updates.Manager != "apt" {
		t.Errorf("updates %+v", report.Updates)
	}
	if report.ConnectionID != "machine" || report.ProbedAt.IsZero() {
		t.Errorf("report %+v", report)
	}
}

func TestProbeRunsOnceWhileFresh(t *testing.T) {
	runner := &fakeRunner{machine: readTestdata(t, "ubuntu-ec2.txt")}
	prober, published := newTestProber(t, runner)

	for range 5 {
		prober.Probe("machine")
	}
	waitFor(t, "the probe", settled(published))
	prober.Probe("machine")
	if probes := runner.probes.Load(); probes != 1 {
		t.Errorf("%d probes, want 1", probes)
	}

	clock := time.Now().Add(freshFor + time.Minute)
	prober.mutex.Lock()
	prober.now = func() time.Time { return clock }
	prober.mutex.Unlock()
	prober.Probe("machine")
	waitFor(t, "the second probe", func() bool { return runner.probes.Load() == 2 })
}

func TestForgetMakesTheNextConnectProbeAgain(t *testing.T) {
	runner := &fakeRunner{machine: readTestdata(t, "ubuntu-ec2.txt")}
	prober, published := newTestProber(t, runner)
	prober.Probe("machine")
	waitFor(t, "the probe", settled(published))

	prober.Forget("machine")
	if _, found := prober.Report("machine"); found {
		t.Fatal("a report after Forget")
	}
	prober.Probe("machine")
	waitFor(t, "the second probe", func() bool { return runner.probes.Load() == 2 })
}

func TestProbeKeepsTheLastMachineWhileProbingAgain(t *testing.T) {
	runner := &fakeRunner{machine: readTestdata(t, "ubuntu-ec2.txt")}
	prober, published := newTestProber(t, runner)
	prober.Probe("machine")
	waitFor(t, "the probe", settled(published))

	runner.machineErr = errors.New("connection reset")
	prober.mutex.Lock()
	prober.now = func() time.Time { return time.Now().Add(freshFor + time.Minute) }
	prober.mutex.Unlock()
	prober.Probe("machine")
	waitFor(t, "the failure", func() bool { return published.last().State == StateFailed })

	report, _ := prober.Report("machine")
	if report.Machine == nil || report.Message != "connection reset" {
		t.Errorf("report %+v, want the old machine and the new error", report)
	}
}

func TestProbeStates(t *testing.T) {
	cases := []struct {
		name      string
		runnerFor RunnerFor
		want      string
	}{
		{"ssm", func(string) (transport.CommandRunner, error) { return nil, transport.ErrNoCommands }, StateNoCommands},
		{"closed", func(string) (transport.CommandRunner, error) { return nil, errors.New("no open session") }, StateFailed},
		{"mac", func(string) (transport.CommandRunner, error) {
			return &fakeRunner{machine: readTestdata(t, "darwin.txt")}, nil
		}, StateUnsupported},
	}
	for _, tc := range cases {
		published := &reports{}
		prober := NewProber(tc.runnerFor, published.publish)
		prober.Probe("machine")
		waitFor(t, tc.name, func() bool { return published.count() == 2 })
		if state := published.last().State; state != tc.want {
			t.Errorf("%s: state %q, want %q", tc.name, state, tc.want)
		}
		prober.StopAll()
	}
}

func TestStopAllEndsAProbeWaitingForUpdates(t *testing.T) {
	before := runtime.NumGoroutine()
	runner := &fakeRunner{machine: readTestdata(t, "ubuntu-ec2.txt"), releaseUpdate: make(chan struct{})}
	published := &reports{}
	prober := NewProber(func(string) (transport.CommandRunner, error) { return runner, nil }, published.publish)
	prober.Probe("machine")
	waitFor(t, "the update check", func() bool { return runner.updateChecks.Load() == 1 })

	reported := published.count()
	prober.StopAll()
	prober.Probe("late")
	if published.count() != reported {
		t.Errorf("reports after StopAll")
	}
	waitFor(t, "goroutines to end", func() bool { return runtime.NumGoroutine() <= before })
}
