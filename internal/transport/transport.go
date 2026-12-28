package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/pkg/sftp"
)

const (
	KindSSH       = "ssh"
	KindSSM       = "ssm"
	KindSSMSSH    = "ssm-ssh"
	KindSSHConfig = "ssh-config"
	KindECSExec   = "ecs-exec"
)

const (
	AuthAgent    = "agent"
	AuthKey      = "key"
	AuthPassword = "password"
)

var ErrPasswordRequired = errors.New("password required")

// Size is the terminal geometry a session starts with, in character cells.
type Size struct {
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

// Config is everything a dialer needs, already resolved. No database lookups,
// no inheritance rules and no keychain access happen inside this package.
type Config struct {
	Kind       string
	Target     string // Target is a hostname or IP for KindSSH, an instance id for the SSM kinds, a service for KindECSExec.
	Port       int
	Username   string
	AuthMethod string
	KeyPath    string
	Password   string
	AWSProfile string
	AWSRegion  string
	// AWS Credentials is set when the workspace keeps its own keys in mssh
	// rather than relying on the AWS CLI's configuration. nil means "let the CLI decide"
	// which is how every connection worked before this.
	AWSCredentials *AWSCredentials
	// Extra carries rarely-used options as JSON, straight from the
	// connection's extra column. Nothing here is ever queried or validated.
	Extra string
	// KnownHostsPath is where host keys are verified against. Empty means
	// ~/.ssh/known_hosts.
	KnownHostsPath string
}

// AWSCredentials is a key pair, handed to the aws process through its environment and never through its arguments
// arguments are visible to every user on the machine throigh ps; a process's environment is not.
type AWSCredentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
}

type Session interface {
	Write(payload []byte) (int, error)
	Resize(size Size) error
	Close() error
}

// FileBrowser is a Session that can also move files, over the SSH connection
// it already holds: no second login, no second tunnel. The ssh and ssm-ssh
// kinds hold that connection themselves; ssh-config shares the one its ssh
// command holds. ssm runs a program with no SSH connection to share.
//
// A separate interface rather than a method on Session, so that a session
// without files does not have to pretend to have them.
type FileBrowser interface {
	// SFTP returns the session's file client, opened on first use and shared
	// after that. It is closed with the session.
	SFTP() (*sftp.Client, error)
}

// Lander is a Session whose target named a way to find the machine rather
// than the machine itself, and that can say where it ended up. ecs-exec is
// one: its target is a service, and it lands in one of the service's tasks.
type Lander interface {
	LandedOn() string
}

// LandedOn is where a session really went, or "" when its target already says.
func LandedOn(session Session) string {
	if lander, ok := session.(Lander); ok {
		return lander.LandedOn()
	}
	return ""
}

// ErrNoFileBrowsing is what a session that cannot move files answers.
var ErrNoFileBrowsing = errors.New(
	"this connection runs a program rather than holding an SSH connection, so it cannot browse files")

type CommandRunner interface {
	Run(ctx context.Context, command string, stdin io.Reader) (stdout []byte, stderr []byte, err error)
	Stream(ctx context.Context, command string) (io.ReadCloser, error)
}

var ErrNoCommands = errors.New(
	"this connection runs a program rather than holding an SSH connection, so it cannot run commands; use SSH over SSM instead")

var ErrOutputTooLarge = errors.New("the command printed more than 4 MiB")

type ExitError struct {
	Code   int
	Stderr []byte
}

func (exitError *ExitError) Error() string {
	message := strings.TrimSpace(string(exitError.Stderr))
	if index := strings.LastIndexByte(message, '\n'); index >= 0 {
		message = message[index+1:]
	}
	if message == "" {
		return fmt.Sprintf("the command exited with status %d", exitError.Code)
	}
	return fmt.Sprintf("the command exited with status %d: %s", exitError.Code, message)
}

type Dialer interface {
	// Name is used in error messages.
	Name() string
	// Preflight fails before any network traffic when the machine is missing
	// something the dial needs. Its errors should say what to do about it.
	Preflight(config Config) error
	// Dial opens a session. onOutput is called with each chunk the remote
	// sends; onExit is called once, when the session ends for any reason.
	Dial(
		dialContext context.Context,
		config Config,
		size Size,
		onOutput func([]byte),
		onExit func(error),
	) (Session, error)
}

func For(kind string) (Dialer, error) {
	switch kind {
	case KindSSH:
		return sshDialer{}, nil
	case KindSSM:
		return ssmDialer{}, nil
	case KindSSMSSH:
		return ssmSSHDialer{}, nil
	case KindSSHConfig:
		return sshConfigDialer{}, nil
	case KindECSExec:
		return ecsExecDialer{}, nil
	default:
		return nil, fmt.Errorf("unknown connection kind %q", kind)
	}
}
