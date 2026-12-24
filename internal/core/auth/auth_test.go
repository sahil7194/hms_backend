package auth

import (
	"testing"
	"time"
)

func TestJWTRoundTrip(t *testing.T) {
	m := NewJWTManager("0123456789abcdef0123456789abcdef", "HMS", time.Minute)
	clinic := int64(7)
	token, exp, err := m.Issue(42, &clinic, []string{"patient.view"}, 0)
	if err != nil || time.Until(exp) <= 0 {
		t.Fatal(err)
	}
	c, err := m.Parse(token)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := c.UserID()
	if id != 42 || c.ClinicID == nil || *c.ClinicID != 7 || len(c.Perms) != 1 {
		t.Fatalf("claims %+v", c)
	}

	platform, _, _ := m.Issue(1, nil, nil, 0)
	if c, err := m.Parse(platform); err != nil || c.ClinicID != nil {
		t.Fatalf("platform token: %+v %v", c, err)
	}
}

func TestJWTRejects(t *testing.T) {
	m := NewJWTManager("0123456789abcdef0123456789abcdef", "HMS", time.Minute)
	token, _, _ := m.Issue(1, nil, nil, 0)

	other := NewJWTManager("ffffffffffffffffffffffffffffffff", "HMS", time.Minute)
	if _, err := other.Parse(token); err != ErrInvalidToken {
		t.Errorf("wrong secret: %v", err)
	}
	otherIssuer := NewJWTManager("0123456789abcdef0123456789abcdef", "BGV", time.Minute)
	if _, err := otherIssuer.Parse(token); err != ErrInvalidToken {
		t.Errorf("wrong issuer: %v", err)
	}
	m.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	if _, err := m.Parse(token); err != ErrTokenExpired {
		t.Errorf("expired: %v", err)
	}
	// alg "none"
	if _, err := m.Parse("eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJzdWIiOiIxIn0."); err != ErrInvalidToken {
		t.Errorf("alg none: %v", err)
	}
}

func TestPasswordAndOpaqueToken(t *testing.T) {
	h, err := HashPassword("test@123")
	if err != nil || !CheckPassword(h, "test@123") || CheckPassword(h, "test@124") {
		t.Fatal("password hash/check failed")
	}
	tok, hash, err := NewOpaqueToken()
	if err != nil || tok == "" || HashOpaqueToken(tok) != hash || tok == hash {
		t.Fatal("opaque token")
	}
}
