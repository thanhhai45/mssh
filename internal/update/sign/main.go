package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"mssh/internal/update"
)

const usage = "usage: sign keygen | sign release <directory> <version>"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "sign:", err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	switch {
	case len(arguments) == 1 && arguments[0] == "keygen":
		secret, public, err := newKeyPair()
		if err != nil {
			return err
		}
		fmt.Printf("MSSH_UPDATE_KEY (secret): %s\npublicKey: %s\n", secret, public)
		return nil
	case len(arguments) == 3 && arguments[0] == "release":
		return release(arguments[1], arguments[2], os.Getenv("MSSH_UPDATE_KEY"), update.PublicKey())
	default:
		return errors.New(usage)
	}
}

func newKeyPair() (secret string, public string, err error) {
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(privateKey.Seed()), base64.StdEncoding.EncodeToString(publicKey), nil
}

func release(directory string, version string, secret string, public string) error {
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(secret))
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("MSSH_UPDATE_KEY is missing or is not a key made by keygen")
	}
	manifest, err := buildManifest(directory, version)
	if err != nil {
		return err
	}
	payload, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	signature := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.NewKeyFromSeed(seed), payload)))
	if _, err := update.Verify(payload, signature, public); err != nil {
		return fmt.Errorf("installed apps would refuse this manifest: %w", err)
	}
	if err := os.WriteFile(filepath.Join(directory, update.ManifestName), payload, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, update.SignatureName), signature, 0o644)
}

func buildManifest(directory string, version string) (update.Manifest, error) {
	names := map[string]string{
		"darwin-universal-app":    "mssh-v" + version + "-macos-universal.zip",
		"windows-amd64-installer": "mssh-v" + version + "-windows-amd64-installer.exe",
		"linux-amd64-appimage":    "mssh-" + version + "-x86_64.AppImage",
		"linux-amd64-deb":         "mssh_" + version + "_amd64.deb",
		"linux-arm64-deb":         "mssh_" + version + "_arm64.deb",
		"linux-amd64-rpm":         "mssh-" + version + "-1.x86_64.rpm",
		"linux-arm64-rpm":         "mssh-" + version + "-1.aarch64.rpm",
	}
	manifest := update.Manifest{Version: version, Files: make(map[string]update.File, len(names))}
	for key, name := range names {
		size, sum, err := measure(filepath.Join(directory, name))
		if err != nil {
			return update.Manifest{}, err
		}
		manifest.Files[key] = update.File{Name: name, Size: size, SHA256: sum}
	}
	return manifest, nil
}

func measure(path string) (int64, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return 0, "", err
	}
	return size, hex.EncodeToString(hash.Sum(nil)), nil
}
