package logs

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"mssh/internal/store"
	"mssh/internal/transport"
)

type runOnce struct {
	stdout   string
	err      error
	command  string
	deadline time.Time
}

func (runner *runOnce) Run(ctx context.Context, command string, _ io.Reader) ([]byte, []byte, error) {
	runner.command = command
	runner.deadline, _ = ctx.Deadline()
	return []byte(runner.stdout), nil, runner.err
}

func (runner *runOnce) Stream(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not used")
}

func fileSource(target string, sudo bool) store.LogSource {
	return store.LogSource{Kind: store.LogSourceFile, Target: target, UseSudo: sudo}
}

func TestPreviewKeepsTheLastThreeLines(t *testing.T) {
	runner := &runOnce{stdout: "one\n\ntwo ERROR here\nthree\nfour WARN\n"}
	preview := ReadPreview(context.Background(), runner, fileSource("/var/log/app.log", false))

	if preview.State != PreviewReady {
		t.Fatalf("state = %q, want %q", preview.State, PreviewReady)
	}
	var texts []string
	for _, line := range preview.Lines {
		texts = append(texts, line.Text)
	}
	if got := strings.Join(texts, "|"); got != "two ERROR here|three|four WARN" {
		t.Fatalf("lines = %q", got)
	}
	if preview.Lines[0].Level != LevelError || preview.Lines[2].Level != LevelWarn {
		t.Fatalf("levels = %q, %q", preview.Lines[0].Level, preview.Lines[2].Level)
	}
	if want := "sh -c 'exec tail -n 3 /var/log/app.log 2>&1'"; runner.command != want {
		t.Fatalf("command = %q, want %q", runner.command, want)
	}
	if runner.deadline.IsZero() || time.Until(runner.deadline) > PreviewTimeout {
		t.Fatalf("deadline = %v, want one within %s", runner.deadline, PreviewTimeout)
	}
}

func TestPreviewOfAnEmptyLogIsReadyWithNoLines(t *testing.T) {
	preview := ReadPreview(context.Background(), &runOnce{}, fileSource("/var/log/empty.log", false))
	if preview.State != PreviewReady || preview.Lines == nil || len(preview.Lines) != 0 {
		t.Fatalf("preview = %+v, want ready with an empty list", preview)
	}
}

func TestPreviewSaysWhenSudoWantsAPassword(t *testing.T) {
	runner := &runOnce{
		stdout: "sudo: a password is required\n",
		err:    &transport.ExitError{Code: 1},
	}
	preview := ReadPreview(context.Background(), runner, fileSource("/var/log/auth.log", true))
	if preview.State != StateNeedsPassword || len(preview.Lines) != 0 {
		t.Fatalf("preview = %+v, want needs-password", preview)
	}
	if !strings.HasPrefix(runner.command, "sh -c 'exec sudo -n tail") {
		t.Fatalf("command = %q, want sudo -n", runner.command)
	}
}

func TestPreviewShowsAnUnknownFailureAsPrinted(t *testing.T) {
	runner := &runOnce{
		stdout: "tail: first line\ntail: /var/log/app.log: file truncated in a strange way\n",
		err:    &transport.ExitError{Code: 1},
	}
	preview := ReadPreview(context.Background(), runner, fileSource("/var/log/app.log", false))
	if preview.State != StateFailed || preview.Message != "tail: /var/log/app.log: file truncated in a strange way" {
		t.Fatalf("preview = %+v, want the last line as printed", preview)
	}
}

func TestPreviewFailureWithoutOutputUsesTheExitStatus(t *testing.T) {
	runner := &runOnce{err: &transport.ExitError{Code: 125}}
	preview := ReadPreview(context.Background(), runner, store.LogSource{Kind: store.LogSourceDocker, Target: "web"})
	if preview.State != StateFailed || !strings.Contains(preview.Message, "125") {
		t.Fatalf("preview = %+v, want the exit status", preview)
	}
}

func TestPreviewWithoutCommands(t *testing.T) {
	preview := ReadPreview(context.Background(), &runOnce{err: transport.ErrNoCommands}, fileSource("/var/log/syslog", false))
	if preview.State != StateNoCommands {
		t.Fatalf("state = %q, want %q", preview.State, StateNoCommands)
	}
}

