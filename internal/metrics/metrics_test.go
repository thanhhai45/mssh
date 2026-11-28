package metrics

import (
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

const kibibyte = 1024

var start = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

func readTestdata(t testing.TB, name string) []byte {
	t.Helper()
	output, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return output
}

func parseFile(t testing.TB, previous *Snapshot, name string, at time.Time) (Sample, Snapshot) {
	t.Helper()
	sample, snapshot, err := Parse(previous, readTestdata(t, name), at)
	if err != nil {
		t.Fatalf("Parse(%s): %v", name, err)
	}
	return sample, snapshot
}

func near(got float64, want float64) bool {
	return math.Abs(got-want) < 0.001
}

func TestParseFirstSampleHasNoRates(t *testing.T) {
	sample, _ := parseFile(t, nil, "ubuntu-8core.txt", start)

	if sample.CPUPercent != nil || sample.CorePercents != nil {
		t.Errorf("first sample has CPU %v, cores %v", sample.CPUPercent, sample.CorePercents)
	}
	if sample.ReceivedPerSecond != nil || sample.SentPerSecond != nil {
		t.Error("first sample has network rates")
	}
	if sample.Cores != 8 {
		t.Errorf("cores %d, want 8", sample.Cores)
	}
	checks := []struct {
		name string
		got  uint64
		want uint64
	}{
		{"memory total", sample.MemoryTotalBytes, 16318412 * kibibyte},
		{"memory used", sample.MemoryUsedBytes, (16318412 - 9876544) * kibibyte},
		{"memory cache", sample.MemoryCacheBytes, (456780 + 7654320 + 512000) * kibibyte},
		{"swap total", sample.SwapTotalBytes, 2097148 * kibibyte},
		{"swap used", sample.SwapUsedBytes, (2097148 - 1835004) * kibibyte},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s %d, want %d", check.name, check.got, check.want)
		}
	}
	if sample.Load != [3]float64{0.52, 0.58, 0.59} {
		t.Errorf("load %v", sample.Load)
	}
	if sample.UptimeSeconds != 350735.47 {
		t.Errorf("uptime %v", sample.UptimeSeconds)
	}
	if !sample.At.Equal(start) {
		t.Errorf("at %v, want %v", sample.At, start)
	}
}

func TestParseCPUPercentFromTheDifference(t *testing.T) {
	_, first := parseFile(t, nil, "ubuntu-8core.txt", start)
	sample, _ := parseFile(t, &first, "ubuntu-8core-later.txt", start.Add(3*time.Second))

	if sample.CPUPercent == nil || !near(*sample.CPUPercent, 25) {
		t.Fatalf("CPU %v, want 25", sample.CPUPercent)
	}
	if len(sample.CorePercents) != 8 {
		t.Fatalf("%d core percents, want 8", len(sample.CorePercents))
	}
	if !near(sample.CorePercents[0], 60) {
		t.Errorf("cpu0 %v, want 60", sample.CorePercents[0])
	}
	for index, percent := range sample.CorePercents[1:] {
		if !near(percent, 10) {
			t.Errorf("cpu%d %v, want 10", index+1, percent)
		}
	}
}

func TestParseNetworkSkipsVirtualInterfaces(t *testing.T) {
	_, first := parseFile(t, nil, "ubuntu-8core.txt", start)
	sample, _ := parseFile(t, &first, "ubuntu-8core-later.txt", start.Add(3*time.Second))

	if sample.ReceivedPerSecond == nil || !near(*sample.ReceivedPerSecond, 1024000) {
		t.Errorf("received %v, want 1024000", sample.ReceivedPerSecond)
	}
	if sample.SentPerSecond == nil || !near(*sample.SentPerSecond, 210000) {
		t.Errorf("sent %v, want 210000", sample.SentPerSecond)
	}
}

