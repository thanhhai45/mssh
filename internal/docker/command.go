package docker

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"mssh/internal/remote"
)

type Action string

const (
	ActionStart   Action = "start"
	ActionStop    Action = "stop"
	ActionRestart Action = "restart"
)

const DetailLogLines = 20

const (
	sectionVersion    = "version"
	sectionContainers = "containers"
	sectionStats      = "stats"
	logsMarker        = "@@mssh-docker-logs@@"
)

var (
	ErrBadName   = errors.New("bad container name")
	ErrBadAction = errors.New("unknown container action")
)

var namePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func CheckName(name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("%w: %q", ErrBadName, name)
	}
	return nil
}

func ListCommand() string {
	return shell(versionPart(), containersPart())
}

func OverviewCommand() string {
	return shell(versionPart(), containersPart(), statsPart())
}

func DetailsCommand(name string) (string, error) {
	if err := CheckName(name); err != nil {
		return "", err
	}
	quoted := remote.Quote(name)
	return shell(
		"docker inspect --format '{{json .}}' "+quoted+" 2>&1",
		"echo "+logsMarker,
		"docker logs --tail "+strconv.Itoa(DetailLogLines)+" "+quoted+" 2>&1",
	), nil
}

func ActionCommand(action Action, name string) (string, error) {
	switch action {
	case ActionStart, ActionStop, ActionRestart:
	default:
		return "", fmt.Errorf("%w: %q", ErrBadAction, action)
	}
	if err := CheckName(name); err != nil {
		return "", err
	}
	return shell("docker " + string(action) + " " + remote.Quote(name) + " 2>&1"), nil
}

func versionPart() string {
	return "echo @@" + sectionVersion + "; docker version --format '{{.Server.Version}}' 2>&1"
}

func containersPart() string {
	return "echo @@" + sectionContainers + "; docker ps -a --no-trunc --format '{{json .}}' 2>&1"
}

func statsPart() string {
	return "echo @@" + sectionStats + "; docker stats --no-stream --format '{{json .}}' 2>&1"
}

func shell(parts ...string) string {
	return "sh -c " + remote.Quote(strings.Join(parts, "; "))
}
