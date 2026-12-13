package logs

import (
	"strings"

	"mssh/internal/docker"
	"mssh/internal/store"
)

func explainFailure(source store.LogSource, output string) string {
	lowered := strings.ToLower(output)
	target := source.Target

	switch source.Kind {
	case store.LogSourceFile:
		switch {
		case strings.Contains(lowered, "no such file or directory"):
			return target + " does not exist on this machine. Check the path, or use Browse… to find the log."
		case strings.Contains(lowered, "permission denied"):
			return "This user cannot read " + target + ". Turn on Read with sudo, or add your user to the group that owns the log " +
				"(often adm: sudo usermod -aG adm $USER, then reconnect)."
		case strings.Contains(lowered, "is a directory"):
			return target + " is a folder, not a file. Use Browse… to pick a log inside it."
		}
	case store.LogSourceSystemd:
		switch {
		case notInstalled(lowered, "journalctl"):
			return "journalctl is not on this machine, so it does not use systemd. Add the service's log file instead."
		case strings.Contains(lowered, "users in groups"):
			return "This user cannot read the system journal. Turn on Read with sudo, or add your user to the systemd-journal group " +
				"(sudo usermod -aG systemd-journal $USER, then reconnect)."
		}
	case store.LogSourceDocker:
		if docker.CannotReachSocket(lowered) {
			return "This user cannot talk to Docker. Turn on Read with sudo, or add your user to the docker group " +
				"(sudo usermod -aG docker $USER, then reconnect; members of docker are as powerful as root)."
		}
		return docker.Explain(output, target)
	}
	return ""
}

func notInstalled(lowered string, program string) bool {
	return docker.NotInstalled(lowered, program)
}

func journalIsEmpty(source store.LogSource, output string) bool {
	return source.Kind == store.LogSourceSystemd && strings.Contains(output, "-- No entries --")
}

func emptyJournalMessage(source store.LogSource) string {
	return "The journal has no entries for " + source.Target +
		". Check the unit name (systemctl list-units --type=service lists them), or wait until it writes something."
}
