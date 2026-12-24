package docker

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"mssh/internal/transport"
)

const (
	watchInterval = 5 * time.Second
	checkTimeout  = 20 * time.Second
	actionTimeout = 60 * time.Second
	historySize   = 60
)

const (
	StateReady       = "ready"
	StateUnavailable = "unavailable"
	StateNoCommands  = "no-commands"
	StateFailed      = "failed"
	StateStopped     = "stopped"
)

const noCommandsMessage = "this connection kind cannot run commands; use SSM-SSH for Docker"

type Point struct {
	At          int64   `json:"at"`
	CPUPercent  float64 `json:"cpuPercent"`
	MemoryBytes int64   `json:"memoryBytes"`
}

type Update struct {
	ConnectionID string      `json:"connectionId"`
	State        string      `json:"state"`
	Message      string      `json:"message"`
	Version      string      `json:"version"`
	Containers   []Container `json:"containers"`
	Stats        []Stats     `json:"stats"`
	Measured     bool        `json:"measured"`
	Troubled     int         `json:"troubled"`
	Watching     bool        `json:"watching"`
	CheckedAt    int64       `json:"checkedAt"`
}

type Snapshot struct {
	Latest  Update             `json:"latest"`
	History map[string][]Point `json:"history"`
}

type RunnerFor func(connectionID string) (transport.CommandRunner, error)

type Watcher struct {
	runnerFor     RunnerFor
	publish       func(Update)
	interval      time.Duration
	checkTimeout  time.Duration
	actionTimeout time.Duration
	now           func() time.Time

	ctx      context.Context
	cancel   context.CancelFunc
	mutex    sync.Mutex
	machines map[string]*machine
	running  sync.WaitGroup
}

type machine struct {
	loop      *loop
	checking  bool
	latest    Update
	hasLatest bool
	history   map[string]*ring
}

type loop struct {
	stop context.CancelFunc
	poke chan struct{}
}

type ring struct {
	points []Point
	oldest int
}

func NewWatcher(runnerFor RunnerFor, publish func(Update)) *Watcher {
	ctx, cancel := context.WithCancel(context.Background())
	return &Watcher{
		runnerFor:     runnerFor,
		publish:       publish,
		interval:      watchInterval,
		checkTimeout:  checkTimeout,
		actionTimeout: actionTimeout,
		now:           time.Now,
		ctx:           ctx,
		cancel:        cancel,
		machines:      make(map[string]*machine),
	}
}

func (watcher *Watcher) Watch(connectionID string) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()

	if watcher.ctx.Err() != nil {
		return
	}
	current := watcher.machineOf(connectionID)
	if current.loop != nil {
		return
	}
	loopContext, stop := context.WithCancel(watcher.ctx)
	current.loop = &loop{stop: stop, poke: make(chan struct{}, 1)}
	watcher.running.Add(1)
	go watcher.watch(loopContext, connectionID, current, current.loop)
}

func (watcher *Watcher) Unwatch(connectionID string) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()

	current := watcher.machines[connectionID]
	if current == nil || current.loop == nil {
		return
	}
	current.loop.stop()
	current.loop = nil
	current.latest.Watching = false
}

func (watcher *Watcher) CheckOnce(connectionID string) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()

	if watcher.ctx.Err() != nil {
		return
	}
	current := watcher.machineOf(connectionID)
	if current.loop != nil {
		select {
		case current.loop.poke <- struct{}{}:
		default:
		}
		return
	}
	if current.checking {
		return
	}
	current.checking = true
	watcher.running.Add(1)
	go func() {
		defer watcher.running.Done()
		watcher.check(watcher.ctx, connectionID, current, nil)
		watcher.mutex.Lock()
		current.checking = false
		watcher.mutex.Unlock()
	}()
}

func (watcher *Watcher) Forget(connectionID string) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()

	current := watcher.machines[connectionID]
	if current == nil {
		return
	}
	if current.loop != nil {
		current.loop.stop()
	}
	delete(watcher.machines, connectionID)
	watcher.publish(emptyUpdate(connectionID, StateStopped, ""))
}

func (watcher *Watcher) Latest(connectionID string) (Snapshot, bool) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()

	current := watcher.machines[connectionID]
	if current == nil || !current.hasLatest {
		return Snapshot{}, false
	}
	history := make(map[string][]Point, len(current.history))
	for name, points := range current.history {
		history[name] = points.ordered()
	}
	return Snapshot{Latest: current.latest, History: history}, true
}

func (watcher *Watcher) StopAll() {
	watcher.mutex.Lock()
	watcher.cancel()
	watcher.mutex.Unlock()
	watcher.running.Wait()
}

func (watcher *Watcher) Details(ctx context.Context, connectionID string, name string) (Details, error) {
	command, err := DetailsCommand(name)
	if err != nil {
		return Details{}, err
	}
	runner, err := watcher.runnerFor(connectionID)
	if err != nil {
		return Details{}, err
	}
	runContext, cancel := context.WithTimeout(ctx, watcher.checkTimeout)
	defer cancel()
	stdout, _, err := runner.Run(runContext, command, nil)
	var exitError *transport.ExitError
	if err != nil && !errors.As(err, &exitError) {
		return Details{}, err
	}
	return ParseDetails(stdout, name)
}

func (watcher *Watcher) Act(ctx context.Context, connectionID string, action Action, name string) error {
	command, err := ActionCommand(action, name)
	if err != nil {
		return err
	}
	runner, err := watcher.runnerFor(connectionID)
	if err != nil {
		return err
	}
	runContext, cancel := context.WithTimeout(ctx, watcher.actionTimeout)
	stdout, _, err := runner.Run(runContext, command, nil)
	cancel()
	defer watcher.CheckOnce(connectionID)

	var exitError *transport.ExitError
	if errors.As(err, &exitError) {
		return errors.New(actionFailure(string(stdout), name, err))
	}
	return err
}

