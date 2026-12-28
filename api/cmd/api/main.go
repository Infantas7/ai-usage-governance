package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/seu-usuario/ai-usage-governance/api/internal/handler"
	"github.com/seu-usuario/ai-usage-governance/api/internal/repository"
	"github.com/seu-usuario/ai-usage-governance/api/internal/service"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	port := getEnv("PORT", "8080")
	corsOrigin := getEnv("CORS_ORIGIN", "http://localhost:4200")
	region := getEnv("AWS_REGION", "us-east-1")
	endpoint := getEnv("DYNAMODB_ENDPOINT", "http://localhost:4566")
	table := getEnv("DYNAMODB_TABLE", "ai_usage_events")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	repo, err := repository.NewDynamoDBRepository(ctx, region, endpoint, table)
	if err != nil {
		logger.Error("failed to init dynamodb repository", "error", err)
		os.Exit(1)
	}

	svc := service.NewUsageService(repo, nil)

	mux := http.NewServeMux()
	h := handler.NewEventHandler(svc, logger)
	h.RegisterRoutes(mux)

	var rootHandler http.Handler = mux
	rootHandler = handler.CORSMiddleware(corsOrigin)(rootHandler)
	rootHandler = handler.LoggingMiddleware(logger)(rootHandler)

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      rootHandler,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Info("api starting", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down api")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown error", "error", err)
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