func TestParseDisksKeepsRealFilesystems(t *testing.T) {
	sample, _ := parseFile(t, nil, "ubuntu-8core.txt", start)

	want := []Disk{
		{Mount: "/", Filesystem: "/dev/nvme0n1p1", TotalBytes: 81106868 * kibibyte, UsedBytes: 58395940 * kibibyte,
			AvailableBytes: 22694544 * kibibyte, InodesTotal: 5160960, InodesUsed: 1023456},
		{Mount: "/boot/efi", Filesystem: "/dev/nvme0n1p15", TotalBytes: 106832 * kibibyte, UsedBytes: 6186 * kibibyte,
			AvailableBytes: 100646 * kibibyte},
		{Mount: "/var/lib/my data", Filesystem: "/dev/nvme1n1", TotalBytes: 515010816 * kibibyte, UsedBytes: 102400000 * kibibyte,
			AvailableBytes: 386398112 * kibibyte, InodesTotal: 32768000, InodesUsed: 120000},
	}
	if len(sample.Disks) != len(want) {
		t.Fatalf("disks %+v, want %d", sample.Disks, len(want))
	}
	for index := range want {
		if sample.Disks[index] != want[index] {
			t.Errorf("disk %d = %+v, want %+v", index, sample.Disks[index], want[index])
		}
	}

	root, found := sample.Root()
	if !found {
		t.Fatal("no root disk")
	}
	if want := 58395940.0 * 100 / (58395940 + 22694544); !near(root.UsedPercent(), want) {
		t.Errorf("root used %v%%, want %v%%", root.UsedPercent(), want)
	}
}

func TestParseCountersThatGoBackwards(t *testing.T) {
	_, later := parseFile(t, nil, "ubuntu-8core-later.txt", start)
	sample, _ := parseFile(t, &later, "ubuntu-8core.txt", start.Add(3*time.Second))

	if sample.CPUPercent != nil {
		t.Errorf("CPU %v after the counters went back, want none", *sample.CPUPercent)
	}
	if sample.ReceivedPerSecond != nil || sample.SentPerSecond != nil {
		t.Error("network rates after the counters went back, want none")
	}
}

func TestParseWithoutTimePassingHasNoNetworkRate(t *testing.T) {
	_, first := parseFile(t, nil, "ubuntu-8core.txt", start)
	sample, _ := parseFile(t, &first, "ubuntu-8core-later.txt", start)

	if sample.ReceivedPerSecond != nil {
		t.Errorf("received %v with no time passed, want none", *sample.ReceivedPerSecond)
	}
}

func TestParseOldKernelWithoutMemAvailable(t *testing.T) {
	sample, snapshot := parseFile(t, nil, "old-kernel-no-memavailable.txt", start)

	if want := uint64(1030384-(120384+60000+350000)) * kibibyte; sample.MemoryUsedBytes != want {
		t.Errorf("memory used %d, want %d", sample.MemoryUsedBytes, want)
	}
	if want := uint64(60000+350000) * kibibyte; sample.MemoryCacheBytes != want {
		t.Errorf("memory cache %d, want %d", sample.MemoryCacheBytes, want)
	}
	if sample.Cores != 2 || !snapshot.hasCPU {
		t.Errorf("cores %d, has CPU %v", sample.Cores, snapshot.hasCPU)
	}
	if snapshot.received != 8000000 || snapshot.sent != 4000000 {
		t.Errorf("received %d, sent %d", snapshot.received, snapshot.sent)
	}
	if len(sample.Disks) != 1 || sample.Disks[0].Mount != "/" || sample.Disks[0].InodesTotal != 1310720 {
		t.Errorf("disks %+v", sample.Disks)
	}
}

func TestParseBusyboxWithoutInodes(t *testing.T) {
	sample, snapshot := parseFile(t, nil, "alpine-busybox.txt", start)

	if len(sample.Disks) != 2 || sample.Disks[0].Mount != "/" || sample.Disks[1].Mount != "/boot" {
		t.Fatalf("disks %+v, want / and /boot", sample.Disks)
	}
	if sample.Disks[0].InodesTotal != 0 {
		t.Errorf("inodes %d without df -i, want 0", sample.Disks[0].InodesTotal)
	}
	if !snapshot.hasNetwork || snapshot.received != 98765432 {
		t.Errorf("network %v, received %d", snapshot.hasNetwork, snapshot.received)
	}
}

