package logs

import (
	"context"
	"io"
	"strings"
	"testing"

	"mssh/internal/store"
	"mssh/internal/transport"
)

func TestExplainFailure(t *testing.T) {
	file := store.LogSource{Kind: store.LogSourceFile, Target: "/var/log/nginx/access.log"}
	unit := store.LogSource{Kind: store.LogSourceSystemd, Target: "puma.service"}
	container := store.LogSource{Kind: store.LogSourceDocker, Target: "web"}

	cases := []struct {
		name   string
		source store.LogSource
		output string
		want   string
	}{
		{"missing file", file, "tail: cannot open '/var/log/nginx/access.log' for reading: No such file or directory", "/var/log/nginx/access.log does not exist on this machine"},
		{"unreadable file", file, "tail: cannot open '/var/log/nginx/access.log' for reading: Permission denied", "usermod -aG adm"},
		{"folder", store.LogSource{Kind: store.LogSourceFile, Target: "/var/log"}, "tail: error reading '/var/log': Is a directory", "/var/log is a folder"},
		{"no journalctl (dash)", unit, "sh: 1: journalctl: not found", "journalctl is not on this machine"},
		{"no journalctl (bash)", unit, "sh: journalctl: command not found", "journalctl is not on this machine"},
		{"journal without rights", unit, "Hint: You are currently not seeing messages from other users and the system.\n      Users in groups 'adm', 'systemd-journal' can see all messages.\n-- No entries --", "systemd-journal group"},
		{"no container", container, "Error response from daemon: No such container: web", "There is no container named web"},
		{"docker socket", container, "permission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock: Get \"http://%2Fvar%2Frun%2Fdocker.sock/v1.47/containers/web/logs\": dial unix /var/run/docker.sock: connect: permission denied", "docker group"},
		{"no docker", container, "sh: 1: docker: not found", "Docker is not installed"},
		{"something else", file, "tail: inotify cannot be used, reverting to polling", ""},
		{"file words on a container", container, "No such file or directory", ""},
	}
	for _, testCase := range cases {
		got := explainFailure(testCase.source, testCase.output)
		if testCase.want == "" {
			if got != "" {
				t.Errorf("%s: got %q, want no explanation", testCase.name, got)
			}
			continue
		}
		if !strings.Contains(got, testCase.want) {
			t.Errorf("%s: got %q, want it to contain %q", testCase.name, got, testCase.want)
		}
	}
}

func TestPreviewExplainsAMissingFile(t *testing.T) {
	runner := &runOnce{
		stdout: "tail: cannot open '/var/log/nginx/access.log' for reading: No such file or directory\n",
		err:    &transport.ExitError{Code: 1},
	}
	preview := ReadPreview(context.Background(), runner, store.LogSource{Kind: store.LogSourceFile, Target: "/var/log/nginx/access.log"})
	if preview.State != StateFailed || !strings.Contains(preview.Message, "Browse…") {
		t.Fatalf("preview = %+v", preview)
	}
}

func TestPreviewOfAnEmptyJournal(t *testing.T) {
	runner := &runOnce{stdout: "-- No entries --\n"}
	preview := ReadPreview(context.Background(), runner, store.LogSource{Kind: store.LogSourceSystemd, Target: "puma.service"})
	if preview.State != PreviewReady || len(preview.Lines) != 0 || !strings.Contains(preview.Message, "no entries for puma.service") {
		t.Fatalf("preview = %+v", preview)
	}
}

func TestPreviewOfAJournalWithoutRights(t *testing.T) {
	runner := &runOnce{stdout: "Hint: You are currently not seeing messages from other users and the system.\n      Users in groups 'adm', 'systemd-journal' can see all messages.\n-- No entries --\n"}
	preview := ReadPreview(context.Background(), runner, store.LogSource{Kind: store.LogSourceSystemd, Target: "ssh"})
	if preview.State != StateFailed || !strings.Contains(preview.Message, "systemd-journal") {
		t.Fatalf("preview = %+v", preview)
	}
}

func TestFollowerExplainsWhyTheStreamEnded(t *testing.T) {
	runner := newFakeRunner()
	follower, published := newTestFollower(t, always(runner))
	follower.Follow("machine", store.LogSource{ID: "web", Kind: store.LogSourceDocker, Target: "web"})
	runner.waitOpened(t)

	_, _ = io.WriteString(runner.writer(0), "Error response from daemon: No such container: web\n")
	_ = runner.writer(0).Close()
	waitFor(t, "the end", func() bool { return published.last().State == StateEnded })

	if message := published.last().Message; !strings.Contains(message, "There is no container named web") {
		t.Errorf("message %q", message)
	}
	if lines := published.lines(); len(lines) != 1 {
		t.Errorf("the error line should stay in the log too: %+v", lines)
	}
}

func TestFollowerKeepsTheDefaultEndMessage(t *testing.T) {
	runner := newFakeRunner()
	follower, published := newTestFollower(t, always(runner))
	follower.Follow("machine", accessLog)
	runner.waitOpened(t)

	_, _ = io.WriteString(runner.writer(0), "GET / 200\n")
	_ = runner.writer(0).Close()
	waitFor(t, "the end", func() bool { return published.last().State == StateEnded })
	if message := published.last().Message; message != messages[StateEnded] {
		t.Errorf("message %q, want %q", message, messages[StateEnded])
	}
}
