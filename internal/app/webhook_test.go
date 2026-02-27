package app

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"ai-review-bot/internal/config"
)

func newWebhookApp(queueSize int) *App {
	cfg := config.Config{
		GitLabWebhookSecret: "secret",
		JobQueueSize:        queueSize,
	}
	return New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, nil, nil)
}

func makeEvent(t *testing.T, kind, action string) []byte {
	t.Helper()

	ev := GitLabMREvent{
		ObjectKind: kind,
	}
	ev.Project.ID = 10
	ev.ObjectAttributes.IID = 20
	ev.ObjectAttributes.Action = action
	ev.ObjectAttributes.LastCommit.ID = "abc123"
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	return b
}

func TestHandleGitLabWebhookAuth(t *testing.T) {
	a := newWebhookApp(1)
	req := httptest.NewRequest(http.MethodPost, "/webhook/gitlab", bytes.NewReader(makeEvent(t, "merge_request", "update")))
	rr := httptest.NewRecorder()

	a.HandleGitLabWebhook(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rr.Code)
	}
}

func TestHandleGitLabWebhookIgnoreNonMR(t *testing.T) {
	a := newWebhookApp(1)
	req := httptest.NewRequest(http.MethodPost, "/webhook/gitlab", bytes.NewReader(makeEvent(t, "push", "update")))
	req.Header.Set("X-Gitlab-Token", "secret")
	rr := httptest.NewRecorder()

	a.HandleGitLabWebhook(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
}

func TestHandleGitLabWebhookQueuesEvent(t *testing.T) {
	a := newWebhookApp(1)
	req := httptest.NewRequest(http.MethodPost, "/webhook/gitlab", bytes.NewReader(makeEvent(t, "merge_request", "update")))
	req.Header.Set("X-Gitlab-Token", "secret")
	rr := httptest.NewRecorder()

	a.HandleGitLabWebhook(rr, req)

	if rr.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", rr.Code)
	}
	select {
	case <-a.Jobs:
	default:
		t.Fatalf("expected event to be queued")
	}
}

func TestHandleGitLabWebhookQueueFull(t *testing.T) {
	a := newWebhookApp(1)
	a.Jobs <- GitLabMREvent{}

	req := httptest.NewRequest(http.MethodPost, "/webhook/gitlab", bytes.NewReader(makeEvent(t, "merge_request", "update")))
	req.Header.Set("X-Gitlab-Token", "secret")
	rr := httptest.NewRecorder()

	a.HandleGitLabWebhook(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rr.Code)
	}
}
