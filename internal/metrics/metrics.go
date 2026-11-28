package metrics

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"mssh/internal/remote"
)

const script = `exec 2>/dev/null
uname -s
echo @@stat
cat /proc/stat
echo @@meminfo
cat /proc/meminfo
echo @@loadavg
cat /proc/loadavg
echo @@uptime
cat /proc/uptime
echo @@netdev
cat /proc/net/dev
echo @@df
df -kP
echo @@dfi
df -iP
exit 0`

var Command = "sh -c " + remote.Quote(script)

var ErrNotLinux = errors.New("metrics are only collected on Linux")

type cpuTimes struct {
	busy  uint64
	total uint64
}

type Snapshot struct {
	at         time.Time
	cpu        cpuTimes
	cores      []cpuTimes
	hasCPU     bool
	received   uint64
	sent       uint64
	hasNetwork bool
}

type Sample struct {
	At                time.Time  `json:"at"`
	CPUPercent        *float64   `json:"cpuPercent"`
	CorePercents      []float64  `json:"corePercents"`
	Cores             int        `json:"cores"`
	MemoryTotalBytes  uint64     `json:"memoryTotalBytes"`
	MemoryUsedBytes   uint64     `json:"memoryUsedBytes"`
	MemoryCacheBytes  uint64     `json:"memoryCacheBytes"`
	SwapTotalBytes    uint64     `json:"swapTotalBytes"`
	SwapUsedBytes     uint64     `json:"swapUsedBytes"`
	ReceivedPerSecond *float64   `json:"receivedPerSecond"`
	SentPerSecond     *float64   `json:"sentPerSecond"`
	Load              [3]float64 `json:"load"`
	UptimeSeconds     float64    `json:"uptimeSeconds"`
	Disks             []Disk     `json:"disks"`
}

type Disk struct {
	Mount          string `json:"mount"`
	Filesystem     string `json:"filesystem"`
	TotalBytes     uint64 `json:"totalBytes"`
	UsedBytes      uint64 `json:"usedBytes"`
	AvailableBytes uint64 `json:"availableBytes"`
	InodesTotal    uint64 `json:"inodesTotal"`
	InodesUsed     uint64 `json:"inodesUsed"`
}

func (disk Disk) UsedPercent() float64 {
	usable := disk.UsedBytes + disk.AvailableBytes
	if usable == 0 {
		return 0
	}
	return float64(disk.UsedBytes) * 100 / float64(usable)
}

func (sample Sample) Root() (Disk, bool) {
	for _, disk := range sample.Disks {
		if disk.Mount == "/" {
			return disk, true
		}
	}
	return Disk{}, false
}

func Parse(previous *Snapshot, output []byte, at time.Time) (Sample, Snapshot, error) {
	system, sections := split(output)
	if system != "Linux" {
		return Sample{}, Snapshot{}, ErrNotLinux
	}

	sample := Sample{At: at}
	current := Snapshot{at: at}
	elapsed := 0.0
	if previous != nil {
		elapsed = at.Sub(previous.at).Seconds()
	}

	if total, cores, found := parseStat(sections["stat"]); found {
		current.cpu, current.cores, current.hasCPU = total, cores, true
		sample.Cores = len(cores)
		if previous != nil && previous.hasCPU {
			if percent, valid := busyPercent(previous.cpu, total); valid {
				sample.CPUPercent = &percent
			}
			if len(previous.cores) == len(cores) {
				sample.CorePercents = make([]float64, len(cores))
				for index := range cores {
					sample.CorePercents[index], _ = busyPercent(previous.cores[index], cores[index])
				}
			}
		}
	}

	parseMemory(sections["meminfo"], &sample)
	sample.Load = parseLoad(sections["loadavg"])
	sample.UptimeSeconds = parseUptime(sections["uptime"])

	if received, sent, found := parseNetwork(sections["netdev"]); found {
		current.received, current.sent, current.hasNetwork = received, sent, true
		if previous != nil && previous.hasNetwork && elapsed > 0 &&
			received >= previous.received && sent >= previous.sent {
			in := float64(received-previous.received) / elapsed
			out := float64(sent-previous.sent) / elapsed
			sample.ReceivedPerSecond, sample.SentPerSecond = &in, &out
		}
	}

	sample.Disks = parseDisks(sections["df"], sections["dfi"])
	return sample, current, nil
}

func split(output []byte) (string, map[string][]string) {
	sections := make(map[string][]string)
	system := ""
	name := ""
	inSection := false
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimRight(line, "\r")
		if marker, isMarker := strings.CutPrefix(line, "@@"); isMarker {
			name = strings.TrimSpace(marker)
			inSection = true
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !inSection {
			system = trimmed
			continue
		}
		sections[name] = append(sections[name], line)
	}
	return system, sections
}

func parseStat(lines []string) (cpuTimes, []cpuTimes, bool) {
	var total cpuTimes
	var cores []cpuTimes
	found := false
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.HasPrefix(fields[0], "cpu") {
			continue
		}
		times, valid := parseCPUTimes(fields[1:])
		if !valid {
			continue
		}
		if fields[0] == "cpu" {
			total, found = times, true
		} else {
			cores = append(cores, times)
		}
	}
	return total, cores, found
}

