package server

import (
	"avan/internal/config"
	errlog "avan/internal/errorlog"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"strconv"
)

type Server struct {
	Config config.Config
	Engine *gin.Engine
	Logger zap.Logger
}

func (s Server) Start() {
	port := strconv.Itoa(s.Config.ServerPort)
	if port == "" {
		port = "8080"
	}

	if err := s.Engine.Run(":" + port); err != nil {
		errlog.Error(err)
		s.Logger.Fatal("failed to start server", zap.Error(err))
	}
}

func NewServer(config config.Config, logger zap.Logger) Server {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.Default()
	if err := engine.SetTrustedProxies(nil); err != nil {
		errlog.Error(err)
		panic(err)
	}
	return Server{Config: config, Engine: engine, Logger: logger}
}
