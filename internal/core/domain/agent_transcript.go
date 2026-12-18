package domain

import (
	"context"

	"github.com/google/uuid"
)

// AgentTranscriptPort reads what an agent's conversation transcript recorded.
type AgentTranscriptPort interface {
	// CreatedPullRequests returns the URLs of the PRs the conversation and its
	// subagents opened; none when the transcript does not exist.
	CreatedPullRequests(ctx context.Context, conversationID uuid.UUID) ([]string, error)
	// CreatedPullRequestsIn returns the URLs of the PRs every conversation run
	// in dir opened, subagents included; none when there is no transcript.
	CreatedPullRequestsIn(ctx context.Context, dir string) ([]string, error)
}
