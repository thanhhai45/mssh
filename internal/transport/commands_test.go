package transport

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

type execServer struct {
	address  string
	hostKey  ssh.PublicKey
	hanging  atomic.Int32
	mostOpen atomic.Int32
	mutex    sync.Mutex
	signals  []string
}

func (server *execServer) signalsSeen() []string {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return append([]string(nil), server.signals...)
}

func newExecServer(t testing.TB) *execServer {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("host key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	server := &execServer{address: listener.Addr().String(), hostKey: signer.PublicKey()}
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go server.serve(connection, config)
		}
	}()
	return server
}

func (server *execServer) serve(connection net.Conn, config *ssh.ServerConfig) {
	defer func() { _ = connection.Close() }()
	serverConnection, channels, requests, err := ssh.NewServerConn(connection, config)
	if err != nil {
		return
	}
	defer func() { _ = serverConnection.Close() }()
	go ssh.DiscardRequests(requests)

	for incoming := range channels {
		channel, channelRequests, err := incoming.Accept()
		if err != nil {
			continue
		}
		go server.handle(channel, channelRequests)
	}
}

func (server *execServer) handle(channel ssh.Channel, requests <-chan *ssh.Request) {
	killed := make(chan struct{})
	var killOnce sync.Once
	for request := range requests {
		switch request.Type {
		case "exec":
			var payload struct{ Command string }
			if err := ssh.Unmarshal(request.Payload, &payload); err != nil {
				_ = request.Reply(false, nil)
				continue
			}
			_ = request.Reply(true, nil)
			go server.execute(channel, payload.Command, killed)
		case "signal":
			var payload struct{ Signal string }
			_ = ssh.Unmarshal(request.Payload, &payload)
			server.mutex.Lock()
			server.signals = append(server.signals, payload.Signal)
			server.mutex.Unlock()
			if payload.Signal == string(ssh.SIGKILL) {
				killOnce.Do(func() { close(killed) })
			}
		default:
			if request.WantReply {
				_ = request.Reply(false, nil)
			}
		}
	}
	killOnce.Do(func() { close(killed) })
}

func (server *execServer) execute(channel ssh.Channel, command string, killed <-chan struct{}) {
	exit := func(status uint32) {
		_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(&struct{ Status uint32 }{status}))
		_ = channel.Close()
	}
	switch {
	case strings.HasPrefix(command, "echo "):
		_, _ = io.WriteString(channel, strings.TrimPrefix(command, "echo ")+"\n")
		exit(0)
	case command == "cat":
		_, _ = io.Copy(channel, channel)
		exit(0)
	case command == "fail":
		_, _ = io.WriteString(channel.Stderr(), "warming up\nboom\n")
		exit(3)
	case command == "ten-kib":
		_, _ = channel.Write(bytes.Repeat([]byte("x"), 10<<10))
		exit(0)
	case command == "flood":
		chunk := bytes.Repeat([]byte("y"), 32<<10)
		for range (5 << 20) / len(chunk) {
			if _, err := channel.Write(chunk); err != nil {
				return
			}
		}
		exit(0)
	case command == "hang":
		open := server.hanging.Add(1)
		for {
			most := server.mostOpen.Load()
			if open <= most || server.mostOpen.CompareAndSwap(most, open) {
				break
			}
		}
		<-killed
		server.hanging.Add(-1)
		_ = channel.Close()
	default:
		_, _ = io.WriteString(channel.Stderr(), "unknown command\n")
		exit(127)
	}
}

func dialExecServer(t testing.TB, server *execServer) *sshSession {
	t.Helper()
	client, err := ssh.Dial("tcp", server.address, &ssh.ClientConfig{
		User:            "tester",
		HostKeyCallback: ssh.FixedHostKey(server.hostKey),
		Timeout:         5 * time.Second,
	})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return &sshSession{client: client}
}

func TestSSHSessionIsACommandRunner(t *testing.T) {
	var session Session = &sshSession{}
	if _, ok := session.(CommandRunner); !ok {
		t.Fatal("sshSession does not run commands")
	}
}

