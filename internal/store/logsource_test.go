package store

import (
	"errors"
	"strings"
	"testing"
)

func nginxAccess() LogSourceInput {
	return LogSourceInput{Name: "nginx access", Kind: LogSourceFile, Target: "/var/log/nginx/access.log", Highlight: true}
}

func TestCreateLogSourceKeepsEveryField(t *testing.T) {
	s := openTest(t)
	s.now = func() int64 { return 1_000 }
	_, connection := newConnection(t, s)

	created, err := s.CreateLogSource(connection.ID, LogSourceInput{
		Name: "  app  ", Kind: LogSourceSystemd, Target: " app@2.service ", UseSudo: true, Highlight: true,
	})
	if err != nil {
		t.Fatalf("CreateLogSource: %v", err)
	}
	want := LogSource{
		ID: created.ID, ConnectionID: connection.ID, Name: "app", Kind: LogSourceSystemd,
		Target: "app@2.service", UseSudo: true, Highlight: true, Position: 0, CreatedAt: 1_000,
	}
	if created.ID == "" || created != want {
		t.Fatalf("created %+v, want %+v", created, want)
	}

	read, err := s.GetLogSource(created.ID)
	if err != nil {
		t.Fatalf("GetLogSource: %v", err)
	}
	if read != want {
		t.Errorf("read back %+v, want %+v", read, want)
	}
}

func TestLogSourceNameDefaultsToTheTarget(t *testing.T) {
	s := openTest(t)
	_, connection := newConnection(t, s)

	created, err := s.CreateLogSource(connection.ID, LogSourceInput{Kind: LogSourceDocker, Target: "web"})
	if err != nil {
		t.Fatalf("CreateLogSource: %v", err)
	}
	if created.Name != "web" {
		t.Errorf("name %q, want the target", created.Name)
	}
}

func TestNewLogSourcesGoLastForTheirMachine(t *testing.T) {
	s := openTest(t)
	workspace, first := newConnection(t, s)
	second, err := s.CreateConnection(workspace.ID, ConnectionInput{Name: "web-2", Kind: KindSSH, Target: "10.0.0.2", Username: "deploy"})
	if err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}

	for _, target := range []string{"/var/log/a.log", "/var/log/b.log", "/var/log/c.log"} {
		if _, err := s.CreateLogSource(first.ID, LogSourceInput{Kind: LogSourceFile, Target: target}); err != nil {
			t.Fatalf("CreateLogSource %s: %v", target, err)
		}
	}
	other, err := s.CreateLogSource(second.ID, nginxAccess())
	if err != nil {
		t.Fatalf("CreateLogSource on the second machine: %v", err)
	}
	if other.Position != 0 {
		t.Errorf("the second machine's first source is at %d, want 0", other.Position)
	}

	sources, err := s.ListLogSources(first.ID)
	if err != nil {
		t.Fatalf("ListLogSources: %v", err)
	}
	var targets []string
	for index, source := range sources {
		if source.Position != index {
			t.Errorf("%s at position %d, want %d", source.Target, source.Position, index)
		}
		targets = append(targets, source.Target)
	}
	if got := strings.Join(targets, " "); got != "/var/log/a.log /var/log/b.log /var/log/c.log" {
		t.Errorf("order %s", got)
	}
}

func TestListLogSourcesIsEmptyNotNil(t *testing.T) {
	s := openTest(t)
	_, connection := newConnection(t, s)

	sources, err := s.ListLogSources(connection.ID)
	if err != nil {
		t.Fatalf("ListLogSources: %v", err)
	}
	if sources == nil || len(sources) != 0 {
		t.Errorf("got %#v, want an empty slice", sources)
	}
}

func TestUpdateLogSourceKeepsMachineAndPosition(t *testing.T) {
	s := openTest(t)
	_, connection := newConnection(t, s)
	if _, err := s.CreateLogSource(connection.ID, nginxAccess()); err != nil {
		t.Fatalf("CreateLogSource: %v", err)
	}
	created, err := s.CreateLogSource(connection.ID, nginxAccess())
	if err != nil {
		t.Fatalf("CreateLogSource: %v", err)
	}

	updated, err := s.UpdateLogSource(created.ID, LogSourceInput{
		Name: "worker", Kind: LogSourceDocker, Target: "worker-1", UseSudo: true,
	})
	if err != nil {
		t.Fatalf("UpdateLogSource: %v", err)
	}
	want := LogSource{
		ID: created.ID, ConnectionID: connection.ID, Name: "worker", Kind: LogSourceDocker,
		Target: "worker-1", UseSudo: true, Highlight: false, Position: 1, CreatedAt: created.CreatedAt,
	}
	if updated != want {
		t.Errorf("updated %+v, want %+v", updated, want)
	}
}

