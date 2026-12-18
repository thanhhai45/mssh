package logs

import (
	"fmt"
	"strconv"

	"mssh/internal/remote"
	"mssh/internal/store"
)

const (
	FollowLines  = 500
	PreviewLines = 3
)

func Shown(source store.LogSource, follow bool) (string, error) {
	lines := strconv.Itoa(PreviewLines)
	followFlag := ""
	if follow {
		lines = strconv.Itoa(FollowLines)
		followFlag = " -f"
	}
	target := remote.Quote(source.Target)

	var command string
	switch source.Kind {
	case store.LogSourceFile:
		if follow {
			followFlag = " -F"
		}
		command = "tail -n " + lines + followFlag + " " + target
	case store.LogSourceSystemd:
		command = "journalctl -u " + target + " -n " + lines + followFlag + " --no-pager"
	case store.LogSourceDocker:
		command = "docker logs" + followFlag + " --tail " + lines + " " + target
	default:
		return "", fmt.Errorf("unknown log source kind %q", source.Kind)
	}

	if source.UseSudo {
		command = "sudo -n " + command
	}
	return command, nil
}

func Command(source store.LogSource, follow bool) (string, error) {
	shown, err := Shown(source, follow)
	if err != nil {
		return "", err
	}
	return "sh -c " + remote.Quote("exec "+shown+" 2>&1"), nil
}

func needsPasswordMessage(kind store.LogSourceKind) string {
	group, warning := "adm", ""
	switch kind {
	case store.LogSourceSystemd:
		group = "systemd-journal"
	case store.LogSourceDocker:
		group, warning = "docker", " (members of docker are as powerful as root)"
	}
	return "sudo wants a password, and mssh never types one. To read without sudo, add your user to the " +
		group + " group" + warning + " with: sudo usermod -aG " + group + " $USER, then reconnect and turn off " +
		"Read with sudo. Or let this command run without a password (NOPASSWD in /etc/sudoers.d)."
}
