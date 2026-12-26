package docker

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mssh/internal/transport"
)

type fakeRunner struct {
	mutex    sync.Mutex
	answer   func(command string) ([]byte, error)
	commands []string
	running  atomic.Int32
	most     atomic.Int32
	delay    time.Duration
}

func (runner *fakeRunner) Run(ctx context.Context, command string, stdin io.Reader) ([]byte, []byte, error) {
	open := runner.running.Add(1)
	defer runner.running.Add(-1)
	for {
		most := runner.most.Load()
		if open <= most || runner.most.CompareAndSwap(most, open) {
			break
		}
	}
	runner.mutex.Lock()
	runner.commands = append(runner.commands, command)
	answer := runner.answer
	runner.mutex.Unlock()
	if runner.delay > 0 {
		select {
		case <-time.After(runner.delay):
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	output, err := answer(command)
	return output, nil, err
}

func (runner *fakeRunner) Stream(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not used")
}

func (runner *fakeRunner) count(command string) int {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()
	count := 0
	for _, ran := range runner.commands {
		if ran == command {
			count++
		}
	}
	return count
}

func (runner *fakeRunner) total() int {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()
	return len(runner.commands)
}

type published struct {
	mutex   sync.Mutex
	updates []Update
}

func (recorder *published) add(update Update) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.updates = append(recorder.updates, update)
}

func (recorder *published) all() []Update {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return append([]Update(nil), recorder.updates...)
}

func (recorder *published) last() (Update, bool) {
	updates := recorder.all()
	if len(updates) == 0 {
		return Update{}, false
	}
	return updates[len(updates)-1], true
}

func realDocker(t *testing.T) func(string) ([]byte, error) {
	withStats := overviewOutput(t, true)
	withoutStats := overviewOutput(t, false)
	return func(command string) ([]byte, error) {
		if command == OverviewCommand() {
			return withStats, nil
		}
		if command == ListCommand() {
			return withoutStats, nil
		}
		return []byte("ok\n"), nil
	}
}

func newTestWatcher(t *testing.T, runnerFor RunnerFor) (*Watcher, *published) {
	t.Helper()
	recorder := &published{}
	watcher := NewWatcher(runnerFor, recorder.add)
	watcher.interval = time.Millisecond
	watcher.checkTimeout = time.Second
	watcher.actionTimeout = time.Second
	var ticks atomic.Int64
	start := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	watcher.now = func() time.Time { return start.Add(time.Duration(ticks.Add(1)) * 5 * time.Second) }
	t.Cleanup(watcher.StopAll)
	return watcher, recorder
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

func TestWatchPublishesContainersWithStats(t *testing.T) {
	runner := &fakeRunner{answer: realDocker(t)}
	watcher, recorder := newTestWatcher(t, always(runner))
	watcher.Watch("machine")

	waitFor(t, "two updates", func() bool { return len(recorder.all()) >= 2 })
	update := recorder.all()[0]
	if update.ConnectionID != "machine" || update.State != StateReady || !update.Measured || !update.Watching {
		t.Fatalf("update = %+v", update)
	}
	if update.Version != "29.8.2" || len(update.Containers) != 5 || len(update.Stats) != 2 {
		t.Fatalf("version %q, %d containers, %d stats", update.Version, len(update.Containers), len(update.Stats))
	}
	if update.Troubled != 2 {
		t.Errorf("troubled = %d, want 2 (job exited 3, crash restarting)", update.Troubled)
	}
	if update.CheckedAt == 0 {
		t.Error("no check time")
	}
	if runner.count(ListCommand()) != 0 {
		t.Error("watching ran the list command")
	}
}

func TestWatchTwiceRunsOneLoop(t *testing.T) {
	runner := &fakeRunner{answer: realDocker(t), delay: 2 * time.Millisecond}
	watcher, _ := newTestWatcher(t, always(runner))
	for range 5 {
		watcher.Watch("machine")
	}
	waitFor(t, "ten checks", func() bool { return runner.total() >= 10 })
	if most := runner.most.Load(); most != 1 {
		t.Fatalf("%d commands ran at once for one machine, want 1", most)
	}
}

func TestUnwatchStops(t *testing.T) {
	runner := &fakeRunner{answer: realDocker(t)}
	watcher, _ := newTestWatcher(t, always(runner))
	watcher.Watch("machine")
	waitFor(t, "three checks", func() bool { return runner.total() >= 3 })

	watcher.Unwatch("machine")
	time.Sleep(5 * time.Millisecond)
	stopped := runner.total()
	time.Sleep(20 * time.Millisecond)
	if after := runner.total(); after != stopped {
		t.Fatalf("%d checks after Unwatch", after-stopped)
	}
	snapshot, found := watcher.Latest("machine")
	if !found || snapshot.Latest.Watching {
		t.Fatalf("snapshot after Unwatch = %+v, %v; want kept and not watching", snapshot.Latest, found)
	}
}

func TestCheckOnceListsWithoutStats(t *testing.T) {
	runner := &fakeRunner{answer: realDocker(t)}
	watcher, recorder := newTestWatcher(t, always(runner))
	watcher.CheckOnce("machine")

	waitFor(t, "one update", func() bool { return len(recorder.all()) == 1 })
	update := recorder.all()[0]
	if update.State != StateReady || update.Measured || update.Watching || len(update.Stats) != 0 || update.Stats == nil {
		t.Fatalf("update = %+v", update)
	}
	if update.Troubled != 2 || len(update.Containers) != 5 {
		t.Fatalf("troubled %d, containers %d", update.Troubled, len(update.Containers))
	}
	if runner.count(OverviewCommand()) != 0 || runner.count(ListCommand()) != 1 {
		t.Fatalf("commands = %v", runner.commands)
	}
	snapshot, _ := watcher.Latest("machine")
	if len(snapshot.History) != 0 {
		t.Errorf("a check without stats left history %v", snapshot.History)
	}
}

func TestCheckOnceWhileWatchingChecksAtOnce(t *testing.T) {
	runner := &fakeRunner{answer: realDocker(t)}
	watcher, recorder := newTestWatcher(t, always(runner))
	watcher.interval = time.Hour
	watcher.Watch("machine")
	waitFor(t, "the first check", func() bool { return len(recorder.all()) == 1 })

	watcher.CheckOnce("machine")
	waitFor(t, "a second check", func() bool { return len(recorder.all()) == 2 })
	if runner.count(ListCommand()) != 0 || runner.count(OverviewCommand()) != 2 {
		t.Fatalf("commands = %v", runner.commands)
	}
}

func TestWatchExplainsWhyDockerIsUnavailable(t *testing.T) {
	denied := "@@version\npermission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock\n"
	runner := &fakeRunner{answer: func(string) ([]byte, error) {
		return []byte(denied), &transport.ExitError{Code: 1}
	}}
	watcher, recorder := newTestWatcher(t, always(runner))
	watcher.CheckOnce("machine")

	waitFor(t, "one update", func() bool { return len(recorder.all()) == 1 })
	update := recorder.all()[0]
	if update.State != StateUnavailable || !strings.Contains(update.Message, "docker group") {
		t.Fatalf("update = %+v", update)
	}
	if update.Containers == nil || update.Stats == nil || update.Troubled != 0 {
		t.Fatalf("lists = %v %v, troubled %d", update.Containers, update.Stats, update.Troubled)
	}
}

func TestWatchKeepsTheLastContainersWhenACheckFails(t *testing.T) {
	var fail atomic.Bool
	answer := realDocker(t)
	runner := &fakeRunner{answer: func(command string) ([]byte, error) {
		if fail.Load() {
			return nil, context.DeadlineExceeded
		}
		return answer(command)
	}}
	watcher, recorder := newTestWatcher(t, always(runner))
	watcher.Watch("machine")
	waitFor(t, "a ready update", func() bool { return len(recorder.all()) >= 1 })

	fail.Store(true)
	waitFor(t, "a failed update", func() bool {
		update, _ := recorder.last()
		return update.State == StateFailed
	})
	update, _ := recorder.last()
	if len(update.Containers) != 5 || update.Troubled != 2 || update.Message == "" {
		t.Fatalf("failed update = %+v", update)
	}
}

func TestWatchStopsWhenTheConnectionCannotRunCommands(t *testing.T) {
	watcher, recorder := newTestWatcher(t, func(string) (transport.CommandRunner, error) {
		return nil, transport.ErrNoCommands
	})
	watcher.Watch("machine")
	waitFor(t, "one update", func() bool { return len(recorder.all()) == 1 })
	update := recorder.all()[0]
	if update.State != StateNoCommands || update.Message == "" {
		t.Fatalf("update = %+v", update)
	}
	time.Sleep(10 * time.Millisecond)
	if count := len(recorder.all()); count != 1 {
		t.Fatalf("%d updates, want 1", count)
	}
	watcher.mutex.Lock()
	looping := watcher.machines["machine"].loop != nil
	watcher.mutex.Unlock()
	if looping {
		t.Error("the loop is still marked as running")
	}
}

func TestWatchForgetsAClosedSession(t *testing.T) {
	var closed atomic.Bool
	runner := &fakeRunner{answer: realDocker(t)}
	watcher, recorder := newTestWatcher(t, func(string) (transport.CommandRunner, error) {
		if closed.Load() {
			return nil, errors.New("connection machine has no open session")
		}
		return runner, nil
	})
	watcher.Watch("machine")
	waitFor(t, "one update", func() bool { return len(recorder.all()) >= 1 })

	closed.Store(true)
	waitFor(t, "a stopped update", func() bool {
		update, _ := recorder.last()
		return update.State == StateStopped
	})
	if _, found := watcher.Latest("machine"); found {
		t.Error("the snapshot is still there")
	}
}

func TestWatchKeepsSixtyPointsAndDropsGoneContainers(t *testing.T) {
	var gone atomic.Bool
	answer := realDocker(t)
	runner := &fakeRunner{answer: func(command string) ([]byte, error) {
		output, err := answer(command)
		if gone.Load() {
			text := strings.Split(string(output), "\n")
			kept := make([]string, 0, len(text))
			for _, line := range text {
				if !strings.Contains(line, "mssh-fixture-web") {
					kept = append(kept, line)
				}
			}
			output = []byte(strings.Join(kept, "\n"))
		}
		return output, err
	}}
	watcher, _ := newTestWatcher(t, always(runner))
	watcher.Watch("machine")
	waitFor(t, "more checks than the history holds", func() bool { return runner.total() > historySize+20 })

	snapshot, _ := watcher.Latest("machine")
	if len(snapshot.History) != 2 {
		t.Fatalf("history for %d containers, want 2", len(snapshot.History))
	}
	cache := snapshot.History["mssh-fixture-cache"]
	if len(cache) != historySize {
		t.Fatalf("cache history holds %d points, want %d", len(cache), historySize)
	}
	for index := 1; index < len(cache); index++ {
		if cache[index].At <= cache[index-1].At {
			t.Fatalf("point %d at %d is not after %d", index, cache[index].At, cache[index-1].At)
		}
	}
	if cache[0].MemoryBytes == 0 {
		t.Error("no memory in the history")
	}

	gone.Store(true)
	checked := runner.total()
	waitFor(t, "two more checks", func() bool { return runner.total() > checked+2 })
	snapshot, _ = watcher.Latest("machine")
	if _, found := snapshot.History["mssh-fixture-web"]; found {
		t.Error("history of a removed container is still kept")
	}
}

func TestActRunsTheCommandAndChecksAgain(t *testing.T) {
	runner := &fakeRunner{answer: realDocker(t)}
	watcher, recorder := newTestWatcher(t, always(runner))

	if err := watcher.Act(context.Background(), "machine", ActionStop, "mssh-fixture-web"); err != nil {
		t.Fatalf("Act: %v", err)
	}
	stop, _ := ActionCommand(ActionStop, "mssh-fixture-web")
	if runner.count(stop) != 1 {
		t.Fatalf("commands = %v", runner.commands)
	}
	waitFor(t, "a check after the action", func() bool { return len(recorder.all()) == 1 })
}

func TestActExplainsAFailure(t *testing.T) {
	missing := fixture(t, "stop-missing.txt")
	runner := &fakeRunner{answer: func(command string) ([]byte, error) {
		if strings.Contains(command, "docker stop") {
			return []byte(missing), &transport.ExitError{Code: 1}
		}
		return realDocker(t)(command)
	}}
	watcher, _ := newTestWatcher(t, always(runner))

	err := watcher.Act(context.Background(), "machine", ActionStop, "mssh-fixture-nope")
	if err == nil || !strings.Contains(err.Error(), "There is no container named mssh-fixture-nope") {
		t.Fatalf("err = %v", err)
	}
}

func TestActRefusesBadInputBeforeRunning(t *testing.T) {
	runner := &fakeRunner{answer: realDocker(t)}
	watcher, _ := newTestWatcher(t, always(runner))

	if err := watcher.Act(context.Background(), "machine", Action("rm"), "web"); !errors.Is(err, ErrBadAction) {
		t.Errorf("rm: err = %v", err)
	}
	if err := watcher.Act(context.Background(), "machine", ActionStop, "a;reboot"); !errors.Is(err, ErrBadName) {
		t.Errorf("bad name: err = %v", err)
	}
	if runner.total() != 0 {
		t.Fatalf("commands ran: %v", runner.commands)
	}
}

func TestDetailsReadsInspectAndLogs(t *testing.T) {
	output := fixture(t, "inspect-cache.json") + logsMarker + "\n" + fixture(t, "logs-web.txt")
	runner := &fakeRunner{answer: func(string) ([]byte, error) { return []byte(output), nil }}
	watcher, _ := newTestWatcher(t, always(runner))

	details, err := watcher.Details(context.Background(), "machine", "mssh-fixture-cache")
	if err != nil {
		t.Fatalf("Details: %v", err)
	}
	if details.Name != "mssh-fixture-cache" || len(details.Logs) != 11 {
		t.Fatalf("details = %s with %d log lines", details.Name, len(details.Logs))
	}
}

func TestForgetPublishesStoppedAndDropsTheSnapshot(t *testing.T) {
	runner := &fakeRunner{answer: realDocker(t)}
	watcher, recorder := newTestWatcher(t, always(runner))
	watcher.Watch("machine")
	waitFor(t, "one update", func() bool { return len(recorder.all()) >= 1 })

	watcher.Forget("machine")
	if _, found := watcher.Latest("machine"); found {
		t.Fatal("the snapshot is still there")
	}
	waitFor(t, "a stopped update", func() bool {
		for _, update := range recorder.all() {
			if update.State == StateStopped {
				return true
			}
		}
		return false
	})
	time.Sleep(5 * time.Millisecond)
	checked := runner.total()
	time.Sleep(20 * time.Millisecond)
	if runner.total() != checked {
		t.Fatal("the loop kept checking after Forget")
	}
}

func TestHistoryEndsWhenAContainerStops(t *testing.T) {
	current := &machine{history: make(map[string]*ring)}
	current.record([]Stats{{Name: "web"}, {Name: "cache"}, {Name: "slow"}}, 1)
	current.prune([]Container{
		{Name: "web", State: "exited"},
		{Name: "cache", State: "running"},
		{Name: "slow", State: "paused"},
	})
	if _, found := current.history["web"]; found {
		t.Error("history of a stopped container is still kept")
	}
	for _, name := range []string{"cache", "slow"} {
		if _, found := current.history[name]; !found {
			t.Errorf("history of %s was dropped while it is active", name)
		}
	}
}
