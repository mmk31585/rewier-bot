package config

import (
	"testing"
	"time"
)

func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("GITLAB_BASE_URL", "https://gitlab.example.com")
	t.Setenv("GITLAB_TOKEN", "glpat-abc")
	t.Setenv("GITLAB_WEBHOOK_SECRET", "secret")
	t.Setenv("OPENROUTER_API_KEY", "or_key")
	t.Setenv("OPENROUTER_MODEL", "anthropic/test-model")
}

func TestLoadDefaults(t *testing.T) {
	setRequiredEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.ListenAddr != ":8080" {
		t.Fatalf("ListenAddr = %q, want :8080", cfg.ListenAddr)
	}
	if cfg.JobQueueSize != 200 {
		t.Fatalf("JobQueueSize = %d, want 200", cfg.JobQueueSize)
	}
	if cfg.Workers != 2 {
		t.Fatalf("Workers = %d, want 2", cfg.Workers)
	}
	if cfg.RequestTimeout != 20*time.Second {
		t.Fatalf("RequestTimeout = %v, want 20s", cfg.RequestTimeout)
	}
	if cfg.ReviewTimeout != 60*time.Second {
		t.Fatalf("ReviewTimeout = %v, want 60s", cfg.ReviewTimeout)
	}
	if !cfg.SkipFileRegex.MatchString("dist/main.js") {
		t.Fatalf("SkipFileRegex should match dist path")
	}
}

func TestLoadOverrides(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("WORKERS", "4")
	t.Setenv("JOB_QUEUE_SIZE", "99")
	t.Setenv("DRY_RUN", "true")
	t.Setenv("REQUEST_TIMEOUT_SECONDS", "7")
	t.Setenv("REVIEW_TIMEOUT_SECONDS", "11")
	t.Setenv("SKIP_FILE_REGEX", `^foo/`)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Workers != 4 || cfg.JobQueueSize != 99 {
		t.Fatalf("unexpected workers/queue: %d/%d", cfg.Workers, cfg.JobQueueSize)
	}
	if !cfg.DryRun {
		t.Fatalf("DryRun = false, want true")
	}
	if cfg.RequestTimeout != 7*time.Second || cfg.ReviewTimeout != 11*time.Second {
		t.Fatalf("unexpected timeouts: %v %v", cfg.RequestTimeout, cfg.ReviewTimeout)
	}
	if !cfg.SkipFileRegex.MatchString("foo/bar.go") {
		t.Fatalf("SkipFileRegex did not use override")
	}
}

func TestLoadRejectsBadSkipRegex(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("SKIP_FILE_REGEX", "[invalid")

	if _, err := Load(); err == nil {
		t.Fatalf("Load() expected error for bad regex")
	}
}

func TestLoadSupportsCamelCaseEnv(t *testing.T) {
	t.Setenv("GitLabBaseURL", "192.168.1.5")
	t.Setenv("GitLabToken", "token")
	t.Setenv("GitLabWebhookSecret", "secret")
	t.Setenv("OpenRouterAPIKey", "key")
	t.Setenv("OpenRouterModel", "model")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.GitLabBaseURL != "http://192.168.1.5/api/v4" {
		t.Fatalf("GitLabBaseURL = %q", cfg.GitLabBaseURL)
	}
}

func TestNormalizeGitLabBaseURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"https://gitlab.example.com", "https://gitlab.example.com/api/v4"},
		{"https://gitlab.example.com/api/v4", "https://gitlab.example.com/api/v4"},
		{"192.168.0.90", "http://192.168.0.90/api/v4"},
	}
	for _, tc := range cases {
		if got := normalizeGitLabBaseURL(tc.in); got != tc.want {
			t.Fatalf("normalizeGitLabBaseURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
