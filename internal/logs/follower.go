package logs

import (
	"bufio"
	"context"
	"errors"
	"sync"
	"time"
	"unicode/utf8"

	"mssh/internal/remote"
	"mssh/internal/store"
	"mssh/internal/transport"
)

const (
	ringSize      = 1000
	batchInterval = 150 * time.Millisecond
	batchLimit    = 500
	rateWindow    = time.Second
	readBuffer    = 32 << 10
)

const (
	StateStarting      = "starting"
	StateLive          = "live"
	StateEnded         = "ended"
	StateNeedsPassword = "needs-password"
	StateNoCommands    = "no-commands"
	StateFailed        = "failed"
)

var messages = map[string]string{
	StateEnded:      "the log command ended",
	StateNoCommands: "this connection kind cannot run commands; use SSM-SSH for logs",
}

type Update struct {
	ConnectionID string  `json:"connectionId"`
	SourceID     string  `json:"sourceId"`
	Run          int64   `json:"run"`
	State        string  `json:"state"`
	Message      string  `json:"message"`
	First        int64   `json:"first"`
	Lines        []Line  `json:"lines"`
	Dropped      int     `json:"dropped"`
	PerSecond    float64 `json:"perSecond"`
	Errors       int     `json:"errors"`
	Warnings     int     `json:"warnings"`
}

type RunnerFor func(connectionID string) (transport.CommandRunner, error)

type Follower struct {
	runnerFor RunnerFor
	publish   func(Update)
	interval  time.Duration
	now       func() time.Time

	mutex    sync.Mutex
	machines map[string]*following
	runs     int64
	closed   bool
	running  sync.WaitGroup
}

type following struct {
	source  store.LogSource
	run     int64
	cancel  context.CancelFunc
	ended   chan struct{}
	state   string
	message string
	changed bool

	ring    []Line
	oldest  int
	next    int64
	pending []Line
	dropped int

	errors      int
	warnings    int
	read        int
	windowStart time.Time
	perSecond   float64
}

func NewFollower(runnerFor RunnerFor, publish func(Update)) *Follower {
	return &Follower{
		runnerFor: runnerFor,
		publish:   publish,
		interval:  batchInterval,
		now:       time.Now,
		machines:  make(map[string]*following),
	}
}

func (follower *Follower) Follow(connectionID string, source store.LogSource) {
	follower.mutex.Lock()
	defer follower.mutex.Unlock()

	if follower.closed {
		return
	}
	if existing := follower.machines[connectionID]; existing != nil {
		if existing.source == source && (existing.state == StateStarting || existing.state == StateLive) {
			return
		}
		existing.cancel()
	}

	follower.runs++
	ctx, cancel := context.WithCancel(context.Background())
	current := &following{
		source:      source,
		run:         follower.runs,
		cancel:      cancel,
		ended:       make(chan struct{}),
		state:       StateStarting,
		changed:     true,
		windowStart: follower.now(),
	}
	follower.machines[connectionID] = current
	follower.running.Add(2)
	go follower.read(ctx, connectionID, current)
	go follower.flushEvery(ctx, connectionID, current)
}

func (follower *Follower) Stop(connectionID string) {
	follower.mutex.Lock()
	defer follower.mutex.Unlock()

	if current := follower.machines[connectionID]; current != nil {
		current.cancel()
		delete(follower.machines, connectionID)
	}
}

func (follower *Follower) StopAll() {
	follower.mutex.Lock()
	follower.closed = true
	for connectionID, current := range follower.machines {
		current.cancel()
		delete(follower.machines, connectionID)
	}
	follower.mutex.Unlock()
	follower.running.Wait()
}

func (follower *Follower) Snapshot(connectionID string) (Update, bool) {
	follower.mutex.Lock()
	defer follower.mutex.Unlock()

	current := follower.machines[connectionID]
	if current == nil {
		return Update{}, false
	}
	lines := make([]Line, 0, len(current.ring))
	lines = append(lines, current.ring[current.oldest:]...)
	lines = append(lines, current.ring[:current.oldest]...)
	return Update{
		ConnectionID: connectionID,
		SourceID:     current.source.ID,
		Run:          current.run,
		State:        current.state,
		Message:      current.message,
		First:        current.next - int64(len(lines)),
		Lines:        lines,
		PerSecond:    current.perSecond,
		Errors:       current.errors,
		Warnings:     current.warnings,
	}, true
}

func (follower *Follower) SourceOf(connectionID string) (store.LogSource, bool) {
	follower.mutex.Lock()
	defer follower.mutex.Unlock()

	current := follower.machines[connectionID]
	if current == nil {
		return store.LogSource{}, false
	}
	return current.source, true
}

func (follower *Follower) Clear(connectionID string) {
	follower.mutex.Lock()
	defer follower.mutex.Unlock()

	if current := follower.machines[connectionID]; current != nil {
		current.ring, current.oldest = nil, 0
		current.pending, current.dropped = nil, 0
		current.errors, current.warnings = 0, 0
	}
}

