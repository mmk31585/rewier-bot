package reviewer

import "context"

type MRMetadata struct {
	Title       string
	Description string
	Author      string
	Source      string
	Target      string
	URL         string
	CommitSHA   string
}

type Provider interface {
	GetReview(ctx context.Context, diff string, meta MRMetadata) (string, error)
}
