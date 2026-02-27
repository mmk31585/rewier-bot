package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"testing"
	"time"

	"ai-review-bot/internal/config"
	"ai-review-bot/internal/gitlab"
	"ai-review-bot/internal/reviewer"
)

type fakeGitLab struct {
	changes         []gitlab.Change
	mrChangesCalls  int
	postNoteCalls   int
	lastPostedBody  string
	lastPostedProj  int
	lastPostedMRIID int
}

func (f *fakeGitLab) MRChanges(_ context.Context, _ int, _ int) ([]gitlab.Change, error) {
	f.mrChangesCalls++
	return f.changes, nil
}

func (f *fakeGitLab) PostNote(_ context.Context, projectID int, mrIID int, body string) error {
	f.postNoteCalls++
	f.lastPostedProj = projectID
	f.lastPostedMRIID = mrIID
	f.lastPostedBody = body
	return nil
}

type fakeAI struct {
	review string
	err    error
}

func (f *fakeAI) GetReview(context.Context, string, reviewer.MRMetadata) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.review, nil
}

type fakeStore struct {
	already bool
	err     error
	calls   int
}

func (f *fakeStore) SeenAndUpdate(context.Context, string, string) (bool, error) {
	f.calls++
	if f.err != nil {
		return false, f.err
	}
	return f.already, nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestFilterChanges(t *testing.T) {
	t.Parallel()

	skip := regexp.MustCompile(`(?i)^vendor/|\.lock$`)
	in := []gitlab.Change{
		{NewPath: "vendor/a.go", Diff: "+bad"},
		{NewPath: "pkg/x.go", Diff: "+ok"},
		{NewPath: "pkg/y.lock", Diff: "+skip"},
		{OldPath: "old/z.go", NewPath: "", Diff: "+ok2"},
		{NewPath: "pkg/empty.go", Diff: "   "},
	}

	got := filterChanges(skip, in, 2)
	if len(got) != 2 {
		t.Fatalf("len(filterChanges) = %d, want 2", len(got))
	}
	if got[0].NewPath != "pkg/x.go" {
		t.Fatalf("first file = %s", got[0].NewPath)
	}
	if got[1].OldPath != "old/z.go" {
		t.Fatalf("second file old path = %s", got[1].OldPath)
	}
}

func TestBuildDiffTextTruncates(t *testing.T) {
	t.Parallel()

	in := []gitlab.Change{
		{OldPath: "a.go", NewPath: "a.go", Diff: strings.Repeat("x", 200)},
	}
	out := buildDiffText(in, 50)
	if !strings.Contains(out, "[Diff truncated to fit model context]") {
		t.Fatalf("expected truncation marker")
	}
	if len(out) < 50 {
		t.Fatalf("expected output with content")
	}
}

func TestProcessOnePostsComment(t *testing.T) {
	gl := &fakeGitLab{
		changes: []gitlab.Change{
			{OldPath: "a.go", NewPath: "a.go", Diff: "+line"},
		},
	}
	ai := &fakeAI{review: "review content"}
	st := &fakeStore{}

	cfg := config.Config{
		RequestTimeout: 200 * time.Millisecond,
		ReviewTimeout:  200 * time.Millisecond,
		MaxFiles:       10,
		MaxDiffChars:   1000,
		SkipFileRegex:  regexp.MustCompile(`^$`),
	}
	a := New(cfg, testLogger(), gl, ai, st)

	ev := GitLabMREvent{}
	ev.Project.ID = 123
	ev.ObjectAttributes.IID = 9
	ev.ObjectAttributes.LastCommit.ID = "abcdef123456"
	ev.ObjectAttributes.URL = "https://gitlab/mr/9"

	a.processOne(1, ev)

	if st.calls != 1 {
		t.Fatalf("SeenAndUpdate calls = %d, want 1", st.calls)
	}
	if gl.mrChangesCalls != 1 {
		t.Fatalf("MRChanges calls = %d, want 1", gl.mrChangesCalls)
	}
	if gl.postNoteCalls != 1 {
		t.Fatalf("PostNote calls = %d, want 1", gl.postNoteCalls)
	}
	if !strings.Contains(gl.lastPostedBody, "review content") {
		t.Fatalf("posted body missing review content")
	}
}

func TestProcessOneSkipsDuplicate(t *testing.T) {
	gl := &fakeGitLab{
		changes: []gitlab.Change{
			{OldPath: "a.go", NewPath: "a.go", Diff: "+line"},
		},
	}
	ai := &fakeAI{review: "review"}
	st := &fakeStore{already: true}

	cfg := config.Config{
		RequestTimeout: time.Second,
		ReviewTimeout:  time.Second,
		MaxFiles:       10,
		MaxDiffChars:   1000,
		SkipFileRegex:  regexp.MustCompile(`^$`),
	}
	a := New(cfg, testLogger(), gl, ai, st)
	ev := GitLabMREvent{}
	ev.Project.ID = 1
	ev.ObjectAttributes.IID = 2
	ev.ObjectAttributes.LastCommit.ID = "same"

	a.processOne(1, ev)

	if gl.mrChangesCalls != 0 {
		t.Fatalf("MRChanges should not be called for duplicate")
	}
	if gl.postNoteCalls != 0 {
		t.Fatalf("PostNote should not be called for duplicate")
	}
}

func TestProcessOneDedupeError(t *testing.T) {
	gl := &fakeGitLab{}
	ai := &fakeAI{review: "review"}
	st := &fakeStore{err: errors.New("db down")}

	cfg := config.Config{
		RequestTimeout: time.Second,
		ReviewTimeout:  time.Second,
		MaxFiles:       10,
		MaxDiffChars:   1000,
		SkipFileRegex:  regexp.MustCompile(`^$`),
	}
	a := New(cfg, testLogger(), gl, ai, st)
	ev := GitLabMREvent{}
	ev.Project.ID = 1
	ev.ObjectAttributes.IID = 2

	a.processOne(1, ev)

	if gl.mrChangesCalls != 0 || gl.postNoteCalls != 0 {
		t.Fatalf("expected early return on dedupe error")
	}
}
