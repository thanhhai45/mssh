package docker

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckName(t *testing.T) {
	for _, name := range []string{"api", "shop-web-1", "shop_db.2", "9lives", "96ac95a165bf"} {
		if err := CheckName(name); err != nil {
			t.Errorf("CheckName(%q) = %v", name, err)
		}
	}
	for _, name := range []string{"", "-rm", ".hidden", "a b", "a;reboot", "$(id)", "a'b", "a/b", "api\n"} {
		if err := CheckName(name); !errors.Is(err, ErrBadName) {
			t.Errorf("CheckName(%q) = %v, want ErrBadName", name, err)
		}
	}
}

func TestOverviewCommand(t *testing.T) {
	want := `sh -c 'echo @@version; docker version --format '\''{{.Server.Version}}'\'' 2>&1; ` +
		`echo @@containers; docker ps -a --no-trunc --format '\''{{json .}}'\'' 2>&1; ` +
		`echo @@stats; docker stats --no-stream --format '\''{{json .}}'\'' 2>&1'`
	if got := OverviewCommand(); got != want {
		t.Fatalf("OverviewCommand =\n%s\nwant\n%s", got, want)
	}
	if strings.Contains(ListCommand(), "stats") {
		t.Fatalf("ListCommand runs stats: %s", ListCommand())
	}
}

func TestDetailsCommand(t *testing.T) {
	got, err := DetailsCommand("shop-web-1")
	if err != nil {
		t.Fatalf("DetailsCommand: %v", err)
	}
	want := `sh -c 'docker inspect --format '\''{{json .}}'\'' shop-web-1 2>&1; echo @@mssh-docker-logs@@; docker logs --tail 20 shop-web-1 2>&1'`
	if got != want {
		t.Fatalf("DetailsCommand =\n%s\nwant\n%s", got, want)
	}
	if _, err := DetailsCommand("a;reboot"); !errors.Is(err, ErrBadName) {
		t.Fatalf("err = %v, want ErrBadName", err)
	}
}

func TestActionCommand(t *testing.T) {
	for action, want := range map[Action]string{
		ActionStart:   "sh -c 'docker start api 2>&1'",
		ActionStop:    "sh -c 'docker stop api 2>&1'",
		ActionRestart: "sh -c 'docker restart api 2>&1'",
	} {
		got, err := ActionCommand(action, "api")
		if err != nil || got != want {
			t.Errorf("ActionCommand(%s) = %q, %v, want %q", action, got, err, want)
		}
	}
	if _, err := ActionCommand("rm", "api"); !errors.Is(err, ErrBadAction) {
		t.Fatalf("rm: err = %v, want ErrBadAction", err)
	}
	if _, err := ActionCommand(ActionStop, "api; reboot"); !errors.Is(err, ErrBadName) {
		t.Fatalf("bad name: err = %v, want ErrBadName", err)
	}
}

func TestExplain(t *testing.T) {
	cases := []struct {
		output string
		name   string
		want   string
	}{
		{"sh: 1: docker: not found", "", "not installed"},
		{"bash: docker: command not found", "", "not installed"},
		{"permission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock", "", "usermod -aG docker"},
		{"Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?", "", "systemctl start docker"},
		{"Error response from daemon: No such container: api", "api", "no container named api"},
		{"Error: No such object: api", "", "no longer on this machine"},
		{"all good", "", ""},
	}
	for _, test := range cases {
		got := Explain(test.output, test.name)
		if test.want == "" && got != "" || !strings.Contains(got, test.want) {
			t.Errorf("Explain(%q) = %q, want it to mention %q", test.output, got, test.want)
		}
	}
	if got := Explain("permission denied … docker.sock", ""); !strings.Contains(got, "as powerful as root") || strings.Contains(got, "sudo -n") {
		t.Fatalf("permission message = %q", got)
	}
}
