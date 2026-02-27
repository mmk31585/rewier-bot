package app

import "regexp"

// This is heuristic-only masking to reduce accidental secret leakage.
var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?is)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`),
	regexp.MustCompile(`(?i)\b(glpat-[a-z0-9_\-]{10,}|ghp_[a-z0-9]{20,}|github_pat_[a-z0-9_]{20,}|xox[baprs]-[a-z0-9-]{10,}|sk-[a-z0-9]{10,}|or_[a-z0-9]{10,})\b`),
	regexp.MustCompile(`(?i)\b([A-Z0-9_]{0,20})?(SECRET|TOKEN|API_KEY|ACCESS_KEY)\b\s*[:=]\s*["']?([A-Za-z0-9_\-\/+=]{12,})["']?`),
}

func sanitizeDiff(s string) string {
	out := s
	for _, re := range secretPatterns {
		out = re.ReplaceAllString(out, "[REDACTED_SECRET]")
	}
	return out
}
