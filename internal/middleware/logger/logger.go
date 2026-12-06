package logger

import (
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func New(level string) (*zap.Logger, error) {
	lvl, err := zap.ParseAtomicLevel(level)
	if err != nil {
		return nil, err
	}

	cfg := zap.NewProductionConfig()
	cfg.Level = lvl

	return cfg.Build()
}

func RequestLogger(logger *zap.Logger) gin.HandlerFunc {
	return func(cfg *gin.Context) {
		start := time.Now()
		cfg.Next()

		logger.Info("HTTP request",
			zap.String("uri", cfg.Request.RequestURI),
			zap.String("method", cfg.Request.Method),
			zap.Int("status", cfg.Writer.Status()),
			zap.Duration("duration", time.Since(start)),
			zap.Int("size", cfg.Writer.Size()),
		)
	}
}
