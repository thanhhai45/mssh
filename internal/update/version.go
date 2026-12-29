package update

import (
	"fmt"
	"strconv"
	"strings"
)

func parseVersion(text string) ([3]uint64, error) {
	var version [3]uint64
	parts := strings.Split(text, ".")
	if len(parts) != len(version) {
		return version, fmt.Errorf("version %q is not major.minor.patch", text)
	}
	for index, part := range parts {
		number, err := strconv.ParseUint(part, 10, 32)
		if err != nil {
			return version, fmt.Errorf("version %q is not major.minor.patch", text)
		}
		version[index] = number
	}
	return version, nil
}

func Newer(candidate string, current string) (bool, error) {
	next, err := parseVersion(candidate)
	if err != nil {
		return false, err
	}
	running, err := parseVersion(current)
	if err != nil {
		return false, err
	}
	for index := range next {
		if next[index] != running[index] {
			return next[index] > running[index], nil
		}
	}
	return false, nil
}
