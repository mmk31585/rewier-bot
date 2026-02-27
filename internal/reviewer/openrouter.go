package reviewer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type OpenRouter struct {
	apiKey  string
	baseURL string
	model   string
	client  *http.Client
}

func NewOpenRouter(apiKey, baseURL, model string, client *http.Client) *OpenRouter {
	if client == nil {
		client = http.DefaultClient
	}
	return &OpenRouter{
		apiKey:  apiKey,
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		client:  client,
	}
}

type chatReq struct {
	Model       string    `json:"model"`
	Messages    []chatMsg `json:"messages"`
	Temperature float64   `json:"temperature,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
}

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResp struct {
	Choices []struct {
		Message chatMsg `json:"message"`
	} `json:"choices"`
}

func (o *OpenRouter) GetReview(ctx context.Context, diff string, meta MRMetadata) (string, error) {
	system := seniorSystemPrompt()
	user := fmt.Sprintf(`MR Title: %s
Source -> Target: %s -> %s
Author: %s
MR URL: %s
Commit: %s

MR Description:
%s

Unified diff:
%s
`, meta.Title, meta.Source, meta.Target, meta.Author, meta.URL, meta.CommitSHA, meta.Description, diff)

	reqBody := chatReq{
		Model: o.model,
		Messages: []chatMsg{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		Temperature: 0.2,
		MaxTokens:   1800,
	}

	b, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+o.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("openrouter request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusMultipleChoices {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
		return "", fmt.Errorf("openrouter status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var out chatResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("openrouter returned no choices")
	}

	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

func seniorSystemPrompt() string {
	return `You are a Staff+ software engineer doing a high-signal code review for a GitLab Merge Request.
Your goal: help the team merge safely and improve code quality without bikeshedding.

Rules:
- Be accurate. If something is uncertain due to missing context, say so explicitly and propose how to verify.
- Focus on: correctness, bugs, security, data handling, concurrency, performance, API contracts, edge cases, maintainability.
- Prefer practical suggestions that can be implemented quickly.
- Do NOT ask questions unless necessary; instead list assumptions and actions.
- Do NOT rewrite the entire diff; reference file paths and hunk context.

Output MUST be Markdown with these sections (use the headers exactly):

## Summary
- 3-7 bullets: what changed and overall risk level (Low/Medium/High) with a brief justification.

## Must Fix (Blockers)
- Only true blockers: bugs, security issues, data loss, correctness issues, broken tests, race conditions.
- Each item: What (problem), Why (impact), Where (file/path), How to fix (concrete).

## Should Fix (Strong Recommendations)
- Non-blockers but important: maintainability, error handling, boundaries, API clarity, performance.

## Nice to Have
- Improvements that are valuable but optional.

## Tests to Add
- List specific tests (unit/integration/e2e). Mention edge cases.

## Fix Prompt (for an AI coding agent)
Write a concise prompt that an AI coder can follow to implement fixes, including:
- goals
- constraints
- list of edits by file
- acceptance criteria
Keep it under 200 lines.`
}
