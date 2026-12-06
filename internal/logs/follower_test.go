package logs

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mssh/internal/store"
	"mssh/internal/transport"
)

type pipeStream struct {
	*io.PipeReader
	closed atomic.Bool
}

func (stream *pipeStream) Close() error {
	stream.closed.Store(true)
	return stream.PipeReader.Close()
}

type fakeRunner struct {
	mutex    sync.Mutex
	commands []string
	writers  []*io.PipeWriter
	streams  []*pipeStream
	opened   chan struct{}
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{opened: make(chan struct{}, 16)}
}

func (runner *fakeRunner) Run(context.Context, string, io.Reader) ([]byte, []byte, error) {
	return nil, nil, errors.New("not used")
}

func (runner *fakeRunner) Stream(ctx context.Context, command string) (io.ReadCloser, error) {
	reader, writer := io.Pipe()
	stream := &pipeStream{PipeReader: reader}
	runner.mutex.Lock()
	runner.commands = append(runner.commands, command)
	runner.writers = append(runner.writers, writer)
	runner.streams = append(runner.streams, stream)
	runner.mutex.Unlock()
	go func() {
		<-ctx.Done()
		_ = stream.Close()
	}()
	runner.opened <- struct{}{}
	return stream, nil
}

func (runner *fakeRunner) waitOpened(t *testing.T) {
	t.Helper()
	select {
	case <-runner.opened:
	case <-time.After(3 * time.Second):
		t.Fatal("no stream opened")
	}
}

func (runner *fakeRunner) writer(index int) *io.PipeWriter {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()
	return runner.writers[index]
}

func (runner *fakeRunner) stream(index int) *pipeStream {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()
	return runner.streams[index]
}

type updates struct {
	mutex sync.Mutex
	list  []Update
}

func (published *updates) publish(update Update) {
	published.mutex.Lock()
	defer published.mutex.Unlock()
	published.list = append(published.list, update)
}

func (published *updates) all() []Update {
	published.mutex.Lock()
	defer published.mutex.Unlock()
	return append([]Update(nil), published.list...)
}

func (published *updates) lines() []Line {
	var lines []Line
	for _, update := range published.all() {
		lines = append(lines, update.Lines...)
	}
	return lines
}