func TestRunReturnsStdout(t *testing.T) {
	session := dialExecServer(t, newExecServer(t))

	stdout, stderr, err := session.Run(context.Background(), "echo hello", nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if string(stdout) != "hello\n" || len(stderr) != 0 {
		t.Fatalf("stdout %q, stderr %q", stdout, stderr)
	}
}

func TestRunSendsStdin(t *testing.T) {
	session := dialExecServer(t, newExecServer(t))

	stdout, _, err := session.Run(context.Background(), "cat", strings.NewReader("from mssh"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if string(stdout) != "from mssh" {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestRunReportsTheExitStatus(t *testing.T) {
	session := dialExecServer(t, newExecServer(t))

	_, stderr, err := session.Run(context.Background(), "fail", nil)
	var exitError *ExitError
	if !errors.As(err, &exitError) {
		t.Fatalf("err = %v, want an *ExitError", err)
	}
	if exitError.Code != 3 {
		t.Errorf("code %d, want 3", exitError.Code)
	}
	if string(stderr) != "warming up\nboom\n" || string(exitError.Stderr) != string(stderr) {
		t.Errorf("stderr %q, error stderr %q", stderr, exitError.Stderr)
	}
	if err.Error() != "the command exited with status 3: boom" {
		t.Errorf("message %q", err.Error())
	}
}

func TestRunKillsTheCommandWhenTheContextEnds(t *testing.T) {
	server := newExecServer(t)
	session := dialExecServer(t, server)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, _, err := session.Run(ctx, "hang", nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the deadline", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("took %v", elapsed)
	}

	deadline := time.Now().Add(2 * time.Second)
	for !contains(server.signalsSeen(), string(ssh.SIGKILL)) {
		if time.Now().After(deadline) {
			t.Fatalf("server saw signals %v, want KILL", server.signalsSeen())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRunStopsAtTheOutputLimit(t *testing.T) {
	session := dialExecServer(t, newExecServer(t))

	_, _, err := session.Run(context.Background(), "flood", nil)
	if !errors.Is(err, ErrOutputTooLarge) {
		t.Fatalf("err = %v, want ErrOutputTooLarge", err)
	}
}

func TestAtMostThreeCommandsRunAtOnce(t *testing.T) {
	server := newExecServer(t)
	session := dialExecServer(t, server)

	ctx, cancel := context.WithCancel(context.Background())
	var finished sync.WaitGroup
	for range 5 {
		finished.Go(func() { _, _, _ = session.Run(ctx, "hang", nil) })
	}

	deadline := time.Now().Add(2 * time.Second)
	for server.hanging.Load() < commandSlots {
		if time.Now().After(deadline) {
			t.Fatalf("only %d commands started", server.hanging.Load())
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	if most := server.mostOpen.Load(); most != commandSlots {
		t.Fatalf("%d commands ran at once, want %d", most, commandSlots)
	}

	cancel()
	finished.Wait()
}

func TestRunFailsOnceTheSessionIsClosed(t *testing.T) {
	session := dialExecServer(t, newExecServer(t))
	session.commands.close()

	_, _, err := session.Run(context.Background(), "echo late", nil)
	if !errors.Is(err, errSessionClosed) {
		t.Fatalf("err = %v, want errSessionClosed", err)
	}
}

func TestStreamReadsUntilClosed(t *testing.T) {
	server := newExecServer(t)
	session := dialExecServer(t, server)

	stream, err := session.Stream(context.Background(), "echo line")
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	output, err := io.ReadAll(stream)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(output) != "line\n" {
		t.Fatalf("output %q", output)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	for range streamSlots + 1 {
		stream, err := session.Stream(context.Background(), "hang")
		if err != nil {
			t.Fatalf("Stream: %v", err)
		}
		_ = stream.Close()
	}
}

func TestStreamsHaveTheirOwnSlots(t *testing.T) {
	server := newExecServer(t)
	session := dialExecServer(t, server)

	runs, stopRuns := context.WithCancel(context.Background())
	var finished sync.WaitGroup
	for range commandSlots {
		finished.Go(func() { _, _, _ = session.Run(runs, "hang", nil) })
	}
	defer func() {
		stopRuns()
		finished.Wait()
	}()
	waitForHanging(t, server, commandSlots)

	streamsContext, stopStreams := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopStreams()
	var streams []io.ReadCloser
	for range streamSlots {
		stream, err := session.Stream(streamsContext, "hang")
		if err != nil {
			t.Fatalf("a stream waited behind busy commands: %v", err)
		}
		streams = append(streams, stream)
	}
	waitForHanging(t, server, commandSlots+streamSlots)

	waiting, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := session.Stream(waiting, "hang"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stream %d: %v, want it to wait for a free slot", streamSlots+1, err)
	}

	_ = streams[0].Close()
	again, err := session.Stream(context.Background(), "hang")
	if err != nil {
		t.Fatalf("a closed stream did not give its slot back: %v", err)
	}
	_ = again.Close()
	for _, stream := range streams[1:] {
		_ = stream.Close()
	}
}

func waitForHanging(t *testing.T, server *execServer, want int32) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for server.hanging.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("only %d commands hang, want %d", server.hanging.Load(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestStreamFailsOnceTheSessionIsClosed(t *testing.T) {
	session := dialExecServer(t, newExecServer(t))
	session.commands.close()

	if _, err := session.Stream(context.Background(), "hang"); !errors.Is(err, errSessionClosed) {
		t.Fatalf("err = %v, want errSessionClosed", err)
	}
}

func TestStreamEndsWithItsContext(t *testing.T) {
	server := newExecServer(t)
	session := dialExecServer(t, server)

	ctx, cancel := context.WithCancel(context.Background())
	stream, err := session.Stream(ctx, "hang")
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	cancel()

	done := make(chan error, 1)
	go func() {
		_, err := io.ReadAll(stream)
		done <- err
	}()
	select {
	case _ = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the stream kept going after its context ended")
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func BenchmarkRunTenKiB(b *testing.B) {
	server := newExecServer(b)
	session := dialExecServer(b, server)
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := session.Run(context.Background(), "ten-kib", nil); err != nil {
			b.Fatalf("Run: %v", err)
		}
	}
}
