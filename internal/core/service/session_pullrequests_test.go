package service

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/osesantos/skipper/internal/core/domain"
	"github.com/osesantos/skipper/internal/shared/paths"
	"github.com/osesantos/skipper/internal/testutil"
	"github.com/osesantos/skipper/internal/testutil/mocks"
)

func newTrackingService(t *testing.T, transcripts domain.AgentTranscriptPort) (*SessionService, *mocks.MockSessionRepository) {
	repo, projects, tmux, git := newSessionMocks(t)
	launcher, _ := domain.NewLauncher("Claude", "claude", domain.AgentTypeClaudeCode)
	svc := NewSessionService(repo, projects, tmux, git, noopBoard{}, noopReviews{}, noopTriage{}, transcripts, paths.NewResolver(""), launcher, "nvim", testLogger())
	return svc, repo
}

func resumableSession(swarm int, saved ...string) domain.Session {
	sess := testutil.MakeSession("alpha", uuid.New())
	sess.ResumableAgents = true
	sess.SwarmSize = swarm
	sess.PullRequestURLs = saved
	return sess
}

func TestSessionService_TrackPullRequests_SavesNewPullRequests(t *testing.T) {
	sess := resumableSession(0, "https://github.com/acme/api/pull/1")
	transcripts := mocks.NewMockAgentTranscriptPort(t)
	transcripts.EXPECT().CreatedPullRequests(mock.Anything, sess.AgentConversationID(1)).
		Return([]string{"https://github.com/acme/api/pull/1", "https://github.com/acme/web/pull/2"}, nil).Once()
	svc, repo := newTrackingService(t, transcripts)
	repo.EXPECT().Get(mock.Anything, sess.ID).Return(sess, nil).Once()
	var saved domain.Session
	repo.EXPECT().Save(mock.Anything, mock.Anything).Run(func(_ context.Context, s domain.Session) { saved = s }).Return(nil).Once()

	resp, err := svc.TrackPullRequests(context.Background(), TrackPullRequestsRequest{SessionID: sess.ID})

	want := []string{"https://github.com/acme/api/pull/1", "https://github.com/acme/web/pull/2"}
	if err != nil || !slices.Equal(resp.URLs, want) || !slices.Equal(saved.PullRequestURLs, want) {
		t.Fatalf("TrackPullRequests() = %v, %v; saved %v; want %v", resp.URLs, err, saved.PullRequestURLs, want)
	}
}

func TestSessionService_TrackPullRequests_NothingNew_DoesNotSave(t *testing.T) {
	sess := resumableSession(0, "https://github.com/acme/api/pull/1")
	transcripts := mocks.NewMockAgentTranscriptPort(t)
	transcripts.EXPECT().CreatedPullRequests(mock.Anything, mock.Anything).Return([]string{"https://github.com/acme/api/pull/1"}, nil).Once()
	svc, repo := newTrackingService(t, transcripts)
	repo.EXPECT().Get(mock.Anything, sess.ID).Return(sess, nil).Once()

	resp, err := svc.TrackPullRequests(context.Background(), TrackPullRequestsRequest{SessionID: sess.ID})

	if err != nil || len(resp.URLs) != 1 {
		t.Fatalf("TrackPullRequests() = %v, %v; want the saved PR", resp.URLs, err)
	}
}

func TestSessionService_TrackPullRequests_ReadsEveryAgentOfASwarm(t *testing.T) {
	sess := resumableSession(3)
	transcripts := mocks.NewMockAgentTranscriptPort(t)
	for i := 1; i <= 3; i++ {
		transcripts.EXPECT().CreatedPullRequests(mock.Anything, sess.AgentConversationID(i)).Return(nil, nil).Once()
	}
	svc, repo := newTrackingService(t, transcripts)
	repo.EXPECT().Get(mock.Anything, sess.ID).Return(sess, nil).Once()

	if _, err := svc.TrackPullRequests(context.Background(), TrackPullRequestsRequest{SessionID: sess.ID}); err != nil {
		t.Fatalf("TrackPullRequests() error = %v", err)
	}
}

func TestSessionService_TrackPullRequests_NotResumable_KeepsWhatIsSaved(t *testing.T) {
	sess := resumableSession(0, "https://github.com/acme/api/pull/1")
	sess.ResumableAgents = false
	svc, repo := newTrackingService(t, mocks.NewMockAgentTranscriptPort(t))
	repo.EXPECT().Get(mock.Anything, sess.ID).Return(sess, nil).Once()

	resp, err := svc.TrackPullRequests(context.Background(), TrackPullRequestsRequest{SessionID: sess.ID})

	if err != nil || len(resp.URLs) != 1 {
		t.Fatalf("TrackPullRequests() = %v, %v; want the saved PR without reading a transcript", resp.URLs, err)
	}
}

func TestSessionService_TrackPullRequests_TranscriptError_IsWrapped(t *testing.T) {
	sess := resumableSession(0)
	boom := errors.New("permission denied")
	transcripts := mocks.NewMockAgentTranscriptPort(t)
	transcripts.EXPECT().CreatedPullRequests(mock.Anything, mock.Anything).Return(nil, boom).Once()
	svc, repo := newTrackingService(t, transcripts)
	repo.EXPECT().Get(mock.Anything, sess.ID).Return(sess, nil).Once()

	if _, err := svc.TrackPullRequests(context.Background(), TrackPullRequestsRequest{SessionID: sess.ID}); !errors.Is(err, boom) {
		t.Fatalf("TrackPullRequests() error = %v, want it to wrap %v", err, boom)
	}
}

func TestSessionService_TrackPullRequests_Worktree_ReadsEveryConversationInIt(t *testing.T) {
	sess := resumableSession(0)
	sess.WorktreePath = "/data/worktrees/a1b2"
	transcripts := mocks.NewMockAgentTranscriptPort(t)
	transcripts.EXPECT().CreatedPullRequestsIn(mock.Anything, sess.WorktreePath).
		Return([]string{"https://github.com/acme/api/pull/1", "https://github.com/acme/api/pull/2"}, nil).Once()
	svc, repo := newTrackingService(t, transcripts)
	repo.EXPECT().Get(mock.Anything, sess.ID).Return(sess, nil).Once()
	repo.EXPECT().Save(mock.Anything, mock.Anything).Return(nil).Once()

	resp, err := svc.TrackPullRequests(context.Background(), TrackPullRequestsRequest{SessionID: sess.ID})

	if err != nil || len(resp.URLs) != 2 {
		t.Fatalf("TrackPullRequests() = %v, %v; want both PRs of the worktree", resp.URLs, err)
	}
}
