package auth

import (
	"testing"
	"time"
)

// RFC 6238 test vector (SHA1, secret "12345678901234567890").
func TestTOTPVector(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	code, err := hotp(secret, uint64(59/30), 8)
	if err != nil {
		t.Fatal(err)
	}
	if code != "94287082" {
		t.Fatalf("got %s", code)
	}
	at := time.Unix(1111111109, 0)
	c6, _ := TOTPCode(secret, at)
	if c6 != "081804" {
		t.Fatalf("got %s", c6)
	}
	if !VerifyTOTP(secret, c6, at.Add(25*time.Second)) {
		t.Fatal("drift window rejected valid code")
	}
	if VerifyTOTP(secret, c6, at.Add(5*time.Minute)) {
		t.Fatal("expired code accepted")
	}
}

func TestPasswordPolicyAndHash(t *testing.T) {
	if ValidatePassword("short") == nil {
		t.Fatal("short password accepted")
	}
	if ValidatePassword("alllowercaseletters") == nil {
		t.Fatal("weak password accepted")
	}
	p := "Str0ng-Passw0rd!"
	if err := ValidatePassword(p); err != nil {
		t.Fatal(err)
	}
	h, err := HashPassword(p)
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, p) || CheckPassword(h, p+"x") {
		t.Fatal("hash check failed")
	}
}

func TestRoleRank(t *testing.T) {
	if !HasRole("admin", "operator") || HasRole("viewer", "operator") || HasRole("bogus", "viewer") {
		t.Fatal("role ranking wrong")
	}
}
