package logs

import (
	"context"
	"errors"
	"strings"
	"time"

	"mssh/internal/remote"
	"mssh/internal/store"
	"mssh/internal/transport"
)

const (
	PreviewReady   = "ready"
	PreviewInvalid = "invalid"
	PreviewTimeout = 10 * time.Second
)

type Preview struct {
	State   string `json:"state"`
	Message string `json:"message"`
	Lines   []Line `json:"lines"`
}

func PreviewInput(ctx context.Context, runnerFor RunnerFor, connectionID string, input store.LogSourceInput) Preview {
	normalized, err := input.Normalized()
	if err != nil {
		message := strings.TrimPrefix(err.Error(), store.ErrInvalidLogSource.Error()+": ")
		return Preview{State: PreviewInvalid, Message: message, Lines: []Line{}}
	}
	runner, err := runnerFor(connectionID)
	if errors.Is(err, transport.ErrNoCommands) {
		return Preview{State: StateNoCommands, Message: messages[StateNoCommands], Lines: []Line{}}
	}
	if err != nil {
		return Preview{State: StateFailed, Message: err.Error(), Lines: []Line{}}
	}
	source := store.LogSource{Kind: normalized.Kind, Target: normalized.Target, UseSudo: normalized.UseSudo}
	return ReadPreview(ctx, runner, source)
}

func ReadPreview(ctx context.Context, runner transport.CommandRunner, source store.LogSource) Preview {
	command, err := Command(source, false)
	if err != nil {
		return Preview{State: StateFailed, Message: err.Error(), Lines: []Line{}}
	}
	ctx, cancel := context.WithTimeout(ctx, PreviewTimeout)
	defer cancel()

	stdout, _, err := runner.Run(ctx, command, nil)
	lines := previewLines(stdout)

	if source.UseSudo && remote.IsSudoPasswordRequired(stdout) {
		return Preview{State: StateNeedsPassword, Message: needsPasswordMessage(source.Kind), Lines: []Line{}}
	}
	if errors.Is(err, transport.ErrNoCommands) {
		return Preview{State: StateNoCommands, Message: messages[StateNoCommands], Lines: []Line{}}
	}
	var exitError *transport.ExitError
	if errors.As(err, &exitError) {
		message := explainFailure(source, string(stdout))
		if message == "" && len(lines) > 0 {
			message = lines[len(lines)-1].Text
		}
		if message == "" {
			message = err.Error()
		}
		return Preview{State: StateFailed, Message: message, Lines: []Line{}}
	}
	if err != nil {
		return Preview{State: StateFailed, Message: err.Error(), Lines: []Line{}}
	}
	if source.Kind == store.LogSourceSystemd {
		if message := explainFailure(source, string(stdout)); message != "" {
			return Preview{State: StateFailed, Message: message, Lines: []Line{}}
		}
	}
	if journalIsEmpty(source, string(stdout)) {
		return Preview{State: PreviewReady, Message: emptyJournalMessage(source), Lines: []Line{}}
	}
	return Preview{State: PreviewReady, Lines: lines}
}

func previewLines(output []byte) []Line {
	lines := []Line{}
	for _, text := range strings.Split(strings.TrimRight(string(output), "\r\n"), "\n") {
		if strings.TrimSpace(text) == "" {
			continue
		}
		lines = append(lines, Classify(text))
	}
	if len(lines) > PreviewLines {
		lines = lines[len(lines)-PreviewLines:]
	}
	return lines
}
