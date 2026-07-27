package app

import (
	"context"
	"errors"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/closer"
	"go.uber.org/zap"
)

type App struct {
	container *diContainer
}

func New() *App {
	c := &diContainer{}
	c.Router()
	return &App{container: c}
}

func (a *App) Run() error {
	log := a.container.Logger()
	cfg := a.container.Config()
	router := a.container.Router()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.Info("starting server", zap.String("port", cfg.HTTP.Port))

	go func() {
		if err := router.Start(":" + cfg.HTTP.Port); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server error", zap.Error(err))
		}
	}()

	<-ctx.Done()
	log.Info("signal received, shutting down...")
	stop()

	closerCtx, closerCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer closerCancel()

	return closer.CloseAll(closerCtx)
}
