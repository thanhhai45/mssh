package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	ManifestName  = "update.json"
	SignatureName = "update.json.sig"
)

var baseURL = "https://github.com/thanhhai45/mssh/releases"
var publicKey = ""

var ErrBadSignature = errors.New("update signature does not match")

type File struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	Version string          `json:"version"`
	Files   map[string]File `json:"files"`
}

func PublicKey() string {
	return publicKey
}

func Verify(payload []byte, signature []byte, key string) (Manifest, error) {
	public, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(public) != ed25519.PublicKeySize {
		return Manifest{}, ErrBadSignature
	}
	raw, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(signature)))
	if err != nil || !ed25519.Verify(public, payload, raw) {
		return Manifest{}, ErrBadSignature
	}

	var manifest Manifest
	if err := json.Unmarshal(payload, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("read update manifest: %w", err)
	}
	if _, err := parseVersion(manifest.Version); err != nil {
		return Manifest{}, err
	}
	for key, file := range manifest.Files {
		if err := file.check(); err != nil {
			return Manifest{}, fmt.Errorf("update file %s: %w", key, err)
		}
	}
	return manifest, nil
}

func (file File) check() error {
	if file.Name == "" || file.Name == "." || file.Name == ".." || strings.ContainsAny(file.Name, `/\`) {
		return fmt.Errorf("bad name %q", file.Name)
	}
	if file.Size <= 0 {
		return fmt.Errorf("bad size %d", file.Size)
	}
	if sum, err := hex.DecodeString(file.SHA256); err != nil || len(sum) != sha256.Size {
		return fmt.Errorf("bad sha256 %q", file.SHA256)
	}
	return nil
}

func (manifest Manifest) FileURL(file File) string {
	return baseURL + "/download/v" + manifest.Version + "/" + file.Name
}

func NotesURL(version string) string {
	return baseURL + "/tag/v" + version
}
