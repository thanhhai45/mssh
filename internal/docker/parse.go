package docker

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"mssh/internal/remote"
)

type Container struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Image          string `json:"image"`
	State          string `json:"state"`
	Status         string `json:"status"`
	Health         string `json:"health"`
	ExitCode       int    `json:"exitCode"`
	Ports          string `json:"ports"`
	ComposeProject string `json:"composeProject"`
	CreatedAt      int64  `json:"createdAt"`
}

type Stats struct {
	Name          string  `json:"name"`
	CPUPercent    float64 `json:"cpuPercent"`
	MemoryBytes   int64   `json:"memoryBytes"`
	MemoryLimit   int64   `json:"memoryLimit"`
	MemoryPercent float64 `json:"memoryPercent"`
}

type Overview struct {
	Version    string      `json:"version"`
	Containers []Container `json:"containers"`
	Stats      []Stats     `json:"stats"`
}

type Mount struct {
	Type        string `json:"type"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	ReadOnly    bool   `json:"readOnly"`
}

type Details struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Image         string   `json:"image"`
	State         string   `json:"state"`
	ExitCode      int      `json:"exitCode"`
	OOMKilled     bool     `json:"oomKilled"`
	CreatedAt     int64    `json:"createdAt"`
	StartedAt     int64    `json:"startedAt"`
	RestartPolicy string   `json:"restartPolicy"`
	RestartCount  int      `json:"restartCount"`
	Networks      []string `json:"networks"`
	Mounts        []Mount  `json:"mounts"`
	Ports         []string `json:"ports"`
	Logs          []string `json:"logs"`
}

type Unavailable struct {
	Reason string
}

func (unavailable *Unavailable) Error() string {
	return unavailable.Reason
}

func (container Container) Active() bool {
	switch container.State {
	case "running", "restarting", "paused":
		return true
	}
	return false
}

func (container Container) Troubled() bool {
	switch {
	case container.State == "restarting":
		return true
	case container.State == "exited" && !stoppedOnPurpose(container.ExitCode):
		return true
	case container.State == "dead":
		return true
	}
	return container.Health == "unhealthy"
}

func stoppedOnPurpose(exitCode int) bool {
	switch exitCode {
	case 0, 130, 137, 143:
		return true
	}
	return false
}

var (
	versionPattern = regexp.MustCompile(`^\d+\.\d+`)
	exitPattern    = regexp.MustCompile(`^(?:Exited|Restarting) \((-?\d+)\)`)
	healthPattern  = regexp.MustCompile(`\((healthy|unhealthy|health: starting)\)`)
)

func ParseOverview(output []byte) (Overview, error) {
	_, sections := remote.Sections(output)

	versionLines := sections[sectionVersion]
	version := ""
	if len(versionLines) > 0 {
		version = strings.TrimSpace(versionLines[0])
	}
	if !versionPattern.MatchString(version) {
		return Overview{}, unavailable(versionLines, "")
	}

	overview := Overview{Version: version, Containers: []Container{}, Stats: []Stats{}}
	var failures []string
	for _, line := range sections[sectionContainers] {
		container, ok := parseContainer(line)
		if !ok {
			if !strings.HasPrefix(strings.TrimSpace(line), "{") {
				failures = append(failures, line)
			}
			continue
		}
		overview.Containers = append(overview.Containers, container)
	}
	if len(overview.Containers) == 0 && len(failures) > 0 {
		return Overview{}, unavailable(failures, "")
	}

	for _, line := range sections[sectionStats] {
		if stats, ok := parseStats(line); ok {
			overview.Stats = append(overview.Stats, stats)
		}
	}
	return overview, nil
}

func ParseDetails(output []byte, name string) (Details, error) {
	text := strings.ReplaceAll(string(output), "\r\n", "\n")
	inspected, logs, _ := strings.Cut(text, logsMarker+"\n")
	if !strings.Contains(text, logsMarker) {
		inspected, logs = text, ""
	}

	var raw inspectOutput
	trimmed := strings.TrimSpace(inspected)
	if err := json.Unmarshal([]byte(trimmed), &raw); err != nil || raw.ID == "" {
		return Details{}, unavailable(strings.Split(trimmed, "\n"), name)
	}

	details := Details{
		ID:            raw.ID,
		Name:          strings.TrimPrefix(raw.Name, "/"),
		Image:         raw.Config.Image,
		State:         raw.State.Status,
		ExitCode:      raw.State.ExitCode,
		OOMKilled:     raw.State.OOMKilled,
		CreatedAt:     unixOf(raw.Created),
		StartedAt:     unixOf(raw.State.StartedAt),
		RestartPolicy: raw.HostConfig.RestartPolicy.Name,
		RestartCount:  raw.RestartCount,
		Networks:      []string{},
		Mounts:        []Mount{},
		Ports:         []string{},
		Logs:          logLines(logs),
	}
	for network := range raw.NetworkSettings.Networks {
		details.Networks = append(details.Networks, network)
	}
	sort.Strings(details.Networks)

	for _, mount := range raw.Mounts {
		source := mount.Source
		if mount.Type == "volume" && mount.Name != "" {
			source = mount.Name
		}
		details.Mounts = append(details.Mounts, Mount{
			Type:        mount.Type,
			Source:      source,
			Destination: mount.Destination,
			ReadOnly:    !mount.RW,
		})
	}

	for port, bindings := range raw.NetworkSettings.Ports {
		if len(bindings) == 0 {
			details.Ports = append(details.Ports, port)
			continue
		}
		for _, binding := range bindings {
			details.Ports = append(details.Ports, hostAddress(binding.HostIP, binding.HostPort)+"→"+port)
		}
	}
	sort.Strings(details.Ports)
	return details, nil
}

type inspectOutput struct {
	ID           string `json:"Id"`
	Name         string `json:"Name"`
	Created      string `json:"Created"`
	RestartCount int    `json:"RestartCount"`
	State        struct {
		Status    string `json:"Status"`
		ExitCode  int    `json:"ExitCode"`
		OOMKilled bool   `json:"OOMKilled"`
		StartedAt string `json:"StartedAt"`
	} `json:"State"`
	Config struct {
		Image string `json:"Image"`
	} `json:"Config"`
	HostConfig struct {
		RestartPolicy struct {
			Name string `json:"Name"`
		} `json:"RestartPolicy"`
	} `json:"HostConfig"`
	Mounts []struct {
		Type        string `json:"Type"`
		Name        string `json:"Name"`
		Source      string `json:"Source"`
		Destination string `json:"Destination"`
		RW          bool   `json:"RW"`
	} `json:"Mounts"`
	NetworkSettings struct {
		Networks map[string]json.RawMessage `json:"Networks"`
		Ports    map[string][]struct {
			HostIP   string `json:"HostIp"`
			HostPort string `json:"HostPort"`
		} `json:"Ports"`
	} `json:"NetworkSettings"`
}

type psLine struct {
	ID        string `json:"ID"`
	Names     string `json:"Names"`
	Image     string `json:"Image"`
	State     string `json:"State"`
	Status    string `json:"Status"`
	Ports     string `json:"Ports"`
	Labels    string `json:"Labels"`
	CreatedAt string `json:"CreatedAt"`
}

type statsLine struct {
	Name     string `json:"Name"`
	CPUPerc  string `json:"CPUPerc"`
	MemUsage string `json:"MemUsage"`
	MemPerc  string `json:"MemPerc"`
}

func parseContainer(line string) (Container, bool) {
	var raw psLine
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &raw); err != nil || raw.ID == "" {
		return Container{}, false
	}
	name, _, _ := strings.Cut(raw.Names, ",")
	container := Container{
		ID:             raw.ID,
		Name:           name,
		Image:          raw.Image,
		State:          raw.State,
		Status:         raw.Status,
		Ports:          raw.Ports,
		ComposeProject: label(raw.Labels, "com.docker.compose.project"),
		CreatedAt:      createdAt(raw.CreatedAt),
	}
	if container.State == "" {
		container.State = stateOf(raw.Status)
	}
	if match := exitPattern.FindStringSubmatch(raw.Status); match != nil {
		container.ExitCode, _ = strconv.Atoi(match[1])
	}
	if match := healthPattern.FindStringSubmatch(raw.Status); match != nil {
		container.Health = strings.TrimPrefix(match[1], "health: ")
	}
	return container, true
}

func parseStats(line string) (Stats, bool) {
	var raw statsLine
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &raw); err != nil || raw.Name == "" {
		return Stats{}, false
	}
	stats := Stats{Name: raw.Name}
	stats.CPUPercent, _ = percent(raw.CPUPerc)
	stats.MemoryPercent, _ = percent(raw.MemPerc)
	used, limit, _ := strings.Cut(raw.MemUsage, "/")
	stats.MemoryBytes, _ = ParseBytes(used)
	stats.MemoryLimit, _ = ParseBytes(limit)
	return stats, true
}

func stateOf(status string) string {
	switch {
	case strings.HasPrefix(status, "Up") && strings.Contains(status, "(Paused)"):
		return "paused"
	case strings.HasPrefix(status, "Up"):
		return "running"
	case strings.HasPrefix(status, "Exited"):
		return "exited"
	case strings.HasPrefix(status, "Restarting"):
		return "restarting"
	case strings.HasPrefix(status, "Created"):
		return "created"
	case strings.HasPrefix(status, "Removal"):
		return "removing"
	case strings.HasPrefix(status, "Dead"):
		return "dead"
	}
	return ""
}

func label(labels string, key string) string {
	for _, pair := range strings.Split(labels, ",") {
		if value, ok := strings.CutPrefix(pair, key+"="); ok {
			return value
		}
	}
	return ""
}

func createdAt(text string) int64 {
	fields := strings.Fields(text)
	if len(fields) < 3 {
		return 0
	}
	parsed, err := time.Parse("2006-01-02 15:04:05 -0700", strings.Join(fields[:3], " "))
	if err != nil {
		return 0
	}
	return parsed.Unix()
}

func unixOf(text string) int64 {
	parsed, err := time.Parse(time.RFC3339Nano, text)
	if err != nil || parsed.Year() < 2000 {
		return 0
	}
	return parsed.Unix()
}

func percent(text string) (float64, bool) {
	value, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(text), "%"), 64)
	return value, err == nil
}

var byteUnits = map[string]float64{
	"b":   1,
	"kb":  1e3,
	"mb":  1e6,
	"gb":  1e9,
	"tb":  1e12,
	"kib": 1 << 10,
	"mib": 1 << 20,
	"gib": 1 << 30,
	"tib": 1 << 40,
}

func ParseBytes(text string) (int64, bool) {
	text = strings.TrimSpace(text)
	split := strings.IndexFunc(text, func(character rune) bool {
		return (character < '0' || character > '9') && character != '.'
	})
	if split <= 0 {
		return 0, false
	}
	number, err := strconv.ParseFloat(text[:split], 64)
	if err != nil {
		return 0, false
	}
	scale, ok := byteUnits[strings.ToLower(strings.TrimSpace(text[split:]))]
	if !ok {
		return 0, false
	}
	return int64(number * scale), true
}

func hostAddress(host string, port string) string {
	switch host {
	case "", "0.0.0.0":
		return port
	case "::":
		return "[::]:" + port
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]:" + port
	}
	return host + ":" + port
}

func logLines(text string) []string {
	lines := []string{}
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if line == "" && len(lines) == 0 {
			continue
		}
		lines = append(lines, line)
	}
	if len(lines) > DetailLogLines {
		lines = lines[len(lines)-DetailLogLines:]
	}
	return lines
}

func unavailable(lines []string, name string) error {
	output := strings.TrimSpace(strings.Join(lines, "\n"))
	if reason := Explain(output, name); reason != "" {
		return &Unavailable{Reason: reason}
	}
	if output == "" {
		return &Unavailable{Reason: "Docker printed nothing. Is it installed on this machine?"}
	}
	last := output[strings.LastIndex(output, "\n")+1:]
	return &Unavailable{Reason: fmt.Sprintf("Docker did not answer: %s", strings.TrimSpace(last))}
}
