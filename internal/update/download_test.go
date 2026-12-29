package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func fileOf(content []byte) File {
	sum := sha256.Sum256(content)
	return File{Name: "mssh.zip", Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:])}
}

func sumOf(content string) string {
	return fileOf([]byte(content)).SHA256
}

func serve(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func wantEmpty(t *testing.T, directory string) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("left behind: %v", entries)
	}
}

func TestDownload(t *testing.T) {
	content := bytes.Repeat([]byte("mssh"), 50_000)
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != "mssh" {
			t.Errorf("User-Agent = %q", r.UserAgent())
		}
		_, _ = w.Write(content)
	})
	var last int64
	path, err := download(t.Context(), server.Client(), server.URL, fileOf(content), t.TempDir(), func(done int64) { last = done })
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, content) {
		t.Errorf("content differs (%v)", err)
	}
	if last != int64(len(content)) {
		t.Errorf("last progress = %d, want %d", last, len(content))
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v (%v)", info.Mode(), err)
	}
}

func TestDownloadRejects(t *testing.T) {
	content := []byte("the real file")
	longer := fileOf(content)
	longer.Size++
	shorter := fileOf(content)
	shorter.Size--
	for name, tc := range map[string]struct {
		file   File
		body   string
		status int
	}{
		"other content": {fileOf(content), "the fake file", 200},
		"too short":     {longer, string(content), 200},
		"too long":      {shorter, string(content), 200},
		"not found":     {fileOf(content), string(content), 404},
	} {
		server := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		})
		directory := t.TempDir()
		if _, err := download(t.Context(), server.Client(), server.URL, tc.file, directory, func(int64) {}); err == nil {
			t.Errorf("%s: accepted", name)
		}
		wantEmpty(t, directory)
	}
}

func hang(content []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(content[:len(content)/2])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
}

func TestDownloadCancelled(t *testing.T) {
	content := bytes.Repeat([]byte("x"), 100_000)
	server := serve(t, hang(content))
	ctx, cancel := context.WithCancel(t.Context())
	directory := t.TempDir()
	_, err := download(ctx, server.Client(), server.URL, fileOf(content), directory, func(int64) { cancel() })
	if err == nil {
		t.Error("a cancelled download succeeded")
	}
	wantEmpty(t, directory)
}

func TestDownloadStalled(t *testing.T) {
	previous := stallLimit
	stallLimit = 100 * time.Millisecond
	t.Cleanup(func() { stallLimit = previous })
	content := bytes.Repeat([]byte("x"), 100_000)
	server := serve(t, hang(content))
	directory := t.TempDir()
	if _, err := download(t.Context(), server.Client(), server.URL, fileOf(content), directory, func(int64) {}); err == nil {
		t.Error("a stalled download succeeded")
	}
	wantEmpty(t, directory)
}

func TestDownloadReplacesLeftover(t *testing.T) {
	content := []byte("new")
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "mssh.zip"), []byte("an older, longer file"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(content) })
	path, err := download(t.Context(), server.Client(), server.URL, fileOf(content), directory, func(int64) {})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "new" {
		t.Errorf("content = %q", got)
	}
}

func TestFetchLimit(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("12345")) })
	if got, err := fetch(t.Context(), server.Client(), server.URL, 5); err != nil || string(got) != "12345" {
		t.Errorf("fetch = %q, %v", got, err)
	}
	if _, err := fetch(t.Context(), server.Client(), server.URL, 4); err == nil {
		t.Error("a body over the limit was accepted")
	}
}
