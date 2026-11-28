package remote

import (
	"bytes"
	"strings"
)

func Quote(argument string) string {
	if argument == "" {
		return "''"
	}
	if strings.IndexFunc(argument, needsQuoting) == -1 {
		return argument
	}
	return "'" + strings.ReplaceAll(argument, "'", `'\''`) + "'"
}

func needsQuoting(character rune) bool {
	switch {
	case character >= 'a' && character <= 'z',
		character >= 'A' && character <= 'Z',
		character >= '0' && character <= '9':
		return false
	}
	return !strings.ContainsRune("@%+=:,./_-", character)
}

func WithSudo(command string) string {
	return "sudo -n sh -c " + Quote(command)
}

func IsSudoPasswordRequired(stderr []byte) bool {
	lowered := bytes.ToLower(stderr)
	return bytes.Contains(lowered, []byte("a password is required")) ||
		bytes.Contains(lowered, []byte("a terminal is required"))
}
