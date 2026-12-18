package logs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"mssh/internal/store"
)

func TestShown(t *testing.T) {
	cases := []struct {
		source store.LogSource
		follow bool
		want   string
	}{
		{store.LogSource{Kind: store.LogSourceFile, Target: "/var/log/nginx/access.log"}, true,
			"tail -n 500 -F /var/log/nginx/access.log"},
		{store.LogSource{Kind: store.LogSourceFile, Target: "/var/log/nginx/access.log"}, false,
			"tail -n 3 /var/log/nginx/access.log"},
		{store.LogSource{Kind: store.LogSourceFile, Target: "/srv/my app/it's.log", UseSudo: true}, true,
			`sudo -n tail -n 500 -F '/srv/my app/it'\''s.log'`},
		{store.LogSource{Kind: store.LogSourceSystemd, Target: "nginx"}, true,
			"journalctl -u nginx -n 500 -f --no-pager"},
		{store.LogSource{Kind: store.LogSourceSystemd, Target: "getty@tty1.service", UseSudo: true}, false,
			"sudo -n journalctl -u getty@tty1.service -n 3 --no-pager"},
		{store.LogSource{Kind: store.LogSourceDocker, Target: "web_1"}, true,
			"docker logs -f --tail 500 web_1"},
		{store.LogSource{Kind: store.LogSourceDocker, Target: "web_1", UseSudo: true}, false,
			"sudo -n docker logs --tail 3 web_1"},
	}
	for _, testCase := range cases {
		got, err := Shown(testCase.source, testCase.follow)
		if err != nil || got != testCase.want {
			t.Errorf("Shown(%+v, %v) = %q, %v, want %q", testCase.source, testCase.follow, got, err, testCase.want)
		}
	}
}

func TestCommandWrapsTheShownCommand(t *testing.T) {
	source := store.LogSource{Kind: store.LogSourceDocker, Target: "web", UseSudo: true}
	got, err := Command(source, true)
	want := `sh -c 'exec sudo -n docker logs -f --tail 500 web 2>&1'`
	if err != nil || got != want {
		t.Errorf("Command = %q, %v, want %q", got, err, want)
	}
}

func TestUnknownKindHasNoCommand(t *testing.T) {
	for _, kind := range []store.LogSourceKind{"", "command"} {
		if _, err := Command(store.LogSource{Kind: kind, Target: "/var/log/syslog"}, true); err == nil {
			t.Errorf("kind %q gave a command", kind)
		}
	}
}

func runPreview(t *testing.T, target string) string {
	t.Helper()
	command, err := Command(store.LogSource{Kind: store.LogSourceFile, Target: target}, false)
	if err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command("sh", "-c", command).Output()
	if err != nil && len(output) == 0 {
		t.Fatalf("sh: %v", err)
	}
	return string(output)
}

func TestPreviewRunsInARealShell(t *testing.T) {
	if _, err := exec.LookPath("tail"); err != nil {
		t.Skip("no tail on this machine")
	}
	directory := t.TempDir()

	for _, name := range []string{"app.log", "my app's.log", "x'; echo pwned; '"} {
		path := filepath.Join(directory, name)
		if err := os.WriteFile(path, []byte("one\ntwo\nthree\nfour\nfive\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := runPreview(t, path); got != "three\nfour\nfive\n" {
			t.Errorf("preview of %q = %q, want the last three lines", name, got)
		}
	}

	missing := runPreview(t, filepath.Join(directory, "missing.log"))
	if !strings.Contains(missing, "No such file") {
		t.Errorf("the error of tail did not reach stdout: %q", missing)
	}
	if strings.Contains(missing, "pwned") {
		t.Error("the target ran as a command")
	}
}
