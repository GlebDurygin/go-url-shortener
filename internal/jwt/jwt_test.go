package jwt

import (
	"crypto/rand"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerify(t *testing.T) {
	secret := rand.Text()
	now := time.Now()

	tests := []struct {
		name   string
		claims jwtlib.RegisteredClaims
		method jwtlib.SigningMethod
		key    any
		valid  bool
	}{
		{
			name:   "existing cookie without registered claims",
			method: jwtlib.SigningMethodHS256,
			key:    []byte(secret),
			valid:  true,
		},
		{
			name: "valid registered claims", claims: jwtlib.RegisteredClaims{
				ExpiresAt: jwtlib.NewNumericDate(now.Add(time.Hour)),
				NotBefore: jwtlib.NewNumericDate(now.Add(-time.Hour)),
				IssuedAt:  jwtlib.NewNumericDate(now.Add(-time.Hour)),
			}, method: jwtlib.SigningMethodHS256, key: []byte(secret), valid: true,
		},
		{name: "wrong signature", method: jwtlib.SigningMethodHS256, key: []byte(rand.Text())},
		{name: "unexpected algorithm", method: jwtlib.SigningMethodHS384, key: []byte(secret)},
		{name: "unsigned token", method: jwtlib.SigningMethodNone, key: jwtlib.UnsafeAllowNoneSignatureType},
		{
			name:   "expired",
			claims: jwtlib.RegisteredClaims{ExpiresAt: jwtlib.NewNumericDate(now.Add(-time.Hour))},
			method: jwtlib.SigningMethodHS256,
			key:    []byte(secret),
		},
		{
			name:   "not yet valid",
			claims: jwtlib.RegisteredClaims{NotBefore: jwtlib.NewNumericDate(now.Add(time.Hour))},
			method: jwtlib.SigningMethodHS256,
			key:    []byte(secret),
		},
		{
			name:   "issued in future",
			claims: jwtlib.RegisteredClaims{IssuedAt: jwtlib.NewNumericDate(now.Add(time.Hour))},
			method: jwtlib.SigningMethodHS256,
			key:    []byte(secret),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			token, err := jwtlib.NewWithClaims(test.method, Claims{
				RegisteredClaims: test.claims,
				UserID:           "test-user",
			}).SignedString(test.key)
			require.NoError(t, err)

			userID, valid := Verify(token, secret)
			assert.Equal(t, test.valid, valid)
			if test.valid {
				assert.Equal(t, "test-user", userID)
			} else {
				assert.Empty(t, userID)
			}
		})
	}
}
