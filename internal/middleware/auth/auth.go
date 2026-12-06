package auth

import (
	"crypto/rand"
	"errors"
	"net/http"

	"github.com/GlebDurygin/go-url-shortener/internal/jwt"
	"github.com/gin-gonic/gin"
)

const CookieName = "auth_token"
const userIDKey = "user_id"

func Authenticate(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		cookie, err := c.Request.Cookie(CookieName)
		if err == nil {
			userID, valid := jwt.Verify(cookie.Value, secret)
			if valid && userID != "" {
				c.Set(userIDKey, userID)
				c.Next()
				return
			}
		} else if !errors.Is(err, http.ErrNoCookie) {
			c.Next()
			return
		}

		userID := rand.Text()
		token, err := jwt.Create(userID, secret)
		if err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		c.SetCookie(CookieName, token, 0, "/", "", false, true)
		c.Set(userIDKey, userID)

		c.Next()
	}
}

func GetUserID(c *gin.Context) string {
	return c.GetString(userIDKey)
}
