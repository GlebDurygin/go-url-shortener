package router

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type ShortenerHandler interface {
	CreateShortenURL(*gin.Context)
	CreateShortenURLJson(*gin.Context)
	RedirectToOriginalURL(*gin.Context)
	CreateShortenURLBatch(*gin.Context)
	GetUserURLs(*gin.Context)
	DeleteUserURLs(*gin.Context)
}

type HealthCheckHandler interface {
	Ping(*gin.Context)
}

func RegisterRoutes(engine *gin.Engine, shortenerHandler ShortenerHandler, healthCheckHandler HealthCheckHandler) {
	engine.POST("/", shortenerHandler.CreateShortenURL)
	engine.POST("/api/shorten", shortenerHandler.CreateShortenURLJson)
	engine.POST("/api/shorten/batch", shortenerHandler.CreateShortenURLBatch)
	engine.GET("/api/user/urls", shortenerHandler.GetUserURLs)
	engine.DELETE("/api/user/urls", shortenerHandler.DeleteUserURLs)
	engine.GET("/:id", shortenerHandler.RedirectToOriginalURL)

	engine.GET("/ping", healthCheckHandler.Ping)

	engine.NoRoute(func(c *gin.Context) {
		c.String(http.StatusBadRequest, "Invalid request")
	})
}
