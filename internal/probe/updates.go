package probe

import (
	"strings"

	"mssh/internal/remote"
)

const updatesScript = `exec 2>/dev/null
if command -v apt >/dev/null; then
	echo apt
	apt list --upgradable
elif command -v dnf >/dev/null; then
	echo dnf
	dnf -q -C check-update
elif command -v yum >/dev/null; then
	echo yum
	yum -q -C check-update
elif command -v apk >/dev/null; then
	echo apk
	apk list -u
fi
exit 0`

var UpdatesCommand = "sh -c " + remote.Quote(updatesScript)

type Updates struct {
	Manager  string `json:"manager"`
	Count    int    `json:"count"`
	Security *int   `json:"security"`
}

func ParseUpdates(output []byte) (Updates, bool) {
	var lines []string
	for _, line := range strings.Split(string(output), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if len(lines) == 0 {
		return Updates{}, false
	}

	updates := Updates{Manager: lines[0]}
	listed := lines[1:]
	switch updates.Manager {
	case "apt":
		security := 0
		for _, line := range listed {
			if !strings.Contains(line, "[upgradable from") {
				continue
			}
			updates.Count++
			if source, _, _ := strings.Cut(line, " "); strings.Contains(source, "-security") {
				security++
			}
		}
		updates.Security = &security
	case "apk":
		for _, line := range listed {
			if strings.Contains(line, "[upgradable from") {
				updates.Count++
			}
		}
	case "dnf", "yum":
		for _, line := range listed {
			if strings.HasPrefix(line, "Obsoleting") {
				break
			}
			fields := strings.Fields(line)
			if len(fields) == 3 && strings.Contains(fields[0], ".") {
				updates.Count++
			}
		}
	default:
		return Updates{}, false
	}
	return updates, true
}
