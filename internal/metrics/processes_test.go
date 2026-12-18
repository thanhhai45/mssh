package metrics

import (
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestParseProcesses(t *testing.T) {
	output := []byte("    PID USER     %CPU   RSS COMMAND\n" +
		"   2214 deploy   18.2 1258291 puma 6.4.3 (tcp://0.0.0.0:3000) [api]\n" +
		"   1180 postgres  6.1 430080 postgres: 16/main: checkpointer\n" +
		"    901 www-data  0.8 38912 nginx: worker process\n" +
		"garbage line\n")

	want := []Process{
		{PID: 2214, User: "deploy", CPUPercent: 18.2, MemoryBytes: 1258291 * 1024, Command: "puma 6.4.3 (tcp://0.0.0.0:3000) [api]"},
		{PID: 1180, User: "postgres", CPUPercent: 6.1, MemoryBytes: 430080 * 1024, Command: "postgres: 16/main: checkpointer"},
		{PID: 901, User: "www-data", CPUPercent: 0.8, MemoryBytes: 38912 * 1024, Command: "nginx: worker process"},
	}
	if got := ParseProcesses(output); !reflect.DeepEqual(got, want) {
		t.Errorf("processes\n got %+v\nwant %+v", got, want)
	}
}

func TestParseProcessesLimits(t *testing.T) {
	var lines strings.Builder
	lines.WriteString("PID USER %CPU RSS COMMAND\n")
	for range processesShown + 3 {
		lines.WriteString("1 root 1.0 10 java " + strings.Repeat("-Dflag=value ", 40) + "\n")
	}

	processes := ParseProcesses([]byte(lines.String()))
	if len(processes) != processesShown {
		t.Fatalf("%d processes, want %d", len(processes), processesShown)
	}
	if length := len(processes[0].Command); length != maxCommandLength {
		t.Errorf("command of %d characters, want it cut at %d", length, maxCommandLength)
	}
}

func TestParseProcessesWithoutPS(t *testing.T) {
	if got := ParseProcesses(nil); got == nil || len(got) != 0 {
		t.Errorf("got %#v, want an empty list", got)
	}
}

func TestProcessesCommandRunsInARealShell(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("procps ps runs on Linux; BSD ps has no --sort")
	}
	output, err := exec.Command("sh", "-c", ProcessesCommand).Output()
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if processes := ParseProcesses(output); len(processes) == 0 {
		t.Errorf("no processes in %q", output)
	}
}
