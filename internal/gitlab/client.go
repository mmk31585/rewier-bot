package gitlab

import (
	"context"
	"fmt"

	glapi "github.com/xanzy/go-gitlab"
)

type Client struct {
	gl *glapi.Client
}

type Change struct {
	OldPath string
	NewPath string
	Diff    string
}

func New(baseURL, token string) (*Client, error) {
	c, err := glapi.NewClient(token, glapi.WithBaseURL(baseURL))
	if err != nil {
		return nil, err
	}
	return &Client{gl: c}, nil
}

func (c *Client) MRChanges(ctx context.Context, projectID int, mrIID int) ([]Change, error) {
	mr, _, err := c.gl.MergeRequests.GetMergeRequestChanges(
		projectID,
		mrIID,
		&glapi.GetMergeRequestChangesOptions{},
		glapi.WithContext(ctx),
	)
	if err != nil {
		return nil, err
	}
	if mr == nil {
		return nil, fmt.Errorf("nil merge request changes response")
	}

	out := make([]Change, 0, len(mr.Changes))
	for _, ch := range mr.Changes {
		out = append(out, Change{
			OldPath: ch.OldPath,
			NewPath: ch.NewPath,
			Diff:    ch.Diff,
		})
	}
	return out, nil
}

func (c *Client) PostNote(ctx context.Context, projectID int, mrIID int, body string) error {
	_, _, err := c.gl.Notes.CreateMergeRequestNote(
		projectID,
		mrIID,
		&glapi.CreateMergeRequestNoteOptions{Body: glapi.Ptr(body)},
		glapi.WithContext(ctx),
	)
	return err
}