func (published *updates) last() Update {
	all := published.all()
	if len(all) == 0 {
		return Update{}
	}
	return all[len(all)-1]
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func newTestFollower(t *testing.T, runnerFor RunnerFor) (*Follower, *updates) {
	t.Helper()
	published := &updates{}
	follower := NewFollower(runnerFor, published.publish)
	follower.interval = 5 * time.Millisecond
	t.Cleanup(follower.StopAll)
	return follower, published
}

func always(runner transport.CommandRunner) RunnerFor {
	return func(string) (transport.CommandRunner, error) { return runner, nil }
}

var accessLog = store.LogSource{ID: "access", Kind: store.LogSourceFile, Target: "/var/log/nginx/access.log", Highlight: true}

func TestFollowerSendsClassifiedLinesInOrder(t *testing.T) {
	runner := newFakeRunner()
	follower, published := newTestFollower(t, always(runner))
	follower.Follow("machine", accessLog)
	runner.waitOpened(t)

	if want := `sh -c 'exec tail -n 500 -F /var/log/nginx/access.log 2>&1'`; runner.commands[0] != want {
		t.Errorf("command %q, want %q", runner.commands[0], want)
	}
	waitFor(t, "the first update", func() bool { return len(published.all()) > 0 })
	if first := published.all()[0]; first.State != StateStarting && first.State != StateLive {
		t.Errorf("first update %+v", first)
	}

	_, _ = io.WriteString(runner.writer(0), "GET / 200\n2026 [error] boom\r\nWARN slow\n")
	waitFor(t, "three lines", func() bool { return len(published.lines()) == 3 })

	lines := published.lines()
	want := []Line{
		{Text: "GET / 200", Level: LevelInfo},
		{Text: "2026 [error] boom", Level: LevelError, MarkStart: 6, MarkEnd: 11},
		{Text: "WARN slow", Level: LevelWarn, MarkStart: 0, MarkEnd: 4},
	}
	for index := range want {
		if lines[index] != want[index] {
			t.Errorf("line %d = %+v, want %+v", index, lines[index], want[index])
		}
	}
	last := published.last()
	if last.State != StateLive || last.SourceID != "access" || last.ConnectionID != "machine" {
		t.Errorf("last update %+v", last)
	}
	if last.Errors != 1 || last.Warnings != 1 {
		t.Errorf("counted %d errors and %d warnings, want 1 and 1", last.Errors, last.Warnings)
	}
	var next int64
	for _, update := range published.all() {
		if update.Lines == nil {
			t.Fatal("an update has nil lines")
		}
		if len(update.Lines) > 0 && update.First != next {
			t.Errorf("batch starts at %d, want %d", update.First, next)
		}
		next = update.First + int64(len(update.Lines))
	}
}

func TestFollowerSendsNothingWhileQuiet(t *testing.T) {
	runner := newFakeRunner()
	follower, published := newTestFollower(t, always(runner))
	follower.Follow("machine", accessLog)
	runner.waitOpened(t)
	waitFor(t, "the live update", func() bool { return published.last().State == StateLive })

	before := len(published.all())
	time.Sleep(60 * time.Millisecond)
	if after := len(published.all()); after != before {
		t.Errorf("%d updates while no line came", after-before)
	}
}

func TestSnapshotKeepsTheLastThousandLines(t *testing.T) {
	runner := newFakeRunner()
	follower, _ := newTestFollower(t, always(runner))
	follower.Follow("machine", accessLog)
	runner.waitOpened(t)

	total := ringSize + 234
	go func() {
		for index := range total {
			_, _ = fmt.Fprintf(runner.writer(0), "line %d\n", index)
			if index%200 == 0 {
				time.Sleep(10 * time.Millisecond)
			}
		}
	}()
	waitFor(t, "every line in the ring", func() bool {
		snapshot, _ := follower.Snapshot("machine")
		return snapshot.First+int64(len(snapshot.Lines)) == int64(total)
	})

	snapshot, found := follower.Snapshot("machine")
	if !found || len(snapshot.Lines) != ringSize {
		t.Fatalf("snapshot holds %d lines, want %d", len(snapshot.Lines), ringSize)
	}
	if snapshot.First != int64(total-ringSize) {
		t.Errorf("first %d, want %d", snapshot.First, total-ringSize)
	}
	for index, line := range snapshot.Lines {
		if want := fmt.Sprintf("line %d", total-ringSize+index); line.Text != want {
			t.Fatalf("line %d = %q, want %q", index, line.Text, want)
		}
	}
	follower.mutex.Lock()
	capacity := cap(follower.machines["machine"].ring)
	follower.mutex.Unlock()
	if capacity != ringSize {
		t.Errorf("the ring holds room for %d lines, want %d", capacity, ringSize)
	}
}

func TestAFloodKeepsTheNewestLines(t *testing.T) {
	follower := NewFollower(nil, nil)
	var published updates
	follower.publish = published.publish
	current := &following{source: accessLog, state: StateLive, windowStart: time.Now()}
	follower.machines["machine"] = current

	total := 2*batchLimit + 300
	for index := range total {
		follower.add(current, Classify(fmt.Sprintf("line %d", index)))
	}
	follower.flush("machine", current)

	update := published.last()
	if len(update.Lines) != batchLimit {
		t.Fatalf("batch of %d lines, want %d", len(update.Lines), batchLimit)
	}
	if update.Dropped != total-batchLimit {
		t.Errorf("dropped %d, want %d", update.Dropped, total-batchLimit)
	}
	if last := update.Lines[batchLimit-1].Text; last != fmt.Sprintf("line %d", total-1) {
		t.Errorf("the batch ends with %q, want the newest line", last)
	}
	if update.First != 0 {
		t.Errorf("first %d, want 0: dropped lines take no number", update.First)
	}

	follower.add(current, Classify("after"))
	follower.flush("machine", current)
	if next := published.last(); next.First != batchLimit || next.Dropped != 0 {
		t.Errorf("next batch first %d dropped %d, want %d and 0", next.First, next.Dropped, batchLimit)
	}
}

func TestFollowerCountsLinesPerSecond(t *testing.T) {
	follower := NewFollower(nil, nil)
	var published updates
	follower.publish = published.publish
	clock := time.Unix(1_000, 0)
	follower.now = func() time.Time { return clock }
	current := &following{source: accessLog, state: StateLive, windowStart: clock}
	follower.machines["machine"] = current

	for range 300 {
		follower.add(current, Classify("x"))
	}
	clock = clock.Add(2 * time.Second)
	follower.flush("machine", current)
	if rate := published.last().PerSecond; rate != 150 {
		t.Errorf("rate %v, want 150", rate)
	}

	clock = clock.Add(time.Second)
	follower.flush("machine", current)
	if update := published.last(); update.PerSecond != 0 || len(update.Lines) != 0 {
		t.Errorf("after a quiet second: %+v, want an update with rate 0", update)
	}
}

func TestReadLineCutsLongLines(t *testing.T) {
	long := strings.Repeat("é", 6000)
	reader := bufio.NewReaderSize(strings.NewReader(long+"\nnext\n"), 16)

	text, err := readLine(reader)
	if err != nil {
		t.Fatal(err)
	}
	if len(text) > MaxLineBytes+4 {
		t.Errorf("kept %d bytes of a long line", len(text))
	}
	line := Classify(text)
	if !strings.HasSuffix(line.Text, "é…") {
		t.Errorf("the long line ends %q", line.Text[len(line.Text)-8:])
	}
	if text, err := readLine(reader); text != "next" || err != nil {
		t.Errorf("the line after = %q, %v", text, err)
	}
	if _, err := readLine(reader); err != io.EOF {
		t.Errorf("end = %v, want EOF", err)
	}
}

func TestFollowerReportsTheEnd(t *testing.T) {
	runner := newFakeRunner()
	follower, published := newTestFollower(t, always(runner))
	follower.Follow("machine", store.LogSource{ID: "web", Kind: store.LogSourceDocker, Target: "web"})
	runner.waitOpened(t)

	_, _ = io.WriteString(runner.writer(0), "Error response from daemon: No such container: web\nno newline")
	_ = runner.writer(0).Close()
	waitFor(t, "the ended update", func() bool { return published.last().State == StateEnded })

	lines := published.lines()
	if len(lines) != 2 || lines[1].Text != "no newline" {
		t.Errorf("lines %+v, want both, including the one without a newline", lines)
	}
	if message := published.last().Message; message != messages[StateEnded] {
		t.Errorf("message %q", message)
	}
	snapshot, found := follower.Snapshot("machine")
	if !found || snapshot.State != StateEnded || len(snapshot.Lines) != 2 {
		t.Errorf("snapshot after the end %+v", snapshot)
	}
}

func TestFollowerNoticesSudoWantsAPassword(t *testing.T) {
	runner := newFakeRunner()
	follower, published := newTestFollower(t, always(runner))
	follower.Follow("machine", store.LogSource{ID: "auth", Kind: store.LogSourceFile, Target: "/var/log/auth.log", UseSudo: true})
	runner.waitOpened(t)

	_, _ = io.WriteString(runner.writer(0), "sudo: a password is required\n")
	waitFor(t, "the needs-password update", func() bool { return published.last().State == StateNeedsPassword })

	if lines := published.lines(); len(lines) != 0 {
		t.Errorf("sudo's message became a log line: %+v", lines)
	}
	if message := published.last().Message; !strings.Contains(message, "usermod -aG adm") {
		t.Errorf("message %q does not say how to read without sudo", message)
	}
	waitFor(t, "the stream to close", func() bool { return runner.stream(0).closed.Load() })
}

func TestFollowerWithoutCommandsOrSession(t *testing.T) {
	follower, published := newTestFollower(t, func(connectionID string) (transport.CommandRunner, error) {
		if connectionID == "ssm" {
			return nil, transport.ErrNoCommands
		}
		return nil, errors.New("connection gone has no open session")
	})

	follower.Follow("ssm", accessLog)
	follower.Follow("gone", accessLog)
	waitFor(t, "both final states", func() bool {
		states := map[string]Update{}
		for _, update := range published.all() {
			states[update.ConnectionID] = update
		}
		return states["ssm"].State == StateNoCommands && states["gone"].State == StateFailed
	})
	for _, update := range published.all() {
		if update.ConnectionID == "ssm" && update.State == StateNoCommands && !strings.Contains(update.Message, "SSM-SSH") {
			t.Errorf("message %q", update.Message)
		}
		if update.ConnectionID == "gone" && update.State == StateFailed && !strings.Contains(update.Message, "no open session") {
			t.Errorf("message %q", update.Message)
		}
	}
}

func TestFollowingTheSameSourceAgainKeepsTheStream(t *testing.T) {
	runner := newFakeRunner()
	follower, _ := newTestFollower(t, always(runner))
	follower.Follow("machine", accessLog)
	runner.waitOpened(t)
	follower.Follow("machine", accessLog)

	time.Sleep(30 * time.Millisecond)
	runner.mutex.Lock()
	opened := len(runner.commands)
	runner.mutex.Unlock()
	if opened != 1 {
		t.Errorf("%d streams for one source, want 1", opened)
	}
}

func TestSourceOfSaysWhatIsFollowed(t *testing.T) {
	runner := newFakeRunner()
	follower, _ := newTestFollower(t, always(runner))
	if _, found := follower.SourceOf("machine"); found {
		t.Fatal("a source before Follow")
	}
	follower.Follow("machine", accessLog)
	runner.waitOpened(t)
	if source, found := follower.SourceOf("machine"); !found || source != accessLog {
		t.Errorf("SourceOf = %+v, %v", source, found)
	}
	follower.Stop("machine")
	if _, found := follower.SourceOf("machine"); found {
		t.Error("a source after Stop")
	}
}

func TestFollowingAnotherSourceReplacesTheStream(t *testing.T) {
	runner := newFakeRunner()
	follower, published := newTestFollower(t, always(runner))
	follower.Follow("machine", accessLog)
	runner.waitOpened(t)

	other := store.LogSource{ID: "nginx", Kind: store.LogSourceSystemd, Target: "nginx"}
	follower.Follow("machine", other)
	runner.waitOpened(t)
	waitFor(t, "the first stream to close", func() bool { return runner.stream(0).closed.Load() })

	_, _ = io.WriteString(runner.writer(1), "from nginx\n")
	waitFor(t, "a line from the new source", func() bool { return len(published.lines()) == 1 })
	time.Sleep(20 * time.Millisecond)
	for _, update := range published.all() {
		if update.SourceID == "access" && update.State == StateEnded {
			t.Error("the replaced stream reported an end")
		}
	}
	if snapshot, _ := follower.Snapshot("machine"); snapshot.SourceID != "nginx" || len(snapshot.Lines) != 1 {
		t.Errorf("snapshot %+v", snapshot)
	}
}

func TestFollowingAgainAfterTheEndStartsOver(t *testing.T) {
	runner := newFakeRunner()
	follower, published := newTestFollower(t, always(runner))
	follower.Follow("machine", accessLog)
	runner.waitOpened(t)
	_, _ = io.WriteString(runner.writer(0), "one\ntwo\n")
	waitFor(t, "two lines", func() bool { return len(published.lines()) == 2 })
	_ = runner.writer(0).Close()
	waitFor(t, "the end", func() bool { return published.last().State == StateEnded })
	firstRun := published.last().Run

	follower.Follow("machine", accessLog)
	runner.waitOpened(t)
	waitFor(t, "live again", func() bool { return published.last().State == StateLive })
	_, _ = io.WriteString(runner.writer(1), "three\n")
	waitFor(t, "the new line", func() bool { return len(published.lines()) == 3 })

	again := published.last()
	if again.Run == firstRun || again.First != 0 {
		t.Errorf("second follow: run %d first %d; want a new run starting at 0 (first run %d)", again.Run, again.First, firstRun)
	}
	if snapshot, _ := follower.Snapshot("machine"); snapshot.Run != again.Run || len(snapshot.Lines) != 1 {
		t.Errorf("snapshot %+v", snapshot)
	}
}

func TestStopEndsTheStreamQuietly(t *testing.T) {
	runner := newFakeRunner()
	follower, published := newTestFollower(t, always(runner))
	follower.Follow("machine", accessLog)
	runner.waitOpened(t)
	waitFor(t, "the live update", func() bool { return published.last().State == StateLive })

	before := len(published.all())
	follower.Stop("machine")
	waitFor(t, "the stream to close", func() bool { return runner.stream(0).closed.Load() })
	time.Sleep(20 * time.Millisecond)
	if after := len(published.all()); after != before {
		t.Errorf("%d updates after Stop", after-before)
	}
	if _, found := follower.Snapshot("machine"); found {
		t.Error("snapshot kept after Stop")
	}
}

func TestClearEmptiesTheRingAndCounts(t *testing.T) {
	runner := newFakeRunner()
	follower, published := newTestFollower(t, always(runner))
	follower.Follow("machine", accessLog)
	runner.waitOpened(t)
	_, _ = io.WriteString(runner.writer(0), "ERROR one\nWARN two\n")
	waitFor(t, "two lines", func() bool { return len(published.lines()) == 2 })

	follower.Clear("machine")
	snapshot, _ := follower.Snapshot("machine")
	if len(snapshot.Lines) != 0 || snapshot.Errors != 0 || snapshot.Warnings != 0 || snapshot.First != 2 {
		t.Errorf("after Clear %+v", snapshot)
	}

	_, _ = io.WriteString(runner.writer(0), "three\n")
	waitFor(t, "the line after Clear", func() bool { return len(published.lines()) == 3 })
	if update := published.last(); update.First != 2 || update.Errors != 0 {
		t.Errorf("update after Clear %+v", update)
	}
}

func TestStopAllEndsEveryStream(t *testing.T) {
	before := runtime.NumGoroutine()
	runner := newFakeRunner()
	published := &updates{}
	follower := NewFollower(always(runner), published.publish)
	follower.interval = time.Millisecond

	for index := range 3 {
		follower.Follow(fmt.Sprintf("machine%d", index), accessLog)
		runner.waitOpened(t)
	}

	stopped := make(chan struct{})
	go func() {
		follower.StopAll()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("StopAll did not return")
	}
	for index := range 3 {
		if !runner.stream(index).closed.Load() {
			t.Errorf("stream %d still open", index)
		}
	}

	count := len(published.all())
	follower.Follow("late", accessLog)
	waitFor(t, "goroutines to end", func() bool { return runtime.NumGoroutine() <= before })
	if after := len(published.all()); after != count {
		t.Errorf("updates after StopAll")
	}
}

func realLines(b *testing.B) []string {
	b.Helper()
	var lines []string
	for _, name := range []string{"docker-nginx.txt", "rails-production.txt", "docker-postgres.txt"} {
		content, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			b.Fatal(err)
		}
		lines = append(lines, strings.Split(strings.TrimRight(string(content), "\n"), "\n")...)
	}
	return lines
}

func BenchmarkFollowerBatch(b *testing.B) {
	lines := realLines(b)
	follower := NewFollower(nil, func(Update) {})
	current := &following{source: accessLog, state: StateLive, windowStart: time.Now()}
	follower.machines["machine"] = current
	b.ReportAllocs()
	index := 0
	for b.Loop() {
		for range 150 {
			follower.add(current, Classify(lines[index%len(lines)]))
			index++
		}
		follower.flush("machine", current)
	}
}

func BenchmarkRingMemory(b *testing.B) {
	lines := realLines(b)
	for b.Loop() {
		runtime.GC()
		var before runtime.MemStats
		runtime.ReadMemStats(&before)

		follower := NewFollower(nil, func(Update) {})
		current := &following{source: accessLog, state: StateLive, windowStart: time.Now()}
		follower.machines["machine"] = current
		for index := range ringSize {
			follower.add(current, Classify(strings.Clone(lines[index%len(lines)])))
			if index%batchLimit == batchLimit-1 {
				follower.flush("machine", current)
			}
		}
		follower.flush("machine", current)

		runtime.GC()
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		b.ReportMetric(float64(after.HeapAlloc-before.HeapAlloc)/1024, "KiB-kept")
		runtime.KeepAlive(follower)
	}
}