func TestMissingLogSourceIsNotFound(t *testing.T) {
	s := openTest(t)

	if _, err := s.GetLogSource("missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetLogSource: %v, want ErrNotFound", err)
	}
	if _, err := s.UpdateLogSource("missing", nginxAccess()); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdateLogSource: %v, want ErrNotFound", err)
	}
	if err := s.DeleteLogSource("missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteLogSource: %v, want ErrNotFound", err)
	}
	if _, err := s.CreateLogSource("missing", nginxAccess()); !errors.Is(err, ErrNotFound) {
		t.Errorf("CreateLogSource on a missing machine: %v, want ErrNotFound", err)
	}
}

func TestDeleteLogSource(t *testing.T) {
	s := openTest(t)
	_, connection := newConnection(t, s)
	created, err := s.CreateLogSource(connection.ID, nginxAccess())
	if err != nil {
		t.Fatalf("CreateLogSource: %v", err)
	}

	if err := s.DeleteLogSource(created.ID); err != nil {
		t.Fatalf("DeleteLogSource: %v", err)
	}
	if _, err := s.GetLogSource(created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("source still there after delete: %v", err)
	}
}

func TestDeletingAMachineDeletesItsLogSources(t *testing.T) {
	s := openTest(t)
	_, connection := newConnection(t, s)
	created, err := s.CreateLogSource(connection.ID, nginxAccess())
	if err != nil {
		t.Fatalf("CreateLogSource: %v", err)
	}

	if err := s.DeleteConnection(connection.ID); err != nil {
		t.Fatalf("DeleteConnection: %v", err)
	}
	if _, err := s.GetLogSource(created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("source outlived its machine: %v", err)
	}
}

func TestLogSourceInputIsChecked(t *testing.T) {
	s := openTest(t)
	_, connection := newConnection(t, s)
	existing, err := s.CreateLogSource(connection.ID, nginxAccess())
	if err != nil {
		t.Fatalf("CreateLogSource: %v", err)
	}

	cases := map[string]LogSourceInput{
		"unknown kind":            {Kind: "command", Target: "tail -f /var/log/syslog"},
		"empty kind":              {Target: "/var/log/syslog"},
		"blank target":            {Kind: LogSourceFile, Target: "   "},
		"relative file":           {Kind: LogSourceFile, Target: "log/production.log"},
		"home file":               {Kind: LogSourceFile, Target: "~/app/log/production.log"},
		"line break in file":      {Kind: LogSourceFile, Target: "/var/log/a.log\nrm -rf /"},
		"NUL in file":             {Kind: LogSourceFile, Target: "/var/log/a.log\x00"},
		"too long file":           {Kind: LogSourceFile, Target: "/" + strings.Repeat("a", maxLogSourceTarget)},
		"unit with a space":       {Kind: LogSourceSystemd, Target: "nginx service"},
		"unit with a semicolon":   {Kind: LogSourceSystemd, Target: "nginx;reboot"},
		"unit that is an option":  {Kind: LogSourceSystemd, Target: "--since=today"},
		"container with a slash":  {Kind: LogSourceDocker, Target: "web/1"},
		"container with a quote":  {Kind: LogSourceDocker, Target: "web'"},
		"container option":        {Kind: LogSourceDocker, Target: "-f"},
		"container with $":        {Kind: LogSourceDocker, Target: "$(id)"},
		"line break in the name":  {Name: "a\nb", Kind: LogSourceDocker, Target: "web"},
		"carriage return in unit": {Kind: LogSourceSystemd, Target: "nginx\rreboot"},
	}
	for name, input := range cases {
		if _, err := s.CreateLogSource(connection.ID, input); !errors.Is(err, ErrInvalidLogSource) {
			t.Errorf("create %s: %v, want ErrInvalidLogSource", name, err)
		}
		if _, err := s.UpdateLogSource(existing.ID, input); !errors.Is(err, ErrInvalidLogSource) {
			t.Errorf("update %s: %v, want ErrInvalidLogSource", name, err)
		}
	}

	sources, err := s.ListLogSources(connection.ID)
	if err != nil {
		t.Fatalf("ListLogSources: %v", err)
	}
	if len(sources) != 1 || sources[0] != existing {
		t.Errorf("a refused input changed the table: %+v", sources)
	}
}

func TestLogSourceTargetsThatAreAllowed(t *testing.T) {
	s := openTest(t)
	_, connection := newConnection(t, s)

	for _, input := range []LogSourceInput{
		{Kind: LogSourceFile, Target: "/var/www/app/shared/log/production.log"},
		{Kind: LogSourceFile, Target: "/var/log/my app/it's here.log"},
		{Kind: LogSourceSystemd, Target: "nginx"},
		{Kind: LogSourceSystemd, Target: "getty@tty1.service"},
		{Kind: LogSourceSystemd, Target: "sys-devices-pci0000:00.device"},
		{Kind: LogSourceDocker, Target: "web_1"},
		{Kind: LogSourceDocker, Target: "app-worker.2"},
		{Kind: LogSourceDocker, Target: "3f4e1a9c2b7d"},
	} {
		if _, err := s.CreateLogSource(connection.ID, input); err != nil {
			t.Errorf("%s %q refused: %v", input.Kind, input.Target, err)
		}
	}
}
