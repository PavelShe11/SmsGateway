// Package main — точка входа SMS Gateway API.
//
//	@title			SMS Gateway API
//	@version		1.0.0
//	@description	Платформа для отправки и получения SMS через Android-смартфоны.
//
//	@contact.name	SMS Gateway Support
//
//	@host		localhost:80
//	@BasePath	/
//
//	@securityDefinitions.apikey	sessionAuth
//	@in							cookie
//	@name						session
//	@description				httpOnly cookie, TTL 30 дней (sliding window)
package main

import (
	"context"
	"errors"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/config"
	inboundhttp "github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/http"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/inbound/http/handler"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/repo"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/sender"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/shared/closer"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"go.uber.org/zap"
)

func main() {
	cfg := config.Load()

	log, err := logger.New(cfg.App.LogLevel)
	if err != nil {
		panic("init logger: " + err.Error())
	}
	zap.ReplaceGlobals(log)
	closer.Add("logger", func(_ context.Context) error {
		return log.Sync()
	})

	db, err := postgres.NewDB(cfg.DB, log)
	if err != nil {
		log.Fatal("failed to connect to db", zap.Error(err))
	}
	closer.Add("база данных", func(_ context.Context) error {
		return db.Close()
	})

	if err := postgres.RunMigrations(db, log); err != nil {
		log.Fatal("failed to run migrations", zap.Error(err))
	}

	if err := postgres.InitPgCron(context.Background(), db); err != nil {
		log.Warn("pg_cron init failed", zap.Error(err))
	}

	authSvc := service.NewAuthService(
		repo.NewUserRepo(db),
		repo.NewOtpRepo(db),
		repo.NewSessionRepo(db),
		sender.NewEmail(cfg.SMTP, log, cfg.App.Debug),
		log,
	)

	authHandler := handler.NewAuthHandler(authSvc, log, cfg.App.Debug)
	router := inboundhttp.NewRouter(authSvc, authHandler, log)
	closer.Add("http-server", router.Stop)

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

	if err := closer.CloseAll(closerCtx); err != nil {
		log.Error("closer errors", zap.Error(err))
	}
}
