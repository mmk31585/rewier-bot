package app

import (
	"strings"
	"testing"
)

func TestSanitizeDiffMasksSecrets(t *testing.T) {
	t.Parallel()

	in := `
token = "sk-1234567890abcdef"
GITLAB_TOKEN=glpat-abcdefghijklmnopqrstuvwxyz
-----BEGIN RSA PRIVATE KEY-----
super secret body
-----END RSA PRIVATE KEY-----
`
	out := sanitizeDiff(in)

	if strings.Contains(out, "sk-1234567890abcdef") {
		t.Fatalf("expected sk token redacted")
	}
	if strings.Contains(out, "glpat-abcdefghijklmnopqrstuvwxyz") {
		t.Fatalf("expected gitlab token redacted")
	}
	if strings.Contains(out, "BEGIN RSA PRIVATE KEY") {
		t.Fatalf("expected private key block redacted")
	}
	if !strings.Contains(out, "[REDACTED_SECRET]") {
		t.Fatalf("expected redaction marker")
	}
}
