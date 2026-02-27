package app

import (
	"strings"
	"testing"
)

func TestShortSHA(t *testing.T) {
	t.Parallel()

	if got := shortSHA("1234567890abcdef"); got != "12345678" {
		t.Fatalf("shortSHA long = %q", got)
	}
	if got := shortSHA("1234"); got != "1234" {
		t.Fatalf("shortSHA short = %q", got)
	}
}

func TestFormatGitLabComment(t *testing.T) {
	t.Parallel()

	out := formatGitLabComment("review body", "https://gitlab/mr/1", "abcdef123456")
	if !strings.Contains(out, "https://gitlab/mr/1") {
		t.Fatalf("missing MR URL in comment")
	}
	if !strings.Contains(out, "abcdef12") {
		t.Fatalf("missing short SHA in comment")
	}
	if !strings.Contains(out, "review body") {
		t.Fatalf("missing review body")
	}
	if !strings.Contains(out, "Review fingerprint:") && !strings.Contains(strings.ToLower(out), "review fingerprint") {
		t.Fatalf("missing fingerprint line")
	}
}
