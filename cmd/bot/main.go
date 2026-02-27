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

	"ai-review-bot/internal/app"
	"ai-review-bot/internal/config"
	"ai-review-bot/internal/gitlab"
	"ai-review-bot/internal/reviewer"
	"ai-review-bot/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	httpClient := &http.Client{Timeout: 70 * time.Second}

	gl, err := gitlab.New(cfg.GitLabBaseURL, cfg.GitLabToken)
	if err != nil {
		return err
	}

	st, err := store.NewDedupeStore(cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := st.Close(); cerr != nil {
			logger.Error("failed to close sqlite store", "err", cerr)
		}
	}()

	ai := reviewer.NewOpenRouter(cfg.OpenRouterAPIKey, cfg.OpenRouterBaseURL, cfg.OpenRouterModel, httpClient)
	application := app.New(cfg, logger, gl, ai, st)
	application.StartWorkers()
	defer application.DrainAndWait()

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/webhook/gitlab", application.HandleGitLabWebhook)

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.ListenAndServe()
	}()

	logger.Info("server started",
		"addr", cfg.ListenAddr,
		"workers", cfg.Workers,
		"queue_size", cfg.JobQueueSize,
		"dry_run", cfg.DryRun,
	)

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			application.StopWorkers()
			return err
		}
	case sig := <-sigCh:
		logger.Info("shutdown signal received", "signal", sig.String())
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http shutdown error", "err", err)
		}
	}

	application.StopWorkers()
	logger.Info("waiting for workers to drain")
	return nil
}
