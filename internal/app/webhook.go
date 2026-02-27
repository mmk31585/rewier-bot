package app

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

type GitLabMREvent struct {
	ObjectKind string `json:"object_kind"`
	Project    struct {
		ID int `json:"id"`
	} `json:"project"`
	User struct {
		Name string `json:"name"`
	} `json:"user"`
	ObjectAttributes struct {
		IID          int    `json:"iid"`
		Action       string `json:"action"`
		Title        string `json:"title"`
		Description  string `json:"description"`
		SourceBranch string `json:"source_branch"`
		TargetBranch string `json:"target_branch"`
		URL          string `json:"url"`
		LastCommit   struct {
			ID string `json:"id"`
		} `json:"last_commit"`
	} `json:"object_attributes"`
}

func (a *App) HandleGitLabWebhook(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Gitlab-Token")), []byte(a.Cfg.GitLabWebhookSecret)) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	var ev GitLabMREvent
	if err := json.Unmarshal(body, &ev); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if ev.ObjectKind != "merge_request" {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ignored"))
		return
	}

	action := strings.ToLower(strings.TrimSpace(ev.ObjectAttributes.Action))
	if action != "open" && action != "update" && action != "reopen" {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ignored action"))
		return
	}

	select {
	case a.Jobs <- ev:
		a.Log.Info("queued review job",
			"project", ev.Project.ID,
			"mr", ev.ObjectAttributes.IID,
			"sha", shortSHA(strings.TrimSpace(ev.ObjectAttributes.LastCommit.ID)),
			"enqueue_latency_ms", time.Since(start).Milliseconds(),
		)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("queued"))
	default:
		a.Log.Warn("job queue full - dropping", "project", ev.Project.ID, "mr", ev.ObjectAttributes.IID)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("queue full"))
	}
}