func parseCPUTimes(fields []string) (cpuTimes, bool) {
	var times cpuTimes
	var idle uint64
	for index, field := range fields {
		if index == 8 {
			break
		}
		value, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return cpuTimes{}, false
		}
		times.total += value
		if index == 3 || index == 4 {
			idle += value
		}
	}
	times.busy = times.total - idle
	return times, true
}

func busyPercent(before cpuTimes, after cpuTimes) (float64, bool) {
	if after.total <= before.total || after.busy < before.busy {
		return 0, false
	}
	percent := float64(after.busy-before.busy) * 100 / float64(after.total-before.total)
	return min(percent, 100), true
}

func parseMemory(lines []string, sample *Sample) {
	values := make(map[string]uint64, len(lines))
	for _, line := range lines {
		name, rest, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		value, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			continue
		}
		values[name] = value * 1024
	}

	total := values["MemTotal"]
	if total == 0 {
		return
	}
	available, found := values["MemAvailable"]
	if !found {
		available = values["MemFree"] + values["Buffers"] + values["Cached"]
	}
	sample.MemoryTotalBytes = total
	sample.MemoryUsedBytes = subtract(total, available)
	sample.MemoryCacheBytes = values["Buffers"] + values["Cached"] + values["SReclaimable"]
	sample.SwapTotalBytes = values["SwapTotal"]
	sample.SwapUsedBytes = subtract(values["SwapTotal"], values["SwapFree"])
}

func subtract(from uint64, amount uint64) uint64 {
	if amount > from {
		return 0
	}
	return from - amount
}

func parseLoad(lines []string) [3]float64 {
	var load [3]float64
	if len(lines) == 0 {
		return load
	}
	fields := strings.Fields(lines[0])
	for index := range min(len(fields), 3) {
		load[index], _ = strconv.ParseFloat(fields[index], 64)
	}
	return load
}

func parseUptime(lines []string) float64 {
	if len(lines) == 0 {
		return 0
	}
	fields := strings.Fields(lines[0])
	if len(fields) == 0 {
		return 0
	}
	seconds, _ := strconv.ParseFloat(fields[0], 64)
	return seconds
}

var virtualInterfacePrefixes = []string{"docker", "veth", "br-", "virbr", "cni", "flannel", "cali"}

func isVirtualInterface(name string) bool {
	if name == "lo" {
		return true
	}
	for _, prefix := range virtualInterfacePrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func parseNetwork(lines []string) (uint64, uint64, bool) {
	var received, sent uint64
	found := false
	for _, line := range lines {
		name, rest, hasColon := strings.Cut(line, ":")
		if !hasColon {
			continue
		}
		name = strings.TrimSpace(name)
		if isVirtualInterface(name) {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) < 9 {
			continue
		}
		in, inErr := strconv.ParseUint(fields[0], 10, 64)
		out, outErr := strconv.ParseUint(fields[8], 10, 64)
		if inErr != nil || outErr != nil {
			continue
		}
		received += in
		sent += out
		found = true
	}
	return received, sent, found
}

var pseudoFilesystems = map[string]bool{
	"tmpfs": true, "devtmpfs": true, "udev": true, "overlay": true, "shm": true, "none": true,
}

func isPseudoFilesystem(filesystem string) bool {
	return pseudoFilesystems[filesystem] || strings.HasPrefix(filesystem, "/dev/loop")
}

type dfRow struct {
	filesystem string
	mount      string
	numbers    [3]uint64
}

func parseDFRow(line string) (dfRow, bool) {
	fields := strings.Fields(line)
	if len(fields) < 6 {
		return dfRow{}, false
	}
	row := dfRow{filesystem: fields[0], mount: strings.Join(fields[5:], " ")}
	for index := range row.numbers {
		value, err := strconv.ParseUint(fields[index+1], 10, 64)
		if err != nil {
			return dfRow{}, false
		}
		row.numbers[index] = value
	}
	return row, true
}

func parseDisks(sizes []string, inodes []string) []Disk {
	inodesByMount := make(map[string][3]uint64, len(inodes))
	for _, line := range inodes {
		if row, valid := parseDFRow(line); valid {
			inodesByMount[row.mount] = row.numbers
		}
	}

	var disks []Disk
	seenMounts := make(map[string]bool)
	seenFilesystems := make(map[string]bool)
	seenSizes := make(map[[3]uint64]bool)
	for _, line := range sizes {
		row, valid := parseDFRow(line)
		if !valid || seenMounts[row.mount] {
			continue
		}
		if row.mount != "/" {
			if row.numbers[0] == 0 || isPseudoFilesystem(row.filesystem) ||
				seenFilesystems[row.filesystem] || seenSizes[row.numbers] {
				continue
			}
		}
		seenMounts[row.mount] = true
		seenFilesystems[row.filesystem] = true
		seenSizes[row.numbers] = true

		counts := inodesByMount[row.mount]
		disks = append(disks, Disk{
			Mount:          strings.Clone(row.mount),
			Filesystem:     strings.Clone(row.filesystem),
			TotalBytes:     row.numbers[0] * 1024,
			UsedBytes:      row.numbers[1] * 1024,
			AvailableBytes: row.numbers[2] * 1024,
			InodesTotal:    counts[0],
			InodesUsed:     counts[1],
		})
	}
	return disks
}
