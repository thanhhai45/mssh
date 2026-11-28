package remote

import (
	"os/exec"
	"testing"
)

func TestQuote(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", "''"},
		{"/var/log/nginx/access.log", "/var/log/nginx/access.log"},
		{"deploy@10.0.4.12:2222", "deploy@10.0.4.12:2222"},
		{"my file", "'my file'"},
		{"x; rm -rf ~", "'x; rm -rf ~'"},
		{"it's", `'it'\''s'`},
		{"$(reboot)", "'$(reboot)'"},
		{"`id`", "'`id`'"},
		{"a\nb", "'a\nb'"},
		{"tên", "'tên'"},
	}
	for _, tc := range cases {
		if got := Quote(tc.in); got != tc.want {
			t.Errorf("Quote(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestQuoteSurvivesARealShell(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh on this machine")
	}
	for _, argument := range []string{"", "plain", "my file", "x; rm -rf ~", "it's", "$(reboot)", "'''", "a\nb", `\`, "tên"} {
		output, err := exec.Command("sh", "-c", "printf %s "+Quote(argument)).Output()
		if err != nil {
			t.Fatalf("sh with %q: %v", argument, err)
		}
		if string(output) != argument {
			t.Errorf("sh read %q back as %q", argument, output)
		}
	}
}

func TestWithSudo(t *testing.T) {
	got := WithSudo("cat /etc/shadow | head -1")
	want := "sudo -n sh -c 'cat /etc/shadow | head -1'"
	if got != want {
		t.Errorf("WithSudo = %q, want %q", got, want)
	}
}

func TestIsSudoPasswordRequired(t *testing.T) {
	cases := []struct {
		stderr string
		want   bool
	}{
		{"sudo: a password is required\n", true},
		{"sudo: a terminal is required to read the password; either use the -S option to read from standard input or configure an askpass helper\n", true},
		{"Sudo: A Password Is Required", true},
		{"cat: /etc/shadow: Permission denied\n", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsSudoPasswordRequired([]byte(tc.stderr)); got != tc.want {
			t.Errorf("IsSudoPasswordRequired(%q) = %v, want %v", tc.stderr, got, tc.want)
		}
	}
}

func TestSections(t *testing.T) {
	output := []byte("Welcome back\r\nLinux\n@@os\nNAME=Ubuntu\n\n@@runtime ruby\n/usr/bin/ruby\nruby 3.2.3\n@@empty\n")

	system, sections := Sections(output)
	if system != "Linux" {
		t.Errorf("system %q, want the last line before the first marker", system)
	}
	if got := sections["os"]; len(got) != 1 || got[0] != "NAME=Ubuntu" {
		t.Errorf("os %q", got)
	}
	if got := sections["runtime ruby"]; len(got) != 2 || got[1] != "ruby 3.2.3" {
		t.Errorf("runtime ruby %q", got)
	}
	if got, found := sections["empty"]; found || got != nil {
		t.Errorf("empty section %q, found %v", got, found)
	}
	if system, sections := Sections(nil); system != "" || len(sections) != 0 {
		t.Errorf("nothing gave %q, %v", system, sections)
	}
}
