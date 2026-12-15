package domain

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNewPullRequest_CreatesPullRequest(t *testing.T) {
	before := time.Now()

	pr, err := NewPullRequest(42, "Add feature", "feature/branch", PRStateOpen)

	if err != nil {
		t.Fatalf("NewPullRequest() error = %v", err)
	}
	if pr.Number != 42 {
		t.Fatalf("NewPullRequest() Number = %d, want 42", pr.Number)
	}
	if pr.Title != "Add feature" {
		t.Fatalf("NewPullRequest() Title = %q, want %q", pr.Title, "Add feature")
	}
	if pr.Branch != "feature/branch" {
		t.Fatalf("NewPullRequest() Branch = %q, want %q", pr.Branch, "feature/branch")
	}
	if pr.State != PRStateOpen {
		t.Fatalf("NewPullRequest() State = %q, want %q", pr.State, PRStateOpen)
	}
	if pr.FetchedAt.Before(before) {
		t.Fatalf("NewPullRequest() FetchedAt = %v, before creation start %v", pr.FetchedAt, before)
	}
}

func TestNewPullRequest_TrimsTitleAndBranch(t *testing.T) {
	pr, err := NewPullRequest(1, "  Hello  ", "  main  ", PRStateOpen)

	if err != nil {
		t.Fatalf("NewPullRequest() error = %v", err)
	}
	if pr.Title != "Hello" {
		t.Fatalf("NewPullRequest() Title = %q, want %q", pr.Title, "Hello")
	}
	if pr.Branch != "main" {
		t.Fatalf("NewPullRequest() Branch = %q, want %q", pr.Branch, "main")
	}
}

func TestNewPullRequest_LeavesStatsAndChecksZeroByDefault(t *testing.T) {
	pr, err := NewPullRequest(1, "Title", "branch", PRStateOpen)

	if err != nil {
		t.Fatalf("NewPullRequest() error = %v", err)
	}
	if pr.Stats != (PRStats{}) {
		t.Fatalf("NewPullRequest() Stats = %+v, want zero-value", pr.Stats)
	}
	if pr.Checks != (PRChecks{}) {
		t.Fatalf("NewPullRequest() Checks = %+v, want zero-value", pr.Checks)
	}
}

