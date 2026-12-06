package auth

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerify(t *testing.T) {
	secret := rand.Text()
	now := time.Now()

	tests := []struct {
		name   string
		claims jwt.RegisteredClaims
		method jwt.SigningMethod
		key    any
		valid  bool
	}{
		{
			name:   "existing cookie without registered claims",
			method: jwt.SigningMethodHS256,
			key:    []byte(secret),
			valid:  true,
		},
		{
			name: "valid registered claims", claims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
				NotBefore: jwt.NewNumericDate(now.Add(-time.Hour)),
				IssuedAt:  jwt.NewNumericDate(now.Add(-time.Hour)),
			}, method: jwt.SigningMethodHS256, key: []byte(secret), valid: true,
		},
		{name: "wrong signature", method: jwt.SigningMethodHS256, key: []byte(rand.Text())},
		{name: "unexpected algorithm", method: jwt.SigningMethodHS384, key: []byte(secret)},
		{name: "unsigned token", method: jwt.SigningMethodNone, key: jwt.UnsafeAllowNoneSignatureType},
		{
			name:   "expired",
			claims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(now.Add(-time.Hour))},
			method: jwt.SigningMethodHS256,
			key:    []byte(secret),
		},
		{
			name:   "not yet valid",
			claims: jwt.RegisteredClaims{NotBefore: jwt.NewNumericDate(now.Add(time.Hour))},
			method: jwt.SigningMethodHS256,
			key:    []byte(secret),
		},
		{
			name:   "issued in future",
			claims: jwt.RegisteredClaims{IssuedAt: jwt.NewNumericDate(now.Add(time.Hour))},
			method: jwt.SigningMethodHS256,
			key:    []byte(secret),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			token, err := jwt.NewWithClaims(test.method, Claims{
				RegisteredClaims: test.claims,
				UserID:           "test-user",
			}).SignedString(test.key)
			require.NoError(t, err)

			userID, valid := verify(token, secret)
			assert.Equal(t, test.valid, valid)
			if test.valid {
				assert.Equal(t, "test-user", userID)
			} else {
				assert.Empty(t, userID)
			}
		})
	}
}
