package probe

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func readTestdata(t testing.TB, name string) []byte {
	t.Helper()
	output, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return output
}

func parseFile(t testing.TB, name string) Machine {
	t.Helper()
	machine, err := Parse(readTestdata(t, name))
	if err != nil {
		t.Fatalf("Parse(%s): %v", name, err)
	}
	return machine
}

func TestParseDescribesTheMachine(t *testing.T) {
	machine := parseFile(t, "ubuntu-ec2.txt")

	want := Machine{
		OS:             "Ubuntu 24.04.1 LTS",
		OSID:           "ubuntu",
		OSVersion:      "24.04",
		Kernel:         "6.8.0-1018-aws",
		Architecture:   "x86_64",
		Hostname:       "ip-172-31-5-20",
		Cores:          4,
		CPUModel:       "Intel(R) Xeon(R) Platinum 8259CL CPU @ 2.50GHz",
		RebootRequired: true,
		InstanceType:   "t3.xlarge",
	}
	machine.Runtimes = nil
	if !reflect.DeepEqual(machine, want) {
		t.Errorf("machine\n got %+v\nwant %+v", machine, want)
	}
}

func TestParseFindsRuntimesAndHowTheyWereInstalled(t *testing.T) {
	machine := parseFile(t, "ubuntu-ec2.txt")

	want := []Runtime{
		{"ruby", "3.3.5", "/home/deploy/.rbenv/shims/ruby", "rbenv"},
		{"node", "20.17.0", "/home/deploy/.nvm/versions/node/v20.17.0/bin/node", "nvm"},
		{"python", "3.12.3", "/usr/bin/python3", "system"},
		{"go", "1.23.2", "/usr/local/go/bin/go", "local"},
		{"java", "21.0.4", "/usr/bin/java", "system"},
		{"nginx", "1.24.0", "/usr/sbin/nginx", "system"},
		{"docker", "27.3.1", "/usr/bin/docker", "system"},
		{"postgres", "16.4", "/usr/bin/psql", "system"},
		{"mysql", "10.11.8", "/usr/bin/mysql", "system"},
		{"redis", "7.2.4", "/snap/bin/redis-server", "snap"},
	}
	if !reflect.DeepEqual(machine.Runtimes, want) {
		t.Errorf("runtimes\n got %+v\nwant %+v", machine.Runtimes, want)
	}
}

func TestParseFallsBackWhenFieldsAreMissing(t *testing.T) {
	machine := parseFile(t, "debian-arm-lscpu.txt")

	if machine.OS != "Debian GNU/Linux 12" {
		t.Errorf("OS %q, want NAME and VERSION_ID without a PRETTY_NAME", machine.OS)
	}
	if machine.CPUModel != "Neoverse-N1" {
		t.Errorf("CPU %q, want the lscpu model", machine.CPUModel)
	}
	if machine.InstanceType != "" || machine.RebootRequired {
		t.Errorf("instance %q, reboot %v", machine.InstanceType, machine.RebootRequired)
	}
	want := []Runtime{
		{"node", "22.9.0", "/home/ci/.volta/bin/node", "volta"},
		{"python", "3.11.10", "/home/ci/.pyenv/shims/python3", "pyenv"},
	}
	if !reflect.DeepEqual(machine.Runtimes, want) {
		t.Errorf("runtimes %+v", machine.Runtimes)
	}
}

