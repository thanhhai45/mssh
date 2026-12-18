package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

const sshFailedExitCode = 255

func (session *sshConfigSession) commandArguments(command string) []string {
	return append(session.clientArguments(),
		"-o", "BatchMode=yes",
		"-o", "RemoteCommand=none",
		"-T", "--", session.alias, command)
}

func (session *sshConfigSession) newCommand(ctx context.Context, command string) *exec.Cmd {
	process := exec.CommandContext(ctx, "ssh", session.commandArguments(command)...)
	process.Env = session.environment
	process.WaitDelay = time.Second
	return process
}

func (session *sshConfigSession) Run(ctx context.Context, command string, stdin io.Reader) ([]byte, []byte, error) {
	if session.controlPath == "" {
		return nil, nil, ErrNoCommands
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultCommandTimeout)
		defer cancel()
	}
	if err := session.commands.acquire(ctx); err != nil {
		return nil, nil, err
	}
	defer session.commands.release()

	process := session.newCommand(ctx, command)
	var killOnce sync.Once
	kill := func() {
		killOnce.Do(func() {
			if process.Process != nil {
				_ = process.Process.Kill()
			}
		})
	}
	stdout := &limitedBuffer{limit: maxCommandOutput, onOverflow: kill}
	stderr := &limitedBuffer{limit: maxCommandOutput, onOverflow: kill}
	process.Stdout = stdout
	process.Stderr = stderr
	process.Stdin = stdin

	err := process.Run()
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if stdout.overflowed || stderr.overflowed {
		return nil, nil, ErrOutputTooLarge
	}

	var exitStatus *exec.ExitError
	switch {
	case err == nil:
		return stdout.buffer.Bytes(), stderr.buffer.Bytes(), nil
	case errors.As(err, &exitStatus) && exitStatus.ExitCode() == sshFailedExitCode:
		return nil, stderr.buffer.Bytes(), sshFailure(stderr.buffer.String())
	case errors.As(err, &exitStatus):
		return stdout.buffer.Bytes(), stderr.buffer.Bytes(),
			&ExitError{Code: exitStatus.ExitCode(), Stderr: stderr.buffer.Bytes()}
	default:
		return nil, nil, fmt.Errorf("run ssh: %w", err)
	}
}

func sshFailure(stderr string) error {
	if message := lastLines(stderr, 3); message != "" {
		return fmt.Errorf("ssh could not run the command: %s", message)
	}
	return errors.New("ssh could not run the command")
}

func (session *sshConfigSession) Stream(ctx context.Context, command string) (io.ReadCloser, error) {
	if session.controlPath == "" {
		return nil, ErrNoCommands
	}
	if err := session.commands.acquireStream(ctx); err != nil {
		return nil, err
	}

	process := session.newCommand(ctx, command)
	process.Stderr = io.Discard
	output, err := process.StdoutPipe()
	if err != nil {
		session.commands.releaseStream()
		return nil, fmt.Errorf("attach stdout: %w", err)
	}
	if err := process.Start(); err != nil {
		session.commands.releaseStream()
		return nil, fmt.Errorf("start ssh: %w", err)
	}

	closed := make(chan struct{})
	stream := &commandStream{
		Reader: output,
		stop: func() {
			close(closed)
			_ = process.Process.Kill()
			_ = process.Wait()
			session.commands.releaseStream()
		},
	}
	go func() {
		select {
		case <-ctx.Done():
			_ = stream.Close()
		case <-closed:
		}
	}()
	return stream, nil
}
