package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret returns a 160-bit base32 secret (RFC 6238).
func GenerateTOTPSecret() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return b32.EncodeToString(b)
}

func hotp(secret string, counter uint64, digits int) (string, error) {
	key, err := b32.DecodeString(strings.ToUpper(strings.TrimRight(strings.TrimSpace(secret), "=")))
	if err != nil {
		return "", err
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, v%mod), nil
}

func TOTPCode(secret string, t time.Time) (string, error) {
	return hotp(secret, uint64(t.Unix()/30), 6)
}

// VerifyTOTP accepts the current step and one step of clock drift either side.
func VerifyTOTP(secret, code string, t time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return false
	}
	c := t.Unix() / 30
	for d := int64(-1); d <= 1; d++ {
		exp, err := hotp(secret, uint64(c+d), 6)
		if err == nil && subtle.ConstantTimeCompare([]byte(exp), []byte(code)) == 1 {
			return true
		}
	}
	return false
}

// TOTPURI builds the authenticator-app link; issuer is the system display name.
func TOTPURI(secret, user, issuer string) string {
	esc := func(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&digits=6&period=30", esc(issuer),
		esc(user), secret, esc(issuer))
}
