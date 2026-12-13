package docker

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(content)
}

func scaled(number float64, scale float64) int64 {
	return int64(number * scale)
}

func overviewOutput(t *testing.T, withStats bool) []byte {
	t.Helper()
	output := "@@version\n" + fixture(t, "version.txt") +
		"@@containers\n" + fixture(t, "ps.jsonl")
	if withStats {
		output += "@@stats\n" + fixture(t, "stats.jsonl")
	}
	return []byte(output)
}

func containerNamed(t *testing.T, overview Overview, name string) Container {
	t.Helper()
	for _, container := range overview.Containers {
		if container.Name == name {
			return container
		}
	}
	t.Fatalf("no container %s in %+v", name, overview.Containers)
	return Container{}
}

func TestParseOverviewReadsRealOutput(t *testing.T) {
	overview, err := ParseOverview(overviewOutput(t, true))
	if err != nil {
		t.Fatalf("ParseOverview: %v", err)
	}
	if overview.Version != "29.8.2" {
		t.Fatalf("version = %q", overview.Version)
	}
	if len(overview.Containers) != 5 {
		t.Fatalf("containers = %d, want 5", len(overview.Containers))
	}

	cache := containerNamed(t, overview, "mssh-fixture-cache")
	if cache.State != "running" || cache.Image != "redis:7" || cache.ComposeProject != "shop" ||
		cache.Ports != "127.0.0.1:16379->6379/tcp" || len(cache.ID) != 64 || cache.CreatedAt == 0 || cache.Troubled() {
		t.Fatalf("cache = %+v", cache)
	}

	cases := []struct {
		name     string
		state    string
		exitCode int
		troubled bool
	}{
		{"mssh-fixture-web", "running", 0, false},
		{"mssh-fixture-done", "exited", 0, false},
		{"mssh-fixture-job", "exited", 3, true},
		{"mssh-fixture-crash", "restarting", 1, true},
	}
	for _, want := range cases {
		got := containerNamed(t, overview, want.name)
		if got.State != want.state || got.ExitCode != want.exitCode || got.Troubled() != want.troubled {
			t.Errorf("%s = state %q exit %d troubled %v, want %q %d %v",
				want.name, got.State, got.ExitCode, got.Troubled(), want.state, want.exitCode, want.troubled)
		}
	}

	if len(overview.Stats) != 2 {
		t.Fatalf("stats = %+v", overview.Stats)
	}
	stats := overview.Stats[0]
	if stats.Name != "mssh-fixture-cache" || stats.CPUPercent != 0.70 || stats.MemoryPercent != 0.20 ||
		stats.MemoryBytes != scaled(4.043, 1<<20) || stats.MemoryLimit != scaled(1.931, 1<<30) {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestParseOverviewWithoutStats(t *testing.T) {
	overview, err := ParseOverview(overviewOutput(t, false))
	if err != nil {
		t.Fatalf("ParseOverview: %v", err)
	}
	if len(overview.Containers) != 5 || overview.Stats == nil || len(overview.Stats) != 0 {
		t.Fatalf("overview = %+v", overview)
	}
}

func TestParseOverviewWithNoContainers(t *testing.T) {
	overview, err := ParseOverview([]byte("@@version\n27.3.1\n@@containers\n@@stats\n"))
	if err != nil {
		t.Fatalf("ParseOverview: %v", err)
	}
	if overview.Version != "27.3.1" || overview.Containers == nil || len(overview.Containers) != 0 {
		t.Fatalf("overview = %+v", overview)
	}
}

func TestParseOverviewSkipsABrokenLine(t *testing.T) {
	lines := strings.Split(strings.TrimSpace(fixture(t, "ps.jsonl")), "\n")
	output := "@@version\n29.8.2\n@@containers\n" + lines[0] + "\n{\"ID\": broken\n" + lines[1] + "\n"
	overview, err := ParseOverview([]byte(output))
	if err != nil {
		t.Fatalf("ParseOverview: %v", err)
	}
	if len(overview.Containers) != 2 {
		t.Fatalf("containers = %d, want 2", len(overview.Containers))
	}
}

func TestParseOverviewExplainsWhyDockerIsUnavailable(t *testing.T) {
	cases := map[string]string{
		"sh: 1: docker: not found":      "not installed",
		"sh: docker: command not found": "not installed",
		"permission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock: " +
			"Get \"http://%2Fvar%2Frun%2Fdocker.sock/v1.47/version\": dial unix /var/run/docker.sock: connect: permission denied": "docker group",
		"Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?": "not running",
		"something nobody has seen": "Docker did not answer: something nobody has seen",
		"":                          "printed nothing",
	}
	for printed, want := range cases {
		output := "@@version\n" + printed + "\n@@containers\n" + printed + "\n@@stats\n" + printed + "\n"
		_, err := ParseOverview([]byte(output))
		var unavailable *Unavailable
		if !errors.As(err, &unavailable) {
			t.Errorf("%q: err = %v, want *Unavailable", printed, err)
			continue
		}
		if !strings.Contains(unavailable.Reason, want) {
			t.Errorf("%q: reason = %q, want it to mention %q", printed, unavailable.Reason, want)
		}
	}
}

func TestParseOverviewReadsHealthAndOldDocker(t *testing.T) {
	output := `@@version
19.03.13
@@containers
{"ID":"aaa","Names":"api,web/api","Image":"api:1","Status":"Up 3 minutes (unhealthy)","Ports":"","Labels":"","CreatedAt":"2026-12-01 10:00:00 +0000 UTC"}
{"ID":"bbb","Names":"db","Image":"postgres:16","Status":"Up 2 hours (healthy)","Labels":"a=b,com.docker.compose.project=shop","CreatedAt":"2026-12-01 10:00:00 +0000 UTC"}
{"ID":"ccc","Names":"old","Image":"busybox","Status":"Created","CreatedAt":"2026-12-01 10:00:00 +0000 UTC"}
`
	overview, err := ParseOverview([]byte(output))
	if err != nil {
		t.Fatalf("ParseOverview: %v", err)
	}
	api := containerNamed(t, overview, "api")
	if api.State != "running" || api.Health != "unhealthy" || !api.Troubled() {
		t.Fatalf("api = %+v", api)
	}
	db := containerNamed(t, overview, "db")
	if db.Health != "healthy" || db.Troubled() || db.ComposeProject != "shop" || db.CreatedAt != 1796119200 {
		t.Fatalf("db = %+v", db)
	}
	if old := containerNamed(t, overview, "old"); old.State != "created" || old.Troubled() {
		t.Fatalf("old = %+v", old)
	}
}

func TestTroubledIgnoresContainersStoppedOnPurpose(t *testing.T) {
	cases := map[string]bool{
		"Exited (0) 2 hours ago":        false,
		"Exited (130) 2 hours ago":      false,
		"Exited (137) 2 hours ago":      false,
		"Exited (143) 2 hours ago":      false,
		"Exited (1) 2 hours ago":        true,
		"Exited (255) 2 hours ago":      true,
		"Restarting (0) 1 second ago":   true,
		"Up 2 hours (health: starting)": false,
		"Dead":                          true,
	}
	for status, want := range cases {
		output := `@@version
29.8.2
@@containers
{"ID":"aaa","Names":"api","Status":"` + status + `"}
`
		overview, err := ParseOverview([]byte(output))
		if err != nil {
			t.Fatalf("%s: %v", status, err)
		}
		if got := overview.Containers[0].Troubled(); got != want {
			t.Errorf("%s: troubled = %v, want %v (%+v)", status, got, want, overview.Containers[0])
		}
	}
}

func TestParseDetailsReportsAnOutOfMemoryKill(t *testing.T) {
	output := `{"Id":"abc","Name":"/api","State":{"Status":"exited","ExitCode":137,"OOMKilled":true}}` + "\n" + logsMarker + "\n"
	details, err := ParseDetails([]byte(output), "api")
	if err != nil {
		t.Fatalf("ParseDetails: %v", err)
	}
	if !details.OOMKilled || details.ExitCode != 137 {
		t.Fatalf("details = %+v", details)
	}
}

func TestParseBytes(t *testing.T) {
	cases := map[string]int64{
		"0B":       0,
		"512B":     512,
		"4.043MiB": scaled(4.043, 1<<20),
		"1.931GiB": scaled(1.931, 1<<30),
		"10KiB":    10240,
		"1.34kB":   1340,
		"15.2MB":   15200000,
		" 2GB ":    2000000000,
		"1TiB":     1 << 40,
	}
	for text, want := range cases {
		got, ok := ParseBytes(text)
		if !ok || got != want {
			t.Errorf("ParseBytes(%q) = %d, %v, want %d", text, got, ok, want)
		}
	}
	for _, text := range []string{"", "--", "MiB", "12 parsecs"} {
		if _, ok := ParseBytes(text); ok {
			t.Errorf("ParseBytes(%q) should fail", text)
		}
	}
}

func TestParseDetailsOfARunningContainer(t *testing.T) {
	output := fixture(t, "inspect-cache.json") + logsMarker + "\n" + fixture(t, "logs-web.txt")
	details, err := ParseDetails([]byte(output), "mssh-fixture-cache")
	if err != nil {
		t.Fatalf("ParseDetails: %v", err)
	}
	want := Details{
		Name:          "mssh-fixture-cache",
		Image:         "redis:7",
		State:         "running",
		RestartPolicy: "unless-stopped",
		Networks:      []string{"bridge"},
		Mounts:        []Mount{{Type: "volume", Source: "mssh-fixture-data", Destination: "/data"}},
		Ports:         []string{"127.0.0.1:16379→6379/tcp"},
	}
	if details.Name != want.Name || details.Image != want.Image || details.State != want.State ||
		details.RestartPolicy != want.RestartPolicy || details.RestartCount != 0 ||
		!reflect.DeepEqual(details.Networks, want.Networks) || !reflect.DeepEqual(details.Mounts, want.Mounts) ||
		!reflect.DeepEqual(details.Ports, want.Ports) || len(details.ID) != 64 ||
		details.CreatedAt == 0 || details.StartedAt == 0 {
		t.Fatalf("details = %+v", details)
	}
	if len(details.Logs) != 11 || details.Logs[0] != "tick" {
		t.Fatalf("logs = %q", details.Logs)
	}
}

func TestParseDetailsOfAFailedContainer(t *testing.T) {
	output := fixture(t, "inspect-job.json") + logsMarker + "\n" + fixture(t, "logs-job.txt")
	details, err := ParseDetails([]byte(output), "mssh-fixture-job")
	if err != nil {
		t.Fatalf("ParseDetails: %v", err)
	}
	if details.State != "exited" || details.ExitCode != 3 || len(details.Ports) != 0 || details.Ports == nil ||
		!reflect.DeepEqual(details.Logs, []string{"boom"}) {
		t.Fatalf("details = %+v", details)
	}
}

func TestParseDetailsKeepsTheLastLogLines(t *testing.T) {
	var logs strings.Builder
	for line := 0; line < 25; line++ {
		logs.WriteString("line\r\n")
	}
	logs.WriteString("@@containers looks like a marker\r\n")
	output := fixture(t, "inspect-job.json") + logsMarker + "\n" + logs.String()
	details, err := ParseDetails([]byte(output), "mssh-fixture-job")
	if err != nil {
		t.Fatalf("ParseDetails: %v", err)
	}
	if len(details.Logs) != DetailLogLines || details.Logs[DetailLogLines-1] != "@@containers looks like a marker" {
		t.Fatalf("logs = %q", details.Logs)
	}
}

func TestParseDetailsReadsBindMountsAndOpenPorts(t *testing.T) {
	output := `{"Id":"abc","Name":"/web","Created":"2026-12-01T10:00:00Z","State":{"Status":"running","StartedAt":"0001-01-01T00:00:00Z"},` +
		`"Config":{"Image":"node:22"},"HostConfig":{"RestartPolicy":{"Name":"no"}},` +
		`"Mounts":[{"Type":"bind","Source":"/srv/app","Destination":"/app","RW":false}],` +
		`"NetworkSettings":{"Networks":{"shop_default":{},"bridge":{}},"Ports":{"8080/tcp":[{"HostIp":"0.0.0.0","HostPort":"80"},{"HostIp":"::","HostPort":"80"}],"9229/tcp":null}}}` +
		"\n" + logsMarker + "\n"
	details, err := ParseDetails([]byte(output), "web")
	if err != nil {
		t.Fatalf("ParseDetails: %v", err)
	}
	if !reflect.DeepEqual(details.Mounts, []Mount{{Type: "bind", Source: "/srv/app", Destination: "/app", ReadOnly: true}}) {
		t.Fatalf("mounts = %+v", details.Mounts)
	}
	if !reflect.DeepEqual(details.Networks, []string{"bridge", "shop_default"}) {
		t.Fatalf("networks = %v", details.Networks)
	}
	if !reflect.DeepEqual(details.Ports, []string{"80→8080/tcp", "9229/tcp", "[::]:80→8080/tcp"}) {
		t.Fatalf("ports = %v", details.Ports)
	}
	if details.StartedAt != 0 || len(details.Logs) != 0 || details.Logs == nil {
		t.Fatalf("details = %+v", details)
	}
}

func TestParseDetailsOfAMissingContainer(t *testing.T) {
	output := "\n" + fixture(t, "stop-missing.txt") + logsMarker + "\n" + fixture(t, "stop-missing.txt")
	_, err := ParseDetails([]byte(output), "mssh-fixture-nope")
	var unavailable *Unavailable
	if !errors.As(err, &unavailable) || !strings.Contains(unavailable.Reason, "no container named mssh-fixture-nope") {
		t.Fatalf("err = %v", err)
	}
}
