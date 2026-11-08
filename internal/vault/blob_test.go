package vault

import (
	"bytes"
	"errors"
	"testing"
)

func mustKey(t *testing.T) []byte {
	t.Helper()
	key, err := randomKey()
	if err != nil {
		t.Fatalf("randomKey: %v", err)
	}
	return key
}

func TestSealThenOpenGivesBackThePlaintext(t *testing.T) {
	key := mustKey(t)
	where := []byte("connection_secrets|c1|password")

	blob, err := sealWithKey(key, []byte("hunter2"), where)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if bytes.Contains(blob, []byte("hunter2")) {
		t.Fatal("the plaintext is visible inside the blob")
	}

	plaintext, err := openWithKey(key, blob, where)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if string(plaintext) != "hunter2" {
		t.Errorf("opened %q, want hunter2", plaintext)
	}
}

func TestSealingTwiceGivesDifferentBlobs(t *testing.T) {
	key := mustKey(t)
	first, _ := sealWithKey(key, []byte("same"), nil)
	second, _ := sealWithKey(key, []byte("same"), nil)
	if bytes.Equal(first, second) {
		t.Error("two seals of the same plaintext are identical: the nonce is not random")
	}
}

func TestOpenRefuses(t *testing.T) {
	key := mustKey(t)
	where := []byte("connection_secrets|c1|password")
	blob, err := sealWithKey(key, []byte("hunter2"), where)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}

	flipped := func(index int) []byte {
		changed := bytes.Clone(blob)
		changed[index] ^= 0x01
		return changed
	}

	cases := []struct {
		name       string
		key        []byte
		blob       []byte
		associated []byte
	}{
		{"another key", mustKey(t), blob, where},
		{"another row", key, blob, []byte("connection_secrets|c2|password")},
		{"a changed header", key, flipped(0), where},
		{"a changed nonce", key, flipped(headerSize), where},
		{"a changed ciphertext", key, flipped(headerSize + nonceSize), where},
		{"a changed tag", key, flipped(len(blob) - 1), where},
		{"a truncated blob", key, blob[:minimumSealedLength-1], where},
		{"nothing at all", key, nil, where},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			plaintext, err := openWithKey(testCase.key, testCase.blob, testCase.associated)
			if !errors.Is(err, ErrCorrupt) {
				t.Errorf("err = %v, want ErrCorrupt", err)
			}
			if plaintext != nil {
				t.Errorf("returned %q alongside the error", plaintext)
			}
		})
	}
}

func TestAKeyOfTheWrongSizeIsAnError(t *testing.T) {
	if _, err := sealWithKey(make([]byte, 16), []byte("x"), nil); err == nil {
		t.Error("sealed with a 16-byte key")
	}
}
