package logs

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

var update = flag.Bool("update", false, "rewrite the .levels files from the current Classify")

func marked(line Line) string {
	units := utf16.Encode([]rune(line.Text))
	if line.MarkEnd > len(units) || line.MarkStart > line.MarkEnd {
		return fmt.Sprintf("<bad mark %d-%d>", line.MarkStart, line.MarkEnd)
	}
	return string(utf16.Decode(units[line.MarkStart:line.MarkEnd]))
}

func TestClassifyRealLogs(t *testing.T) {
	inputs, err := filepath.Glob(filepath.Join("testdata", "*.txt"))
	if err != nil || len(inputs) == 0 {
		t.Fatalf("no testdata: %v", err)
	}
	for _, input := range inputs {
		t.Run(filepath.Base(input), func(t *testing.T) {
			content, err := os.ReadFile(input)
			if err != nil {
				t.Fatal(err)
			}
			var got strings.Builder
			for _, raw := range strings.Split(strings.TrimRight(string(content), "\n"), "\n") {
				line := Classify(raw)
				shown := []rune(line.Text)
				if len(shown) > 70 {
					shown = append(shown[:70], '…')
				}
				fmt.Fprintf(&got, "%-4s %-8s| %s\n", line.Level, marked(line), string(shown))
			}

			golden := strings.TrimSuffix(input, ".txt") + ".levels"
			if *update {
				if err := os.WriteFile(golden, []byte(got.String()), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (run go test ./internal/logs -update)", err)
			}
			if got.String() != string(want) {
				t.Errorf("levels changed:\n%s\nwant:\n%s", got.String(), want)
			}
		})
	}
}

func TestClassifyMarks(t *testing.T) {
	cases := []struct {
		raw   string
		level Level
		mark  string
	}{
		{`10.0.0.1 - - [29/Nov/2026:13:31:49 +0000] "GET /api HTTP/1.1" 502 559 "-" "curl/8.7.1"`, LevelError, "502"},
		{`10.0.0.1 - - [29/Nov/2026:13:31:49 +0000] "GET /x HTTP/2.0" 404 0 "-" "curl/8.7.1"`, LevelWarn, "404"},
		{`10.0.0.1 - - [29/Nov/2026:13:31:49 +0000] "GET /ERROR HTTP/1.1" 200 0 "-" "-"`, LevelError, "ERROR"},
		{`2026/11/29 13:33:12 [crit] 22#22: *3 SSL_do_handshake() failed`, LevelError, "crit"},
		{`2026/11/29 13:33:12 [warn] 1#1: conflicting server name`, LevelWarn, "warn"},
		{`2026/11/29 13:33:12 [notice] 1#1: start worker process 20`, LevelInfo, ""},
		{`Completed 503 Service Unavailable in 2ms`, LevelError, "503"},
		{`level="warning" msg="Health check failed"`, LevelWarn, "warning"},
		{`{"level": "Fatal","msg":"boom"}`, LevelError, "Fatal"},
		{`WARNING: and also ERROR: in one line`, LevelError, "ERROR"},
		{`ERRORS were zero, no ERRORED jobs, MYERROR`, LevelInfo, ""},
		{`0 errors, 2 warnings, error rate fine`, LevelInfo, ""},
		{`Completed 200 OK in 5ms`, LevelInfo, ""},
		{`📦 deploy 🚀 tên máy — ERROR here`, LevelError, "ERROR"},
	}
	for _, testCase := range cases {
		line := Classify(testCase.raw)
		if line.Level != testCase.level || marked(line) != testCase.mark {
			t.Errorf("Classify(%q) = %s %q, want %s %q", testCase.raw, line.Level, marked(line), testCase.level, testCase.mark)
		}
	}
}

func TestClassifyCleansTheLine(t *testing.T) {
	cases := map[string]string{
		"plain\r\n":                                 "plain",
		"\x1b[1m\x1b[31mERROR\x1b[0m done":          "ERROR done",
		"\x1b]0;window title\x07after":              "after",
		"bad \xff\xfe bytes":                        "bad � bytes",
		"tab\tstays":                                "tab\tstays",
		"\x1b[38;5;196mred\x1b[m and \x1b[?25lnone": "red and none",
	}
	for raw, want := range cases {
		if got := Classify(raw).Text; got != want {
			t.Errorf("Classify(%q).Text = %q, want %q", raw, got, want)
		}
	}
}

func TestClassifyCutsLongLines(t *testing.T) {
	ascii := Classify(strings.Repeat("a", MaxLineBytes+500))
	if ascii.Text != strings.Repeat("a", MaxLineBytes)+"…" {
		t.Errorf("ascii line cut to %d bytes", len(ascii.Text))
	}

	wide := Classify("ERROR " + strings.Repeat("é", MaxLineBytes))
	if !strings.HasSuffix(wide.Text, "é…") || len(wide.Text) > MaxLineBytes+len("…") {
		t.Errorf("a two-byte character was split: ends %q, %d bytes", wide.Text[len(wide.Text)-6:], len(wide.Text))
	}
	if wide.Level != LevelError || marked(wide) != "ERROR" {
		t.Errorf("long line lost its level: %s %q", wide.Level, marked(wide))
	}

	if line := Classify(strings.Repeat("a", MaxLineBytes)); strings.HasSuffix(line.Text, "…") {
		t.Error("a line of exactly the limit was cut")
	}
}

func BenchmarkClassify(b *testing.B) {
	content, err := os.ReadFile(filepath.Join("testdata", "docker-nginx.txt"))
	if err != nil {
		b.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(content), "\n"), "\n")
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; b.Loop(); index++ {
		Classify(lines[index%len(lines)])
	}
}

func FuzzClassify(f *testing.F) {
	for _, seed := range []string{
		`"GET / HTTP/1.1" 502 1`, `Completed 404 `, `level="warn"`, `{"severity": "ERROR"}`,
		"[error]", "\x1b[31mERROR\x1b[0m", "ERROR 📦", "\xff", `"level":`, "level=",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		line := Classify(raw)
		if !utf8.ValidString(line.Text) {
			t.Fatalf("invalid UTF-8 in %q", line.Text)
		}
		if len(line.Text) > MaxLineBytes+len("…") {
			t.Fatalf("line of %d bytes", len(line.Text))
		}
		units := len(utf16.Encode([]rune(line.Text)))
		if line.MarkStart < 0 || line.MarkStart > line.MarkEnd || line.MarkEnd > units {
			t.Fatalf("mark %d-%d outside %d units of %q", line.MarkStart, line.MarkEnd, units, line.Text)
		}
		if (line.Level == LevelInfo) != (line.MarkEnd == 0) {
			t.Fatalf("level %s with mark %d-%d", line.Level, line.MarkStart, line.MarkEnd)
		}
	})
}
