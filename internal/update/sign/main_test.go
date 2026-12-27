package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mssh/internal/update"
)

var released = map[string]string{
	"darwin-universal-app":    "mssh-v2.0.4-macos-universal.zip",
	"windows-amd64-installer": "mssh-v2.0.4-windows-amd64-installer.exe",
	"linux-amd64-appimage":    "mssh-2.0.4-x86_64.AppImage",
	"linux-amd64-deb":         "mssh_2.0.4_amd64.deb",
	"linux-arm64-deb":         "mssh_2.0.4_arm64.deb",
	"linux-amd64-rpm":         "mssh-2.0.4-1.x86_64.rpm",
	"linux-arm64-rpm":         "mssh-2.0.4-1.aarch64.rpm",
}

func releaseDirectory(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	for _, name := range released {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("content of "+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func TestBuildManifest(t *testing.T) {
	manifest, err := buildManifest(releaseDirectory(t), "2.0.4")
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Version != "2.0.4" || len(manifest.Files) != len(released) {
		t.Fatalf("manifest = %+v", manifest)
	}
	for key, name := range released {
		content := "content of " + name
		sum := sha256.Sum256([]byte(content))
		want := update.File{Name: name, Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:])}
		if manifest.Files[key] != want {
			t.Errorf("%s = %+v, want %+v", key, manifest.Files[key], want)
		}
	}
}

func TestBuildManifestMissing(t *testing.T) {
	directory := releaseDirectory(t)
	name := released["linux-arm64-deb"]
	if err := os.Remove(filepath.Join(directory, name)); err != nil {
		t.Fatal(err)
	}
	if _, err := buildManifest(directory, "2.0.4"); err == nil || !strings.Contains(err.Error(), name) {
		t.Errorf("err = %v, want one naming %s", err, name)
	}
}

func TestRelease(t *testing.T) {
	directory := releaseDirectory(t)
	secret, public, err := newKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	if err := release(directory, "2.0.4", secret+"\n", public); err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(filepath.Join(directory, update.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	signature, err := os.ReadFile(filepath.Join(directory, update.SignatureName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := update.Verify(payload, signature, public); err != nil {
		t.Error(err)
	}
}

func TestReleaseRefuses(t *testing.T) {
	secret, _, err := newKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	other := base64.StdEncoding.EncodeToString(make([]byte, ed25519.PublicKeySize))
	for name, tc := range map[string]struct{ secret, public string }{
		"key of another app": {secret, other},
		"no public key":      {secret, ""},
		"no secret":          {"", other},
		"short secret":       {"YWJj", other},
	} {
		directory := releaseDirectory(t)
		if err := release(directory, "2.0.4", tc.secret, tc.public); err == nil {
			t.Errorf("%s: signed", name)
		}
		if _, err := os.Stat(filepath.Join(directory, update.ManifestName)); err == nil {
			t.Errorf("%s: left a manifest behind", name)
		}
	}
}
