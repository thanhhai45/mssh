package vault

import (
	"bytes"
	"testing"
)

// fastKDF keeps tests quick. The algorithm is the same; only the cost differs.
var fastKDF = KDFParams{Algorithm: AlgorithmArgon2id, Time: 1, MemoryKiB: 64, Threads: 1}

func TestDeriveKeyIsDeterministicPerSalt(t *testing.T) {
	params, err := withFreshSalt(fastKDF)
	if err != nil {
		t.Fatal(err)
	}

	first, err := deriveKey([]byte("correct horse"), params)
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	again, _ := deriveKey([]byte("correct horse"), params)
	if !bytes.Equal(first, again) {
		t.Error("the same passphrase and salt gave two different keys")
	}
	if len(first) != keySize {
		t.Errorf("key is %d bytes, want %d", len(first), keySize)
	}

	otherSalt, _ := withFreshSalt(fastKDF)
	different, _ := deriveKey([]byte("correct horse"), otherSalt)
	if bytes.Equal(first, different) {
		t.Error("two salts gave the same key")
	}
}

func TestDeriveKeyRejectsBadParameters(t *testing.T) {
	good, _ := withFreshSalt(fastKDF)

	cases := map[string]func(KDFParams) KDFParams{
		"unknown algorithm": func(p KDFParams) KDFParams { p.Algorithm = "md5"; return p },
		"no derivation":     func(p KDFParams) KDFParams { p.Algorithm = AlgorithmNone; return p },
		"short salt":        func(p KDFParams) KDFParams { p.Salt = p.Salt[:4]; return p },
		"zero time":         func(p KDFParams) KDFParams { p.Time = 0; return p },
		"zero threads":      func(p KDFParams) KDFParams { p.Threads = 0; return p },
		"huge memory":       func(p KDFParams) KDFParams { p.MemoryKiB = 1 << 31; return p },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := deriveKey([]byte("x"), change(good)); err == nil {
				t.Error("accepted")
			}
		})
	}
}
