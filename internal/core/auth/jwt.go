// Package auth issues and checks access tokens and passwords, and carries the
// authenticated principal through the request context.
package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrTokenExpired = errors.New("token expired")
)

// Claims is the access token payload: { sub, clinic_id, perms }.
// clinic_id is null for platform (SSS) users. The schema name is never in the
// token; the server maps clinic_id to it.
type Claims struct {
	ClinicID  *int64   `json:"clinic_id"`
	Perms     []string `json:"perms"`
	SessionID int64    `json:"sid,omitempty"` // user_sessions.id this token was issued for
	jwt.RegisteredClaims
}

type JWTManager struct {
	secret []byte
	issuer string
	ttl    time.Duration
	now    func() time.Time
}

func NewJWTManager(secret, issuer string, ttl time.Duration) *JWTManager {
	return &JWTManager{secret: []byte(secret), issuer: issuer, ttl: ttl, now: time.Now}
}

// TTL is how long an access token lives.
func (m *JWTManager) TTL() time.Duration { return m.ttl }

// Issue signs an access token for a session. It returns the token and when it expires.
func (m *JWTManager) Issue(userID int64, clinicID *int64, perms []string, sessionID int64) (string, time.Time, error) {
	now := m.now()
	exp := now.Add(m.ttl)
	if perms == nil {
		perms = []string{}
	}
	claims := Claims{
		ClinicID:  clinicID,
		Perms:     perms,
		SessionID: sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			Issuer:    m.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	return token, exp, err
}

// Parse verifies signature, algorithm, issuer and expiry.
func (m *JWTManager) Parse(token string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(m.issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(m.now),
	)
	if errors.Is(err, jwt.ErrTokenExpired) {
		return nil, ErrTokenExpired
	}
	if err != nil {
		return nil, ErrInvalidToken
	}
	if _, err := claims.UserID(); err != nil {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

func (c *Claims) UserID() (int64, error) {
	id, err := strconv.ParseInt(c.Subject, 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrInvalidToken
	}
	return id, nil
}
