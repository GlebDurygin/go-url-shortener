package auth

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const CookieName = "auth_token"
const userIDKey = "user_id"

type Claims struct {
	jwt.RegisteredClaims
	UserID string `json:"user_id"`
}

func Authenticate(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		cookie, err := c.Request.Cookie(CookieName)
		if err == nil {
			userID, valid := verify(cookie.Value, secret)
			if valid && userID != "" {
				c.Set(userIDKey, userID)
			}
		} else if errors.Is(err, http.ErrNoCookie) {
			userID := rand.Text()
			token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{UserID: userID}).SignedString([]byte(secret))
			if err != nil {
				c.AbortWithStatus(http.StatusInternalServerError)
				return
			}
			c.SetCookie(CookieName, token, 0, "/", "", false, true)
			c.Set(userIDKey, userID)
		}

		c.Next()
	}
}

func GetUserID(c *gin.Context) string {
	return c.GetString(userIDKey)
}

func verify(value, secret string) (string, bool) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(value, claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	}, jwt.WithIssuedAt())

	if err != nil || !token.Valid {
		return "", false
	}
	return claims.UserID, true
}