func (follower *Follower) read(ctx context.Context, connectionID string, current *following) {
	defer follower.running.Done()
	defer close(current.ended)

	runner, err := follower.runnerFor(connectionID)
	if errors.Is(err, transport.ErrNoCommands) {
		follower.finish(current, StateNoCommands, "")
		return
	}
	if err != nil {
		follower.finish(current, StateFailed, err.Error())
		return
	}
	command, err := Command(current.source, true)
	if err != nil {
		follower.finish(current, StateFailed, err.Error())
		return
	}
	stream, err := runner.Stream(ctx, command)
	if err != nil {
		if ctx.Err() == nil {
			follower.finish(current, StateFailed, err.Error())
		}
		return
	}
	defer func() { _ = stream.Close() }()
	follower.finish(current, StateLive, "")

	reader := bufio.NewReaderSize(stream, readBuffer)
	first := true
	last := ""
	for {
		text, err := readLine(reader)
		if text != "" || err == nil {
			if first && current.source.UseSudo && remote.IsSudoPasswordRequired([]byte(text)) {
				follower.finish(current, StateNeedsPassword, needsPasswordMessage(current.source.Kind))
				return
			}
			first = false
			last = text
			follower.add(current, Classify(text))
		}
		if err != nil {
			if ctx.Err() == nil {
				follower.finish(current, StateEnded, explainFailure(current.source, last))
			}
			return
		}
	}
}

func readLine(reader *bufio.Reader) (string, error) {
	piece, more, err := reader.ReadLine()
	if err != nil || !more {
		return string(piece), err
	}
	limit := MaxLineBytes + utf8.UTFMax
	line := append(make([]byte, 0, limit), piece...)
	for more {
		piece, more, err = reader.ReadLine()
		if room := limit - len(line); room > 0 {
			line = append(line, piece[:min(room, len(piece))]...)
		}
		if err != nil {
			break
		}
	}
	return string(line), err
}

func (follower *Follower) add(current *following, line Line) {
	follower.mutex.Lock()
	defer follower.mutex.Unlock()

	current.read++
	switch line.Level {
	case LevelError:
		current.errors++
	case LevelWarn:
		current.warnings++
	}
	current.pending = append(current.pending, line)
	if len(current.pending) >= 2*batchLimit {
		cut := len(current.pending) - batchLimit
		current.dropped += cut
		current.pending = append(current.pending[:0], current.pending[cut:]...)
	}
}

func (follower *Follower) finish(current *following, state, message string) {
	follower.mutex.Lock()
	defer follower.mutex.Unlock()

	if message == "" {
		message = messages[state]
	}
	current.state, current.message, current.changed = state, message, true
}

func (follower *Follower) flushEvery(ctx context.Context, connectionID string, current *following) {
	defer follower.running.Done()

	ticker := time.NewTicker(follower.interval)
	defer ticker.Stop()

	follower.flush(connectionID, current)
	for {
		select {
		case <-ctx.Done():
			return
		case <-current.ended:
			if ctx.Err() == nil {
				follower.flush(connectionID, current)
			}
			return
		case <-ticker.C:
			follower.flush(connectionID, current)
		}
	}
}

func (follower *Follower) flush(connectionID string, current *following) {
	follower.mutex.Lock()
	defer follower.mutex.Unlock()

	if follower.machines[connectionID] != current {
		return
	}

	now := follower.now()
	rateChanged := false
	if elapsed := now.Sub(current.windowStart); elapsed >= rateWindow {
		perSecond := float64(current.read) / elapsed.Seconds()
		rateChanged = perSecond != current.perSecond
		current.perSecond, current.read, current.windowStart = perSecond, 0, now
	}

	if len(current.pending) == 0 && !current.changed && !rateChanged {
		return
	}

	batch := current.pending
	dropped := current.dropped
	if len(batch) > batchLimit {
		dropped += len(batch) - batchLimit
		batch = batch[len(batch)-batchLimit:]
	}
	update := Update{
		ConnectionID: connectionID,
		SourceID:     current.source.ID,
		Run:          current.run,
		State:        current.state,
		Message:      current.message,
		First:        current.next,
		Lines:        batch,
		Dropped:      dropped,
		PerSecond:    current.perSecond,
		Errors:       current.errors,
		Warnings:     current.warnings,
	}
	if update.Lines == nil {
		update.Lines = []Line{}
	}
	for _, line := range batch {
		current.keep(line)
	}
	current.pending, current.dropped, current.changed = nil, 0, false
	follower.publish(update)
}

func (current *following) keep(line Line) {
	current.next++
	if current.ring == nil {
		current.ring = make([]Line, 0, ringSize)
	}
	if len(current.ring) < ringSize {
		current.ring = append(current.ring, line)
		return
	}
	current.ring[current.oldest] = line
	current.oldest = (current.oldest + 1) % ringSize
}
