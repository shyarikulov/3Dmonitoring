package secret

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	k := make([]byte, 32)
	rand.Read(k)
	b, err := New(base64.StdEncoding.EncodeToString(k))
	if err != nil {
		t.Fatal(err)
	}
	ct, err := b.Seal([]byte("community-secret"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ct, []byte("community-secret")) {
		t.Fatal("plaintext visible in ciphertext")
	}
	pt, err := b.Open(ct)
	if err != nil || string(pt) != "community-secret" {
		t.Fatalf("roundtrip failed: %v %q", err, pt)
	}
	ct[len(ct)-1] ^= 1
	if _, err := b.Open(ct); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
}

func TestBadKey(t *testing.T) {
	if _, err := New("short"); err == nil {
		t.Fatal("expected error")
	}
}