func TestNewPullRequest_Validation(t *testing.T) {
	tests := []struct {
		name    string
		number  int
		title   string
		branch  string
		state   PRState
		wantErr error
	}{
		{name: "zero number", number: 0, title: "t", branch: "b", state: PRStateOpen, wantErr: ErrPullRequestInvalidNumber},
		{name: "negative number", number: -1, title: "t", branch: "b", state: PRStateOpen, wantErr: ErrPullRequestInvalidNumber},
		{name: "empty branch", number: 1, title: "t", branch: "", state: PRStateOpen, wantErr: ErrPullRequestEmptyBranch},
		{name: "blank branch", number: 1, title: "t", branch: "   ", state: PRStateOpen, wantErr: ErrPullRequestEmptyBranch},
		{name: "invalid state", number: 1, title: "t", branch: "b", state: PRState("WEIRD"), wantErr: ErrPullRequestInvalidState},
		{name: "empty state", number: 1, title: "t", branch: "b", state: PRState(""), wantErr: ErrPullRequestInvalidState},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewPullRequest(tt.number, tt.title, tt.branch, tt.state)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewPullRequest() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestNewPullRequest_AcceptsAllValidStates(t *testing.T) {
	states := []PRState{PRStateOpen, PRStateClosed, PRStateMerged, PRStateDraft}
	for _, st := range states {
		t.Run(string(st), func(t *testing.T) {
			pr, err := NewPullRequest(1, "t", "b", st)
			if err != nil {
				t.Fatalf("NewPullRequest(state=%q) error = %v", st, err)
			}
			if pr.State != st {
				t.Fatalf("NewPullRequest() State = %q, want %q", pr.State, st)
			}
		})
	}
}

func TestNewPullRequest_AcceptsEmptyTitle(t *testing.T) {
	pr, err := NewPullRequest(1, "", "branch", PRStateOpen)
	if err != nil {
		t.Fatalf("NewPullRequest() error = %v, want nil for empty title", err)
	}
	if pr.Title != "" {
		t.Fatalf("NewPullRequest() Title = %q, want empty", pr.Title)
	}
}

func TestPRStats_TotalChanges_AdditionsPlusDeletions(t *testing.T) {
	s := PRStats{Additions: 10, Deletions: 4, ChangedFiles: 3}
	if got := s.TotalChanges(); got != 14 {
		t.Fatalf("TotalChanges() = %d, want 14", got)
	}
}

func TestPRChecks_OverallConclusion(t *testing.T) {
	tests := []struct {
		name string
		c    PRChecks
		want CheckConclusion
	}{
		{name: "no checks at all", c: PRChecks{}, want: CheckConclusionPending},
		{name: "all passing", c: PRChecks{Total: 3, Passing: 3}, want: CheckConclusionSuccess},
		{name: "any failing", c: PRChecks{Total: 3, Passing: 2, Failing: 1}, want: CheckConclusionFailure},
		{name: "any pending without failures", c: PRChecks{Total: 3, Passing: 2, Pending: 1}, want: CheckConclusionPending},
		{name: "all skipped", c: PRChecks{Total: 2, Skipped: 2}, want: CheckConclusionSkipped},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.c.OverallConclusion(); got != tt.want {
				t.Fatalf("OverallConclusion() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPullRequestSentinelErrors_AreDistinct(t *testing.T) {
	all := []error{
		ErrPullRequestNotFound,
		ErrPullRequestInvalidNumber,
		ErrPullRequestEmptyBranch,
		ErrPullRequestInvalidState,
	}
	seen := map[string]struct{}{}
	for _, e := range all {
		msg := e.Error()
		if _, dup := seen[msg]; dup {
			t.Fatalf("duplicate sentinel error message: %q", msg)
		}
		seen[msg] = struct{}{}
		if !strings.Contains(msg, "pull request") {
			t.Fatalf("sentinel error %q should mention 'pull request'", msg)
		}
	}
}

func TestSummariseReviewThreads(t *testing.T) {
	tests := []struct {
		name    string
		threads []PRReviewThread
		want    PRComments
	}{
		{name: "none", want: PRComments{}},
		{name: "other unresolved", threads: []PRReviewThread{{Authors: []string{"alice"}}}, want: PRComments{Unresolved: 1, AwaitingViewer: 1}},
		{name: "other resolved", threads: []PRReviewThread{{Resolved: true, Authors: []string{"alice"}}}, want: PRComments{Resolved: 1}},
		{name: "viewer replied last", threads: []PRReviewThread{{Authors: []string{"alice", "me"}}}, want: PRComments{Unresolved: 1}},
		{name: "reply on viewer thread", threads: []PRReviewThread{{Authors: []string{"me", "alice"}}}, want: PRComments{Unresolved: 1, AwaitingViewer: 1}},
		{name: "viewer only", threads: []PRReviewThread{{Authors: []string{"me"}}, {Resolved: true, Authors: []string{"me"}}}, want: PRComments{}},
		{name: "no human authors", threads: []PRReviewThread{{}}, want: PRComments{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SummariseReviewThreads(tt.threads, "me"); got != tt.want {
				t.Fatalf("SummariseReviewThreads() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPullRequest_RepoName_StripsOwner(t *testing.T) {
	pr := PullRequest{Repo: "OutSystems/OutSystems.Signer.Service"}
	if got := pr.RepoName(); got != "OutSystems.Signer.Service" {
		t.Fatalf("RepoName() = %q", got)
	}
}

func TestEligibleForAutoReview(t *testing.T) {
	base := PullRequest{Repo: "org/repo", Number: 7, State: PRStateOpen, Author: "alice"}
	projects := map[string]bool{"repo": true}
	none := map[PullRequestRef]bool{}

	tests := []struct {
		name     string
		pr       PullRequest
		projects map[string]bool
		taken    map[PullRequestRef]bool
		want     bool
	}{
		{name: "open human PR in a registered repo", pr: base, projects: projects, taken: none, want: true},
		{name: "bot author", pr: with(base, func(p *PullRequest) { p.AuthorIsBot = true }), projects: projects, taken: none, want: false},
		{name: "own PR", pr: with(base, func(p *PullRequest) { p.Author = "me" }), projects: projects, taken: none, want: false},
		{name: "draft", pr: with(base, func(p *PullRequest) { p.State = PRStateDraft }), projects: projects, taken: none, want: false},
		{name: "merged", pr: with(base, func(p *PullRequest) { p.State = PRStateMerged }), projects: projects, taken: none, want: false},
		{name: "already reviewed by the viewer", pr: with(base, func(p *PullRequest) { p.ReviewedByViewer = true }), projects: projects, taken: none, want: false},
		{name: "dismissed by the operator", pr: with(base, func(p *PullRequest) { p.Dismissed = true }), projects: projects, taken: none, want: false},
		{name: "repo not registered", pr: base, projects: map[string]bool{}, taken: none, want: false},
		{name: "session already exists", pr: base, projects: projects, taken: map[PullRequestRef]bool{{Repo: "org/repo", Number: 7}: true}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EligibleForAutoReview(tt.pr, "me", tt.projects, tt.taken); got != tt.want {
				t.Fatalf("EligibleForAutoReview() = %v, want %v", got, tt.want)
			}
		})
	}
}

func with(pr PullRequest, mutate func(*PullRequest)) PullRequest {
	mutate(&pr)
	return pr
}

func TestReviewFinished(t *testing.T) {
	review, _ := NewSession("PR #7", uuid.New())
	_ = review.AssignReviewTarget(PullRequestRef{Repo: "o/r", Number: 7})
	plain, _ := NewSession("work", uuid.New())

	tests := []struct {
		name string
		sess Session
		pr   PullRequest
		want bool
	}{
		{name: "review session, merged PR", sess: review, pr: PullRequest{State: PRStateMerged}, want: true},
		{name: "review session, closed PR", sess: review, pr: PullRequest{State: PRStateClosed}, want: true},
		{name: "review session, open PR", sess: review, pr: PullRequest{State: PRStateOpen}, want: false},
		{name: "review session, draft PR", sess: review, pr: PullRequest{State: PRStateDraft}, want: false},
		{name: "ordinary session, merged PR", sess: plain, pr: PullRequest{State: PRStateMerged}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ReviewFinished(tt.sess, tt.pr); got != tt.want {
				t.Fatalf("ReviewFinished() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPullRequest_MergeReadiness(t *testing.T) {
	tests := []struct {
		name     string
		pr       PullRequest
		wantKnow bool
		wantOK   bool
		wantWhy  []string
	}{
		{name: "not fetched", pr: PullRequest{}, wantKnow: false},
		{name: "github still computing", pr: PullRequest{MergeState: PRMergeStateUnknown}, wantKnow: false},
		{name: "clean", pr: PullRequest{MergeState: PRMergeStateClean}, wantKnow: true, wantOK: true},
		{name: "has hooks", pr: PullRequest{MergeState: PRMergeStateHasHooks}, wantKnow: true, wantOK: true},
		{name: "unstable warns about checks", pr: PullRequest{MergeState: PRMergeStateUnstable, Checks: PRChecks{Total: 3, Failing: 2}},
			wantKnow: true, wantOK: true, wantWhy: []string{"2 checks failing"}},
		{name: "draft", pr: PullRequest{MergeState: PRMergeStateDraft}, wantKnow: true, wantWhy: []string{"draft"}},
		{name: "conflicts", pr: PullRequest{MergeState: PRMergeStateDirty}, wantKnow: true, wantWhy: []string{"merge conflicts"}},
		{name: "behind base", pr: PullRequest{MergeState: PRMergeStateBehind, BaseBranch: "main"}, wantKnow: true, wantWhy: []string{"behind main"}},
		{name: "blocked by review and checks", pr: PullRequest{MergeState: PRMergeStateBlocked, ReviewDecision: PRReviewDecisionChangesRequested, Checks: PRChecks{Total: 2, Failing: 1, Pending: 1}},
			wantKnow: true, wantWhy: []string{"changes requested", "1 check failing", "1 check pending"}},
		{name: "blocked waiting for review", pr: PullRequest{MergeState: PRMergeStateBlocked, ReviewDecision: PRReviewDecisionReviewRequired},
			wantKnow: true, wantWhy: []string{"review required"}},
		{name: "blocked for no visible reason", pr: PullRequest{MergeState: PRMergeStateBlocked, ReviewDecision: PRReviewDecisionApproved},
			wantKnow: true, wantWhy: []string{"blocked by branch rules"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.pr.MergeReadiness()
			if got.Known != tt.wantKnow || got.Ready != tt.wantOK {
				t.Fatalf("MergeReadiness() = %+v, want known=%v ready=%v", got, tt.wantKnow, tt.wantOK)
			}
			if strings.Join(got.Reasons, "|") != strings.Join(tt.wantWhy, "|") {
				t.Fatalf("Reasons = %v, want %v", got.Reasons, tt.wantWhy)
			}
		})
	}
}

func TestPullRequest_ViewerVerdict(t *testing.T) {
	tests := []struct {
		name string
		pr   PullRequest
		want PRReviewState
	}{
		{name: "never involved", pr: PullRequest{}, want: ""},
		{name: "requested", pr: PullRequest{ViewerReviewRequested: true}, want: PRReviewStateRequested},
		{name: "approved", pr: PullRequest{ViewerReview: PRReviewStateApproved}, want: PRReviewStateApproved},
		{name: "re-requested after a review", pr: PullRequest{ViewerReview: PRReviewStateCommented, ViewerReviewRequested: true}, want: PRReviewStateRequested},
		{name: "staged review outranks the request", pr: PullRequest{ViewerReviewPending: true, ViewerReviewRequested: true}, want: PRReviewStatePending},
		{name: "latest review is the pending one", pr: PullRequest{ViewerReview: PRReviewStatePending}, want: PRReviewStatePending},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.pr.ViewerVerdict(); got != tt.want {
				t.Fatalf("ViewerVerdict() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPrimaryPullRequest(t *testing.T) {
	pr := func(n int, state PRState) PullRequest { return PullRequest{Number: n, State: state} }
	tests := []struct {
		name string
		prs  []PullRequest
		want int
	}{
		{name: "none", prs: nil, want: 0},
		{name: "one", prs: []PullRequest{pr(1, PRStateMerged)}, want: 1},
		{name: "newest open wins", prs: []PullRequest{pr(1, PRStateOpen), pr(2, PRStateOpen), pr(3, PRStateMerged)}, want: 2},
		{name: "draft counts as open", prs: []PullRequest{pr(1, PRStateOpen), pr(2, PRStateDraft), pr(3, PRStateClosed)}, want: 2},
		{name: "all finished takes the newest", prs: []PullRequest{pr(1, PRStateMerged), pr(2, PRStateClosed)}, want: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PrimaryPullRequest(tt.prs).Number; got != tt.want {
				t.Fatalf("PrimaryPullRequest() = #%d, want #%d", got, tt.want)
			}
		})
	}
}
