package jwt

import (
	"fmt"

	jwtlib "github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	jwtlib.RegisteredClaims
	UserID string `json:"user_id"`
}

func Create(userID, secret string) (string, error) {
	return jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, Claims{UserID: userID}).SignedString([]byte(secret))
}

func Verify(value, secret string) (string, bool) {
	claims := &Claims{}
	token, err := jwtlib.ParseWithClaims(value, claims, func(token *jwtlib.Token) (any, error) {
		if token.Method != jwtlib.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	}, jwtlib.WithIssuedAt())

	if err != nil || !token.Valid {
		return "", false
	}
	return claims.UserID, true
}
