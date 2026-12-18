package transport

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSSHConfigSessionIsACommandRunner(t *testing.T) {
	var session Session = &sshConfigSession{}
	if _, ok := session.(CommandRunner); !ok {
		t.Fatal("sshConfigSession does not run commands")
	}
}

func TestCommandArgumentsGoThroughTheMaster(t *testing.T) {
	session := &sshConfigSession{alias: "prod-web-1", controlPath: "/tmp/mssh-1/ssh"}
	got := session.commandArguments("df -kP")

	for _, option := range []string{"ControlMaster=no", "BatchMode=yes", "ClearAllForwardings=yes", "RemoteCommand=none"} {
		if !slices.Contains(got, option) {
			t.Errorf("missing %s: %q", option, got)
		}
	}
	if index := slices.Index(got, "-S"); index < 0 || got[index+1] != "/tmp/mssh-1/ssh" {
		t.Errorf("not pointed at the socket: %q", got)
	}
	if tail := got[len(got)-4:]; !slices.Equal(tail, []string{"-T", "--", "prod-web-1", "df -kP"}) {
		t.Errorf("does not end with the alias and the command: %q", got)
	}
}

func TestSSHConfigWithoutASocketRunsNothing(t *testing.T) {
	session := &sshConfigSession{alias: "prod-web-1"}
	if _, _, err := session.Run(context.Background(), "true", nil); !errors.Is(err, ErrNoCommands) {
		t.Errorf("Run: %v, want ErrNoCommands", err)
	}
	if _, err := session.Stream(context.Background(), "true"); !errors.Is(err, ErrNoCommands) {
		t.Errorf("Stream: %v, want ErrNoCommands", err)
	}
}

func TestSystemSSHRunsCommandsOverTheSameLogin(t *testing.T) {
	server := newFileServer(t)
	useSystemSSH(t, server)
	session, _ := dialSystemSSH(t)

	stdout, _, err := session.Run(context.Background(), "echo hello", nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if string(stdout) != "hello\n" {
		t.Errorf("stdout %q", stdout)
	}

	stdout, _, err = session.Run(context.Background(), "cat", strings.NewReader("from mssh"))
	if err != nil {
		t.Fatalf("Run cat: %v", err)
	}
	if string(stdout) != "from mssh" {
		t.Errorf("cat gave %q", stdout)
	}

	if logins := server.logins.Load(); logins != 1 {
		t.Errorf("the server saw %d logins, want 1", logins)
	}
}

func TestSystemSSHReportsTheExitStatus(t *testing.T) {
	server := newFileServer(t)
	useSystemSSH(t, server)
	session, _ := dialSystemSSH(t)

	_, _, err := session.Run(context.Background(), "fail", nil)
	var exitError *ExitError
	if !errors.As(err, &exitError) || exitError.Code != 3 {
		t.Fatalf("err = %v, want exit status 3", err)
	}
	if !strings.HasSuffix(err.Error(), ": boom") {
		t.Errorf("message %q", err.Error())
	}
}

func TestSystemSSHStopsTheCommandWhenTheContextEnds(t *testing.T) {
	server := newFileServer(t)
	useSystemSSH(t, server)
	session, _ := dialSystemSSH(t)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, _, err := session.Run(ctx, "hang", nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the deadline", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("took %v", elapsed)
	}

	deadline := time.Now().Add(3 * time.Second)
	for server.commands.hanging.Load() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the command is still running on the server")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestSystemSSHFailureIsNotAnExitStatus(t *testing.T) {
	server := newFileServer(t)
	useSystemSSH(t, server)
	session := &sshConfigSession{
		alias:       "no-such-host.invalid",
		controlPath: t.TempDir() + "/ssh",
		environment: pseudoTerminalEnvironment(),
	}

	_, _, err := session.Run(context.Background(), "echo hello", nil)
	var exitError *ExitError
	if err == nil || errors.As(err, &exitError) {
		t.Fatalf("err = %v, want ssh's own failure", err)
	}
	if !strings.HasPrefix(err.Error(), "ssh could not run the command") {
		t.Errorf("message %q", err.Error())
	}
}

func TestSystemSSHStreamsAndEndsWithItsContext(t *testing.T) {
	server := newFileServer(t)
	useSystemSSH(t, server)
	session, _ := dialSystemSSH(t)

	stream, err := session.Stream(context.Background(), "echo line")
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	buffer := make([]byte, 64)
	count, _ := stream.Read(buffer)
	if string(buffer[:count]) != "line\n" {
		t.Errorf("read %q", buffer[:count])
	}
	_ = stream.Close()

	ctx, cancel := context.WithCancel(context.Background())
	stream, err = session.Stream(ctx, "hang")
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	cancel()
	done := make(chan struct{})
	go func() {
		_, _ = stream.Read(buffer)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the stream kept going after its context ended")
	}
}

func TestSystemSSHRunsNothingOnceClosed(t *testing.T) {
	server := newFileServer(t)
	useSystemSSH(t, server)
	session, _ := dialSystemSSH(t)
	_ = session.Close()

	if _, _, err := session.Run(context.Background(), "echo late", nil); !errors.Is(err, errSessionClosed) {
		t.Errorf("Run after Close: %v, want errSessionClosed", err)
	}
}
