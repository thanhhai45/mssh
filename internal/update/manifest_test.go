package update

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const goodSum = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func newKey(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(public), private
}

func signed(private ed25519.PrivateKey, payload []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(private, payload)))
}

func goodManifest() Manifest {
	return Manifest{Version: "2.0.4", Files: map[string]File{
		"darwin-universal-app": {Name: "a.zip", Size: 3, SHA256: goodSum},
	}}
}

func encode(t *testing.T, manifest Manifest) []byte {
	t.Helper()
	payload, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestVerify(t *testing.T) {
	key, private := newKey(t)
	payload := encode(t, goodManifest())
	for _, ending := range []string{"", "\n"} {
		got, err := Verify(payload, append(signed(private, payload), ending...), key)
		if err != nil {
			t.Fatalf("ending %q: %v", ending, err)
		}
		if got.Version != "2.0.4" || got.Files["darwin-universal-app"].Size != 3 {
			t.Errorf("manifest = %+v", got)
		}
	}
}

func TestVerifyRejects(t *testing.T) {
	key, private := newKey(t)
	otherKey, _ := newKey(t)
	payload := encode(t, goodManifest())
	signature := signed(private, payload)
	changed := append([]byte(nil), payload...)
	changed[len(changed)/2] ^= 1

	cases := map[string]struct {
		payload, signature []byte
		key                string
	}{
		"changed byte":    {changed, signature, key},
		"another key":     {payload, signature, otherKey},
		"empty signature": {payload, nil, key},
		"not base64":      {payload, []byte("<html>"), key},
		"login page":      {[]byte("<html>"), signature, key},
		"no key":          {payload, signature, ""},
	}
	for name, tc := range cases {
		if _, err := Verify(tc.payload, tc.signature, tc.key); !errors.Is(err, ErrBadSignature) {
			t.Errorf("%s: err = %v, want ErrBadSignature", name, err)
		}
	}
}

func TestVerifyBadContent(t *testing.T) {
	key, private := newKey(t)
	file := func(change func(*File)) Manifest {
		manifest := goodManifest()
		entry := manifest.Files["darwin-universal-app"]
		change(&entry)
		manifest.Files["darwin-universal-app"] = entry
		return manifest
	}
	badVersion := goodManifest()
	badVersion.Version = "2.0"
	cases := map[string]Manifest{
		"parent":      file(func(f *File) { f.Name = "../x" }),
		"dots":        file(func(f *File) { f.Name = ".." }),
		"slash":       file(func(f *File) { f.Name = "a/b" }),
		"backslash":   file(func(f *File) { f.Name = `a\b` }),
		"no name":     file(func(f *File) { f.Name = "" }),
		"no size":     file(func(f *File) { f.Size = 0 }),
		"short sum":   file(func(f *File) { f.SHA256 = "abc" }),
		"sum not hex": file(func(f *File) { f.SHA256 = strings.Repeat("z", 64) }),
		"bad version": badVersion,
	}
	for name, manifest := range cases {
		payload := encode(t, manifest)
		if _, err := Verify(payload, signed(private, payload), key); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	payload := []byte("not json")
	if _, err := Verify(payload, signed(private, payload), key); err == nil {
		t.Error("signed non-JSON accepted")
	}
}

func TestFileURL(t *testing.T) {
	manifest := goodManifest()
	want := "https://github.com/thanhhai45/mssh/releases/download/v2.0.4/a.zip"
	if got := manifest.FileURL(manifest.Files["darwin-universal-app"]); got != want {
		t.Errorf("FileURL = %q, want %q", got, want)
	}
	want = "https://github.com/thanhhai45/mssh/releases/tag/v2.0.4"
	if got := NotesURL("2.0.4"); got != want {
		t.Errorf("NotesURL = %q, want %q", got, want)
	}
}
