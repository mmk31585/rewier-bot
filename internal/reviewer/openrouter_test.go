package reviewer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOpenRouterGetReviewSuccess(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/chat/completions" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Fatalf("auth header = %q", got)
		}

		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if payload["model"] != "test-model" {
			t.Fatalf("model = %v", payload["model"])
		}

		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"  review text  "}}]}`))
	}))
	defer srv.Close()

	client := &http.Client{Timeout: time.Second}
	ai := NewOpenRouter("test-key", srv.URL, "test-model", client)

	out, err := ai.GetReview(context.Background(), "diff", MRMetadata{
		Title: "MR",
		URL:   "https://example/mr/1",
	})
	if err != nil {
		t.Fatalf("GetReview() error = %v", err)
	}
	if out != "review text" {
		t.Fatalf("GetReview() = %q, want trimmed content", out)
	}
}

func TestOpenRouterGetReviewHTTPError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("rate limited"))
	}))
	defer srv.Close()

	ai := NewOpenRouter("k", srv.URL, "m", &http.Client{Timeout: time.Second})
	_, err := ai.GetReview(context.Background(), "diff", MRMetadata{})
	if err == nil || !strings.Contains(err.Error(), "status 429") {
		t.Fatalf("expected status error, got: %v", err)
	}
}

func TestOpenRouterGetReviewNoChoices(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[]}`))
	}))
	defer srv.Close()

	ai := NewOpenRouter("k", srv.URL, "m", &http.Client{Timeout: time.Second})
	_, err := ai.GetReview(context.Background(), "diff", MRMetadata{})
	if err == nil || !strings.Contains(err.Error(), "no choices") {
		t.Fatalf("expected no choices error, got: %v", err)
	}
}
