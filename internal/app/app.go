package app

import (
	"context"
	"log/slog"
	"sync"

	"ai-review-bot/internal/config"
	"ai-review-bot/internal/gitlab"
	"ai-review-bot/internal/reviewer"
)

type GitLabClient interface {
	MRChanges(ctx context.Context, projectID int, mrIID int) ([]gitlab.Change, error)
	PostNote(ctx context.Context, projectID int, mrIID int, body string) error
}

type DedupeStore interface {
	SeenAndUpdate(ctx context.Context, key, sha string) (bool, error)
}

type App struct {
	Cfg   config.Config
	Log   *slog.Logger
	GL    GitLabClient
	AI    reviewer.Provider
	Store DedupeStore

	Jobs chan GitLabMREvent

	wg       sync.WaitGroup
	stopOnce sync.Once
}

func New(cfg config.Config, log *slog.Logger, gl GitLabClient, ai reviewer.Provider, st DedupeStore) *App {
	return &App{
		Cfg:   cfg,
		Log:   log,
		GL:    gl,
		AI:    ai,
		Store: st,
		Jobs:  make(chan GitLabMREvent, cfg.JobQueueSize),
	}
}

func (a *App) StartWorkers() {
	for i := 0; i < a.Cfg.Workers; i++ {
		workerID := i + 1
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			a.workerLoop(workerID)
		}()
	}
}

func (a *App) StopWorkers() {
	a.stopOnce.Do(func() { close(a.Jobs) })
}

func (a *App) DrainAndWait() {
	a.wg.Wait()
}
