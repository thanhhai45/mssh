package transport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	defaultCommandTimeout = 30 * time.Second
	maxCommandOutput      = 4 << 20
	commandSlots          = 3
	streamSlots           = 2
)

type commandChannels struct {
	mutex   sync.Mutex
	slots   chan struct{}
	streams chan struct{}
	done    chan struct{}
	closed  bool
}

func (channels *commandChannels) ready() (chan struct{}, chan struct{}, chan struct{}, bool) {
	channels.mutex.Lock()
	defer channels.mutex.Unlock()
	if channels.slots == nil {
		channels.slots = make(chan struct{}, commandSlots)
		channels.streams = make(chan struct{}, streamSlots)
		channels.done = make(chan struct{})
	}
	return channels.slots, channels.streams, channels.done, channels.closed
}

func (channels *commandChannels) acquire(ctx context.Context) error {
	slots, _, done, closed := channels.ready()
	return take(ctx, slots, done, closed)
}

func (channels *commandChannels) acquireStream(ctx context.Context) error {
	_, streams, done, closed := channels.ready()
	return take(ctx, streams, done, closed)
}

func take(ctx context.Context, slots chan struct{}, done chan struct{}, closed bool) error {
	if closed {
		return errSessionClosed
	}
	select {
	case slots <- struct{}{}:
		return nil
	case <-done:
		return errSessionClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (channels *commandChannels) release() {
	slots, _, _, _ := channels.ready()
	<-slots
}

func (channels *commandChannels) releaseStream() {
	_, streams, _, _ := channels.ready()
	<-streams
}

func (channels *commandChannels) close() {
	_, _, done, _ := channels.ready()
	channels.mutex.Lock()
	defer channels.mutex.Unlock()
	if !channels.closed {
		channels.closed = true
		close(done)
	}
}

type limitedBuffer struct {
	buffer     bytes.Buffer
	limit      int
	overflowed bool
	onOverflow func()
}

func (limited *limitedBuffer) Write(payload []byte) (int, error) {
	if limited.overflowed {
		return len(payload), nil
	}
	room := limited.limit - limited.buffer.Len()
	if len(payload) > room {
		limited.buffer.Write(payload[:room])
		limited.overflowed = true
		if limited.onOverflow != nil {
			limited.onOverflow()
		}
		return len(payload), nil
	}
	return limited.buffer.Write(payload)
}

func (session *sshSession) Run(ctx context.Context, command string, stdin io.Reader) ([]byte, []byte, error) {
	return runOverSSH(ctx, &session.commands, session.client, command, stdin)
}

func (session *sshSession) Stream(ctx context.Context, command string) (io.ReadCloser, error) {
	return streamOverSSH(ctx, &session.commands, session.client, command)
}

func runOverSSH(
	ctx context.Context,
	channels *commandChannels,
	client *ssh.Client,
	command string,
	stdin io.Reader,
) ([]byte, []byte, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultCommandTimeout)
		defer cancel()
	}
	if err := channels.acquire(ctx); err != nil {
		return nil, nil, err
	}
	defer channels.release()

	remote, err := client.NewSession()
	if err != nil {
		return nil, nil, fmt.Errorf("open a command channel: %w", err)
	}
	defer func() { _ = remote.Close() }()

	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			_ = remote.Signal(ssh.SIGKILL)
			_ = remote.Close()
		})
	}
	stdout := &limitedBuffer{limit: maxCommandOutput, onOverflow: stop}
	stderr := &limitedBuffer{limit: maxCommandOutput, onOverflow: stop}
	remote.Stdout = stdout
	remote.Stderr = stderr
	if stdin != nil {
		remote.Stdin = stdin
	}

	if err := remote.Start(command); err != nil {
		return nil, nil, fmt.Errorf("start the command: %w", err)
	}

	finished := make(chan error, 1)
	go func() { finished <- remote.Wait() }()

	select {
	case err = <-finished:
	case <-ctx.Done():
		stop()
		return nil, nil, ctx.Err()
	}

	if stdout.overflowed || stderr.overflowed {
		return nil, nil, ErrOutputTooLarge
	}

	var exitStatus *ssh.ExitError
	switch {
	case err == nil:
		return stdout.buffer.Bytes(), stderr.buffer.Bytes(), nil
	case errors.As(err, &exitStatus):
		return stdout.buffer.Bytes(), stderr.buffer.Bytes(),
			&ExitError{Code: exitStatus.ExitStatus(), Stderr: stderr.buffer.Bytes()}
	default:
		return stdout.buffer.Bytes(), stderr.buffer.Bytes(), fmt.Errorf("run the command: %w", err)
	}
}

type commandStream struct {
	io.Reader
	closeOnce sync.Once
	stop      func()
}

func (stream *commandStream) Close() error {
	stream.closeOnce.Do(stream.stop)
	return nil
}

func streamOverSSH(
	ctx context.Context,
	channels *commandChannels,
	client *ssh.Client,
	command string,
) (io.ReadCloser, error) {
	if err := channels.acquireStream(ctx); err != nil {
		return nil, err
	}

	remote, err := client.NewSession()
	if err != nil {
		channels.releaseStream()
		return nil, fmt.Errorf("open a command channel: %w", err)
	}
	output, err := remote.StdoutPipe()
	if err != nil {
		_ = remote.Close()
		channels.releaseStream()
		return nil, fmt.Errorf("attach stdout: %w", err)
	}
	remote.Stderr = io.Discard

	if err := remote.Start(command); err != nil {
		_ = remote.Close()
		channels.releaseStream()
		return nil, fmt.Errorf("start the command: %w", err)
	}

	closed := make(chan struct{})
	stream := &commandStream{
		Reader: output,
		stop: func() {
			close(closed)
			_ = remote.Signal(ssh.SIGKILL)
			_ = remote.Close()
			channels.releaseStream()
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