func (watcher *Watcher) machineOf(connectionID string) *machine {
	current := watcher.machines[connectionID]
	if current == nil {
		current = &machine{history: make(map[string]*ring)}
		watcher.machines[connectionID] = current
	}
	return current
}

func (watcher *Watcher) watch(ctx context.Context, connectionID string, current *machine, own *loop) {
	defer watcher.running.Done()
	defer own.stop()

	ticker := time.NewTicker(watcher.interval)
	defer ticker.Stop()

	for {
		if watcher.check(ctx, connectionID, current, own) {
			watcher.mutex.Lock()
			if current.loop == own {
				current.loop = nil
			}
			watcher.mutex.Unlock()
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-own.poke:
		}
	}
}

func (watcher *Watcher) check(ctx context.Context, connectionID string, current *machine, own *loop) bool {
	runner, err := watcher.runnerFor(connectionID)
	if errors.Is(err, transport.ErrNoCommands) {
		watcher.report(connectionID, current, emptyUpdate(connectionID, StateNoCommands, noCommandsMessage), nil)
		return true
	}
	if err != nil {
		watcher.mutex.Lock()
		if watcher.machines[connectionID] == current {
			delete(watcher.machines, connectionID)
			watcher.publish(emptyUpdate(connectionID, StateStopped, ""))
		}
		watcher.mutex.Unlock()
		return true
	}

	command := ListCommand()
	if own != nil {
		command = OverviewCommand()
	}
	runContext, cancel := context.WithTimeout(ctx, watcher.checkTimeout)
	stdout, _, err := runner.Run(runContext, command, nil)
	cancel()
	if ctx.Err() != nil {
		return true
	}
	var exitError *transport.ExitError
	if err != nil && !errors.As(err, &exitError) {
		watcher.report(connectionID, current, Update{State: StateFailed, Message: err.Error()}, nil)
		return false
	}

	overview, err := ParseOverview(stdout)
	var notAvailable *Unavailable
	if errors.As(err, &notAvailable) {
		watcher.report(connectionID, current, emptyUpdate(connectionID, StateUnavailable, notAvailable.Reason), nil)
		return false
	}
	if err != nil {
		watcher.report(connectionID, current, Update{State: StateFailed, Message: err.Error()}, nil)
		return false
	}
	watcher.report(connectionID, current, Update{State: StateReady, Measured: own != nil}, &overview)
	return false
}

func (watcher *Watcher) report(connectionID string, current *machine, update Update, overview *Overview) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()

	if watcher.machines[connectionID] != current {
		return
	}
	at := watcher.now()
	update.ConnectionID = connectionID
	update.CheckedAt = at.UnixMilli()
	update.Watching = current.loop != nil

	switch {
	case overview != nil:
		update.Version = overview.Version
		update.Containers = overview.Containers
		update.Stats = []Stats{}
		if update.Measured {
			update.Stats = overview.Stats
			current.record(overview.Stats, at.UnixMilli())
		}
		current.prune(overview.Containers)
	case update.State == StateFailed && current.hasLatest:
		update.Version = current.latest.Version
		update.Containers = current.latest.Containers
		update.Stats = current.latest.Stats
		update.Measured = current.latest.Measured
	default:
		update.Containers, update.Stats = emptyLists(update.Containers, update.Stats)
		if update.State != StateFailed {
			current.history = make(map[string]*ring)
		}
	}
	update.Troubled = troubledCount(update.Containers)

	current.latest, current.hasLatest = update, true
	watcher.publish(update)
}

func (current *machine) record(stats []Stats, at int64) {
	for _, measured := range stats {
		points := current.history[measured.Name]
		if points == nil {
			points = &ring{points: make([]Point, 0, historySize)}
			current.history[measured.Name] = points
		}
		points.add(Point{At: at, CPUPercent: measured.CPUPercent, MemoryBytes: measured.MemoryBytes})
	}
}

func (current *machine) prune(containers []Container) {
	active := make(map[string]bool, len(containers))
	for _, container := range containers {
		if container.Active() {
			active[container.Name] = true
		}
	}
	for name := range current.history {
		if !active[name] {
			delete(current.history, name)
		}
	}
}

func (points *ring) add(point Point) {
	if len(points.points) < historySize {
		points.points = append(points.points, point)
		return
	}
	points.points[points.oldest] = point
	points.oldest = (points.oldest + 1) % historySize
}

func (points *ring) ordered() []Point {
	ordered := make([]Point, 0, len(points.points))
	ordered = append(ordered, points.points[points.oldest:]...)
	return append(ordered, points.points[:points.oldest]...)
}

func troubledCount(containers []Container) int {
	count := 0
	for _, container := range containers {
		if container.Troubled() {
			count++
		}
	}
	return count
}

func emptyUpdate(connectionID string, state string, message string) Update {
	return Update{ConnectionID: connectionID, State: state, Message: message, Containers: []Container{}, Stats: []Stats{}}
}

func emptyLists(containers []Container, stats []Stats) ([]Container, []Stats) {
	if containers == nil {
		containers = []Container{}
	}
	if stats == nil {
		stats = []Stats{}
	}
	return containers, stats
}

func actionFailure(output string, name string, err error) string {
	output = strings.TrimSpace(strings.ReplaceAll(output, "\r", ""))
	if reason := Explain(output, name); reason != "" {
		return reason
	}
	if output != "" {
		return strings.TrimSpace(output[strings.LastIndex(output, "\n")+1:])
	}
	return err.Error()
}
