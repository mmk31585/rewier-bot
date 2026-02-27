package app

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"ai-review-bot/internal/gitlab"
	"ai-review-bot/internal/reviewer"
)

func (a *App) workerLoop(workerID int) {
	a.Log.Info("worker started", "worker", workerID)
	for ev := range a.Jobs {
		a.processOne(workerID, ev)
	}
	a.Log.Info("worker stopped", "worker", workerID)
}

func (a *App) processOne(workerID int, ev GitLabMREvent) {
	projectID := ev.Project.ID
	mrIID := ev.ObjectAttributes.IID
	sha := strings.TrimSpace(ev.ObjectAttributes.LastCommit.ID)

	a.Log.Info("processing review",
		"worker", workerID,
		"project", projectID,
		"mr", mrIID,
		"sha", shortSHA(sha),
	)

	if a.Store != nil {
		dedupeCtx, cancel := context.WithTimeout(context.Background(), a.Cfg.RequestTimeout)
		already, err := a.Store.SeenAndUpdate(dedupeCtx, fmt.Sprintf("%d:%d", projectID, mrIID), sha)
		cancel()
		if err != nil {
			a.Log.Error("dedupe failed", "err", err, "project", projectID, "mr", mrIID)
			return
		}
		if already {
			a.Log.Info("duplicate SHA ignored", "project", projectID, "mr", mrIID, "sha", shortSHA(sha))
			return
		}
	}

	reqCtx, cancelReq := context.WithTimeout(context.Background(), a.Cfg.RequestTimeout)
	changes, err := a.GL.MRChanges(reqCtx, projectID, mrIID)
	cancelReq()
	if err != nil {
		a.Log.Error("gitlab changes fetch failed", "err", err, "project", projectID, "mr", mrIID)
		return
	}

	filtered := filterChanges(a.Cfg.SkipFileRegex, changes, a.Cfg.MaxFiles)
	if len(filtered) == 0 {
		a.Log.Info("no relevant changes after filtering", "project", projectID, "mr", mrIID)
		return
	}

	diff := sanitizeDiff(buildDiffText(filtered, a.Cfg.MaxDiffChars))
	meta := reviewer.MRMetadata{
		Title:       ev.ObjectAttributes.Title,
		Description: ev.ObjectAttributes.Description,
		Author:      ev.User.Name,
		Source:      ev.ObjectAttributes.SourceBranch,
		Target:      ev.ObjectAttributes.TargetBranch,
		URL:         ev.ObjectAttributes.URL,
		CommitSHA:   sha,
	}

	reviewCtx, cancelReview := context.WithTimeout(context.Background(), a.Cfg.ReviewTimeout)
	reviewStart := time.Now()
	review, err := a.AI.GetReview(reviewCtx, diff, meta)
	cancelReview()
	if err != nil {
		a.Log.Error("ai review failed", "err", err, "project", projectID, "mr", mrIID)
		return
	}
	a.Log.Info("ai review done",
		"project", projectID,
		"mr", mrIID,
		"sha", shortSHA(sha),
		"review_latency_ms", time.Since(reviewStart).Milliseconds(),
	)

	comment := formatGitLabComment(review, meta.URL, sha)
	if a.Cfg.DryRun {
		a.Log.Info("DRY_RUN enabled - not posting to GitLab", "project", projectID, "mr", mrIID)
		a.Log.Info("review_output", "text", truncateForLogs(comment, 4000))
		return
	}

	postCtx, cancelPost := context.WithTimeout(context.Background(), a.Cfg.RequestTimeout)
	err = a.GL.PostNote(postCtx, projectID, mrIID, comment)
	cancelPost()
	if err != nil {
		a.Log.Error("failed posting note", "err", err, "project", projectID, "mr", mrIID)
		return
	}

	a.Log.Info("posted review comment", "project", projectID, "mr", mrIID, "sha", shortSHA(sha))
}

func truncateForLogs(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "...[truncated]"
}

func filterChanges(skipRe *regexp.Regexp, in []gitlab.Change, maxFiles int) []gitlab.Change {
	if maxFiles <= 0 {
		return nil
	}

	out := make([]gitlab.Change, 0, len(in))
	for _, c := range in {
		path := c.NewPath
		if path == "" {
			path = c.OldPath
		}
		path = strings.TrimLeft(path, "/")
		if skipRe != nil && skipRe.MatchString(path) {
			continue
		}
		if strings.TrimSpace(c.Diff) == "" {
			continue
		}
		out = append(out, c)
		if len(out) >= maxFiles {
			break
		}
	}
	return out
}

func buildDiffText(changes []gitlab.Change, maxChars int) string {
	var b strings.Builder
	truncated := false
	for _, c := range changes {
		b.WriteString("\n--- " + c.OldPath + "\n+++ " + c.NewPath + "\n")
		b.WriteString(c.Diff)
		b.WriteString("\n")
		if maxChars > 0 && b.Len() > maxChars {
			truncated = true
			break
		}
	}
	out := b.String()
	if truncated {
		if maxChars > 0 && len(out) > maxChars {
			out = out[:maxChars]
		}
		out += "\n[Diff truncated to fit model context]\n"
	}
	return out
}
