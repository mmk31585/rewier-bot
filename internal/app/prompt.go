package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

func formatGitLabComment(review string, mrURL string, sha string) string {
	fp := sha256.Sum256([]byte(review))
	fingerprint := hex.EncodeToString(fp[:])[:10]

	return fmt.Sprintf(`**AI Senior Code Review (OpenRouter)**

- MR: %s
- Commit: %s
- Review fingerprint: %s

%s

> Automated review. Validate suggestions, run tests, and follow team conventions.
`, mrURL, shortSHA(sha), fingerprint, review)
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}
