package probe

import (
	"context"
	"errors"
	"sync"
	"time"

	"mssh/internal/transport"
)

const (
	probeTimeout   = 15 * time.Second
	updatesTimeout = 60 * time.Second
	freshFor       = 10 * time.Minute
)

const (
	StateProbing     = "probing"
	StateReady       = "ready"
	StateUnsupported = "unsupported"
	StateNoCommands  = "no-commands"
	StateFailed      = "failed"
)

type Report struct {
	ConnectionID    string    `json:"connectionId"`
	State           string    `json:"state"`
	Message         string    `json:"message"`
	Machine         *Machine  `json:"machine"`
	Updates         *Updates  `json:"updates"`
	CheckingUpdates bool      `json:"checkingUpdates"`
	ProbedAt        time.Time `json:"probedAt"`
}

type RunnerFor func(connectionID string) (transport.CommandRunner, error)

type Prober struct {
	runnerFor      RunnerFor
	publish        func(Report)
	probeTimeout   time.Duration
	updatesTimeout time.Duration
	now            func() time.Time

	ctx     context.Context
	cancel  context.CancelFunc
	mutex   sync.Mutex
	entries map[string]*entry
	running sync.WaitGroup
}

type entry struct {
	report  Report
	probing bool
}

func NewProber(runnerFor RunnerFor, publish func(Report)) *Prober {
	ctx, cancel := context.WithCancel(context.Background())
	return &Prober{
		runnerFor:      runnerFor,
		publish:        publish,
		probeTimeout:   probeTimeout,
		updatesTimeout: updatesTimeout,
		now:            time.Now,
		ctx:            ctx,
		cancel:         cancel,
		entries:        make(map[string]*entry),
	}
}

func (prober *Prober) Probe(connectionID string) {
	prober.mutex.Lock()
	defer prober.mutex.Unlock()

	if prober.ctx.Err() != nil {
		return
	}
	if existing := prober.entries[connectionID]; existing != nil {
		fresh := existing.report.State == StateReady && prober.now().Sub(existing.report.ProbedAt) < freshFor
		if existing.probing || fresh {
			return
		}
	}

	current := &entry{probing: true, report: Report{ConnectionID: connectionID, State: StateProbing}}
	if previous := prober.entries[connectionID]; previous != nil && previous.report.Machine != nil {
		current.report.Machine = previous.report.Machine
		current.report.Updates = previous.report.Updates
	}
	prober.entries[connectionID] = current
	prober.publish(current.report)

	prober.running.Add(1)
	go prober.run(connectionID, current)
}

func (prober *Prober) Report(connectionID string) (Report, bool) {
	prober.mutex.Lock()
	defer prober.mutex.Unlock()

	current := prober.entries[connectionID]
	if current == nil {
		return Report{}, false
	}
	return current.report, true
}

func (prober *Prober) Forget(connectionID string) {
	prober.mutex.Lock()
	defer prober.mutex.Unlock()
	delete(prober.entries, connectionID)
}

func (prober *Prober) StopAll() {
	prober.mutex.Lock()
	prober.cancel()
	prober.mutex.Unlock()
	prober.running.Wait()
}

func (prober *Prober) run(connectionID string, current *entry) {
	defer prober.running.Done()

	runner, err := prober.runnerFor(connectionID)
	if errors.Is(err, transport.ErrNoCommands) {
		prober.finish(current, StateNoCommands, "this connection kind cannot run commands; use SSM-SSH")
		return
	}
	if err != nil {
		prober.finish(current, StateFailed, err.Error())
		return
	}

	output, err := prober.runCommand(runner, Command, prober.probeTimeout)
	if prober.ctx.Err() != nil {
		return
	}
	if err != nil {
		prober.finish(current, StateFailed, err.Error())
		return
	}
	machine, err := Parse(output)
	if err != nil {
		prober.finish(current, StateUnsupported, err.Error())
		return
	}
	if !prober.update(current, func(report *Report) {
		report.State, report.Message = StateReady, ""
		report.Machine = &machine
		report.ProbedAt = prober.now()
		report.CheckingUpdates = true
	}) {
		return
	}

	output, err = prober.runCommand(runner, UpdatesCommand, prober.updatesTimeout)
	if prober.ctx.Err() != nil {
		return
	}
	var updates *Updates
	if err == nil {
		if parsed, known := ParseUpdates(output); known {
			updates = &parsed
		}
	}
	prober.update(current, func(report *Report) {
		report.Updates = updates
		report.CheckingUpdates = false
	})
	prober.mutex.Lock()
	current.probing = false
	prober.mutex.Unlock()
}

func (prober *Prober) runCommand(runner transport.CommandRunner, command string, limit time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(prober.ctx, limit)
	defer cancel()
	stdout, _, err := runner.Run(ctx, command, nil)
	return stdout, err
}

func (prober *Prober) finish(current *entry, state string, message string) {
	prober.update(current, func(report *Report) {
		report.State, report.Message = state, message
	})
	prober.mutex.Lock()
	current.probing = false
	prober.mutex.Unlock()
}

func (prober *Prober) update(current *entry, change func(*Report)) bool {
	prober.mutex.Lock()
	defer prober.mutex.Unlock()

	if prober.entries[current.report.ConnectionID] != current || prober.ctx.Err() != nil {
		return false
	}
	change(&current.report)
	prober.publish(current.report)
	return true
}