func TestParseRealImages(t *testing.T) {
	cases := []struct {
		file     string
		osID     string
		runtimes []Runtime
	}{
		{"ruby-bookworm-real.txt", "debian", []Runtime{
			{"ruby", "3.4.12", "/usr/local/bin/ruby", "local"},
			{"python", "3.11.2", "/usr/bin/python3", "system"},
		}},
		{"node-alpine-real.txt", "alpine", []Runtime{
			{"node", "22.23.4", "/usr/local/bin/node", "local"},
		}},
		{"python-slim-real.txt", "debian", []Runtime{
			{"python", "3.12.15", "/usr/local/bin/python3", "local"},
		}},
		{"golang-bookworm-real.txt", "debian", []Runtime{
			{"python", "3.13.5", "/usr/bin/python3", "system"},
			{"go", "1.26.9", "/usr/local/go/bin/go", "local"},
		}},
	}
	for _, tc := range cases {
		machine := parseFile(t, tc.file)
		if machine.OSID != tc.osID || machine.OS == "" || machine.Kernel == "" || machine.Cores == 0 {
			t.Errorf("%s: %+v", tc.file, machine)
		}
		if machine.InstanceType != "" || machine.RebootRequired {
			t.Errorf("%s: instance %q, reboot %v", tc.file, machine.InstanceType, machine.RebootRequired)
		}
		if !reflect.DeepEqual(machine.Runtimes, tc.runtimes) {
			t.Errorf("%s: runtimes\n got %+v\nwant %+v", tc.file, machine.Runtimes, tc.runtimes)
		}
	}
}

func TestParseRefusesOtherSystems(t *testing.T) {
	for name, output := range map[string][]byte{
		"darwin": readTestdata(t, "darwin.txt"),
		"empty":  nil,
	} {
		if _, err := Parse(output); !errors.Is(err, ErrNotLinux) {
			t.Errorf("%s: err = %v, want ErrNotLinux", name, err)
		}
	}
}

func TestParseWithNothingInstalledStillListsRuntimes(t *testing.T) {
	machine, err := Parse([]byte("Linux\n@@os\nID=alpine\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if machine.Runtimes == nil || len(machine.Runtimes) != 0 {
		t.Errorf("runtimes %#v, want an empty list rather than nil", machine.Runtimes)
	}
}

func TestCommandRunsInARealShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no sh on Windows")
	}
	output, err := exec.Command("sh", "-c", Command).Output()
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	machine, err := Parse(output)
	if runtime.GOOS != "linux" {
		if !errors.Is(err, ErrNotLinux) {
			t.Fatalf("err = %v on %s, want ErrNotLinux", err, runtime.GOOS)
		}
		return
	}
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if machine.Kernel == "" || machine.Cores == 0 || machine.Architecture == "" {
		t.Errorf("machine %+v", machine)
	}
}

func TestParseUpdates(t *testing.T) {
	security := func(count int) *int { return &count }
	cases := []struct {
		name   string
		output string
		want   Updates
		known  bool
	}{
		{"apt", "apt\nListing...\n" +
			"openssl/noble-updates,noble-security 3.0.13-0ubuntu3.4 amd64 [upgradable from: 3.0.13-0ubuntu3.1]\n" +
			"curl/noble-updates 8.5.0-2ubuntu10.5 amd64 [upgradable from: 8.5.0-2ubuntu10.4]\n" +
			"libssl3t64/noble-security 3.0.13-0ubuntu3.4 amd64 [upgradable from: 3.0.13-0ubuntu3.1]\n",
			Updates{Manager: "apt", Count: 3, Security: security(2)}, true},
		{"apt up to date", "apt\nListing...\n", Updates{Manager: "apt", Security: security(0)}, true},
		{"dnf", "dnf\n\nkernel.x86_64  5.14.0-503.el9  baseos\ncurl.x86_64  7.76.1-31.el9  baseos\n" +
			"Obsoleting Packages\ngrub2-tools.x86_64  1:2.06-80.el9  baseos\n",
			Updates{Manager: "dnf", Count: 2}, true},
		{"apk", "apk\nmusl-1.2.5-r1 x86_64 {musl} (MIT) [upgradable from: musl-1.2.5-r0]\n",
			Updates{Manager: "apk", Count: 1}, true},
		{"no package manager", "", Updates{}, false},
		{"something else", "pacman\n", Updates{}, false},
	}
	for _, tc := range cases {
		got, known := ParseUpdates([]byte(tc.output))
		if known != tc.known || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v (security %v), %v; want %+v, %v", tc.name, got, got.Security, known, tc.want, tc.known)
		}
	}
}

func BenchmarkParse(b *testing.B) {
	output := readTestdata(b, "ubuntu-ec2.txt")
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Parse(output); err != nil {
			b.Fatal(err)
		}
	}
}