func TestPreviewOfAnUnknownKindFails(t *testing.T) {
	runner := &runOnce{}
	preview := ReadPreview(context.Background(), runner, store.LogSource{Kind: "command", Target: "ls"})
	if preview.State != StateFailed || runner.command != "" {
		t.Fatalf("preview = %+v, command = %q; want a failure without running anything", preview, runner.command)
	}
}

func TestPreviewInputChecksTheInputFirst(t *testing.T) {
	asked := false
	runnerFor := func(string) (transport.CommandRunner, error) {
		asked = true
		return &runOnce{}, nil
	}
	preview := PreviewInput(context.Background(), runnerFor, "machine",
		store.LogSourceInput{Kind: store.LogSourceFile, Target: "var/log/syslog"})
	if preview.State != PreviewInvalid || asked {
		t.Fatalf("preview = %+v, asked = %v; want invalid without a runner", preview, asked)
	}
	if strings.HasPrefix(preview.Message, store.ErrInvalidLogSource.Error()) || !strings.Contains(preview.Message, "absolute path") {
		t.Fatalf("message = %q, want the reason alone", preview.Message)
	}
}

func TestPreviewInputRunsTheTrimmedTarget(t *testing.T) {
	runner := &runOnce{stdout: "Started puma.service\n"}
	runnerFor := func(string) (transport.CommandRunner, error) { return runner, nil }
	preview := PreviewInput(context.Background(), runnerFor, "machine",
		store.LogSourceInput{Kind: store.LogSourceSystemd, Target: "  puma.service ", UseSudo: true})
	if preview.State != PreviewReady || len(preview.Lines) != 1 {
		t.Fatalf("preview = %+v", preview)
	}
	if want := "sh -c 'exec sudo -n journalctl -u puma.service -n 3 --no-pager 2>&1'"; runner.command != want {
		t.Fatalf("command = %q, want %q", runner.command, want)
	}
}

func TestPreviewInputWithoutASession(t *testing.T) {
	runnerFor := func(string) (transport.CommandRunner, error) {
		return nil, errors.New("connection machine has no open session")
	}
	preview := PreviewInput(context.Background(), runnerFor, "machine",
		store.LogSourceInput{Kind: store.LogSourceFile, Target: "/var/log/syslog"})
	if preview.State != StateFailed || !strings.Contains(preview.Message, "no open session") {
		t.Fatalf("preview = %+v", preview)
	}

	runnerFor = func(string) (transport.CommandRunner, error) { return nil, transport.ErrNoCommands }
	preview = PreviewInput(context.Background(), runnerFor, "machine",
		store.LogSourceInput{Kind: store.LogSourceFile, Target: "/var/log/syslog"})
	if preview.State != StateNoCommands {
		t.Fatalf("state = %q, want %q", preview.State, StateNoCommands)
	}
}

func TestPreviewNamesTheGroupForEachKind(t *testing.T) {
	cases := []struct {
		kind  store.LogSourceKind
		group string
	}{
		{store.LogSourceFile, "usermod -aG adm "},
		{store.LogSourceSystemd, "usermod -aG systemd-journal "},
		{store.LogSourceDocker, "usermod -aG docker "},
	}
	for _, testCase := range cases {
		runner := &runOnce{stdout: "sudo: a password is required\n", err: &transport.ExitError{Code: 1}}
		preview := ReadPreview(context.Background(), runner, store.LogSource{Kind: testCase.kind, Target: "web", UseSudo: true})
		if !strings.Contains(preview.Message, testCase.group) {
			t.Errorf("%s: message %q, want %q", testCase.kind, preview.Message, testCase.group)
		}
		if !strings.Contains(preview.Message, "Read with sudo") {
			t.Errorf("%s: message %q does not name the checkbox", testCase.kind, preview.Message)
		}
	}
	runner := &runOnce{stdout: "sudo: a password is required\n", err: &transport.ExitError{Code: 1}}
	preview := ReadPreview(context.Background(), runner, store.LogSource{Kind: store.LogSourceDocker, Target: "web", UseSudo: true})
	if !strings.Contains(preview.Message, "as powerful as root") {
		t.Errorf("docker message %q does not warn about the group", preview.Message)
	}
}