func TestParseContainerKeepsAnOverlayRootAndDropsBindMounts(t *testing.T) {
	sample, snapshot := parseFile(t, nil, "container-no-netdev.txt", start)

	if len(sample.Disks) != 1 {
		t.Fatalf("disks %+v, want only /", sample.Disks)
	}
	root := sample.Disks[0]
	if root.Mount != "/" || root.Filesystem != "overlay" || root.InodesTotal != 3907584 {
		t.Errorf("root %+v", root)
	}
	if snapshot.hasNetwork {
		t.Error("network counters without /proc/net/dev")
	}

	_, withNetwork := parseFile(t, nil, "ubuntu-8core.txt", start)
	withNetwork.hasNetwork = false
	later, _ := parseFile(t, &withNetwork, "ubuntu-8core-later.txt", start.Add(3*time.Second))
	if later.ReceivedPerSecond != nil {
		t.Error("a rate from a previous sample that had no counters")
	}
}

func TestParseRefusesOtherSystems(t *testing.T) {
	outputs := map[string][]byte{
		"darwin":   readTestdata(t, "darwin.txt"),
		"empty":    nil,
		"freebsd":  []byte("FreeBSD\n@@stat\n"),
		"no uname": []byte("@@stat\ncpu  1 2 3 4 5 6 7 8\n"),
	}
	for name, output := range outputs {
		if _, _, err := Parse(nil, output, start); !errors.Is(err, ErrNotLinux) {
			t.Errorf("%s: err = %v, want ErrNotLinux", name, err)
		}
	}
}

func TestParseIgnoresShellNoiseBeforeTheOutput(t *testing.T) {
	output := append([]byte("Welcome to the build box\n\nLast login: yesterday\n"), readTestdata(t, "ubuntu-8core.txt")...)

	sample, _, err := Parse(nil, output, start)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if sample.Cores != 8 {
		t.Errorf("cores %d, want 8", sample.Cores)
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

	sample, _, err := Parse(nil, output, start)
	if runtime.GOOS != "linux" {
		if !errors.Is(err, ErrNotLinux) {
			t.Fatalf("err = %v on %s, want ErrNotLinux", err, runtime.GOOS)
		}
		return
	}
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if sample.MemoryTotalBytes == 0 || sample.Cores == 0 {
		t.Errorf("memory %d, cores %d", sample.MemoryTotalBytes, sample.Cores)
	}
	if _, found := sample.Root(); !found {
		t.Errorf("no root disk in %+v", sample.Disks)
	}
}

func BenchmarkParse(b *testing.B) {
	first := readTestdata(b, "ubuntu-8core.txt")
	later := readTestdata(b, "ubuntu-8core-later.txt")
	_, previous, _ := Parse(nil, first, start)
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := Parse(&previous, later, start.Add(3*time.Second)); err != nil {
			b.Fatal(err)
		}
	}
}

func TestParseRealContainerOutput(t *testing.T) {
	for _, name := range []string{"debian-container-real.txt", "alpine-container-real.txt"} {
		sample, snapshot := parseFile(t, nil, name, start)

		if sample.Cores == 0 || sample.MemoryTotalBytes == 0 || sample.MemoryUsedBytes == 0 {
			t.Errorf("%s: cores %d, memory %d / %d", name, sample.Cores, sample.MemoryUsedBytes, sample.MemoryTotalBytes)
		}
		if sample.UptimeSeconds == 0 {
			t.Errorf("%s: no uptime", name)
		}
		if len(sample.Disks) != 1 || sample.Disks[0].Mount != "/" || sample.Disks[0].Filesystem != "overlay" {
			t.Errorf("%s: disks %+v, want only the overlay root", name, sample.Disks)
		}
		if snapshot.hasNetwork {
			t.Errorf("%s: network counters from lo alone", name)
		}
	}
}
