package metrics

import (
	"strconv"
	"strings"

	"mssh/internal/remote"
)

const processesShown = 8

const maxCommandLength = 200

var ProcessesCommand = "sh -c " + remote.Quote(
	"exec 2>/dev/null\nps -eo pid,user,pcpu,rss,args --sort=-pcpu | head -n "+strconv.Itoa(processesShown+1)+"\nexit 0")

type Process struct {
	PID         int     `json:"pid"`
	User        string  `json:"user"`
	CPUPercent  float64 `json:"cpuPercent"`
	MemoryBytes uint64  `json:"memoryBytes"`
	Command     string  `json:"command"`
}

func ParseProcesses(output []byte) []Process {
	processes := []Process{}
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		pid, pidErr := strconv.Atoi(fields[0])
		cpu, cpuErr := strconv.ParseFloat(fields[2], 64)
		rss, rssErr := strconv.ParseUint(fields[3], 10, 64)
		if pidErr != nil || cpuErr != nil || rssErr != nil {
			continue
		}
		command := strings.Join(fields[4:], " ")
		if len(command) > maxCommandLength {
			command = command[:maxCommandLength]
		}
		processes = append(processes, Process{
			PID:         pid,
			User:        strings.Clone(fields[1]),
			CPUPercent:  cpu,
			MemoryBytes: rss * 1024,
			Command:     strings.Clone(command),
		})
		if len(processes) == processesShown {
			break
		}
	}
	return processes
}
