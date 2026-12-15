package github

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/osesantos/skipper/internal/core/domain"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("readFixture(%q) error = %v", name, err)
	}
	return data
}

type fakeCommander struct {
	stdout []byte
	stderr []byte
	err    error
	calls  []fakeCall
	// outputs, when set, are returned one per call in order, before stdout.
	outputs [][]byte
}

type fakeCall struct {
	dir  string
	args []string
}

func (f *fakeCommander) Run(_ context.Context, dir string, args ...string) ([]byte, []byte, error) {
	f.calls = append(f.calls, fakeCall{dir: dir, args: args})
	if len(f.outputs) > 0 {
		out := f.outputs[0]
		f.outputs = f.outputs[1:]
		return out, f.stderr, f.err
	}
	return f.stdout, f.stderr, f.err
}

func TestAdapter_GetForBranch_OpenPRWithGreenCI_ParsesAllFields(t *testing.T) {
	cmd := &fakeCommander{stdout: readFixture(t, "pr_open_success.json")}
	adapter := NewWithCommander(cmd, testLogger())

	pr, err := adapter.GetForBranch(context.Background(), "/repo", "feature/background-jobs")
	if err != nil {
		t.Fatalf("GetForBranch() error = %v", err)
	}
	if pr.Number != 42 {
		t.Fatalf("Number = %d, want 42", pr.Number)
	}
	if pr.Title != "Add background-jobs framework" {
		t.Fatalf("Title = %q", pr.Title)
	}
	if pr.State != domain.PRStateOpen {
		t.Fatalf("State = %q, want OPEN", pr.State)
	}
	if pr.URL != "https://github.com/dnlopes/overseer/pull/42" {
		t.Fatalf("URL = %q", pr.URL)
	}
	if pr.Branch != "feature/background-jobs" {
		t.Fatalf("Branch = %q", pr.Branch)
	}
	if pr.Author != "david.lopes" {
		t.Fatalf("Author = %q", pr.Author)
	}
	if pr.Stats != (domain.PRStats{Additions: 320, Deletions: 18, ChangedFiles: 12}) {
		t.Fatalf("Stats = %+v", pr.Stats)
	}
	if pr.Checks.Total != 3 || pr.Checks.Passing != 3 {
		t.Fatalf("Checks = %+v, want 3 total / 3 passing", pr.Checks)
	}
	if pr.Checks.OverallConclusion() != domain.CheckConclusionSuccess {
		t.Fatalf("OverallConclusion = %q, want SUCCESS", pr.Checks.OverallConclusion())
	}
	if pr.Body != "Adds the jobs framework.\n" || pr.BaseBranch != "main" {
		t.Fatalf("Body = %q, BaseBranch = %q", pr.Body, pr.BaseBranch)
	}
	if want := []string{"feature", "semver-minor"}; !slices.Equal(pr.Labels, want) {
		t.Fatalf("Labels = %v, want %v", pr.Labels, want)
	}
}

func TestAdapter_GetForBranch_PassesCorrectArgsToGH(t *testing.T) {
	cmd := &fakeCommander{stdout: readFixture(t, "pr_open_success.json")}
	adapter := NewWithCommander(cmd, testLogger())

	_, err := adapter.GetForBranch(context.Background(), "/repo/path", "branch-x")
	if err != nil {
		t.Fatalf("GetForBranch() error = %v", err)
	}
	if len(cmd.calls) != 2 {
		t.Fatalf("commander called %d times, want 2 (pr view + review threads)", len(cmd.calls))
	}
	if got := cmd.calls[1].args[:2]; got[0] != "api" || got[1] != "graphql" {
		t.Fatalf("second call args = %v, want api graphql", cmd.calls[1].args)
	}
	call := cmd.calls[0]
	if call.dir != "/repo/path" {
		t.Fatalf("dir = %q, want /repo/path", call.dir)
	}
	wantArgs := []string{"pr", "view", "branch-x", "--json", prJSONFields}
	if len(call.args) != len(wantArgs) {
		t.Fatalf("args = %v, want %v", call.args, wantArgs)
	}
	for i := range wantArgs {
		if call.args[i] != wantArgs[i] {
			t.Fatalf("args[%d] = %q, want %q", i, call.args[i], wantArgs[i])
		}
	}
}

func TestAdapter_GetForBranch_FailingAndPendingChecks_SummarisedCorrectly(t *testing.T) {
	cmd := &fakeCommander{stdout: readFixture(t, "pr_open_failing_ci.json")}
	adapter := NewWithCommander(cmd, testLogger())

	pr, err := adapter.GetForBranch(context.Background(), "/repo", "fix/flaky")
	if err != nil {
		t.Fatalf("GetForBranch() error = %v", err)
	}
	if pr.Checks.Total != 3 || pr.Checks.Passing != 1 || pr.Checks.Failing != 1 || pr.Checks.Pending != 1 {
		t.Fatalf("Checks = %+v, want total=3 passing=1 failing=1 pending=1", pr.Checks)
	}
	if pr.Checks.OverallConclusion() != domain.CheckConclusionFailure {
		t.Fatalf("OverallConclusion = %q, want FAILURE", pr.Checks.OverallConclusion())
	}
}

func TestAdapter_GetForBranch_MergedPRNoChecks_StateMappedAndChecksEmpty(t *testing.T) {
	cmd := &fakeCommander{stdout: readFixture(t, "pr_merged_no_checks.json")}
	adapter := NewWithCommander(cmd, testLogger())

	pr, err := adapter.GetForBranch(context.Background(), "/repo", "scaffold")
	if err != nil {
		t.Fatalf("GetForBranch() error = %v", err)
	}
	if pr.State != domain.PRStateMerged {
		t.Fatalf("State = %q, want MERGED", pr.State)
	}
	if pr.Checks.Total != 0 {
		t.Fatalf("Checks.Total = %d, want 0", pr.Checks.Total)
	}
}

func TestAdapter_GetForBranch_GHReportsNoPR_ReturnsSentinelNotFound(t *testing.T) {
	cmd := &fakeCommander{
		stderr: []byte("no pull requests found for branch \"missing\"\n"),
		err:    errors.New("exit status 1"),
	}
	adapter := NewWithCommander(cmd, testLogger())

	_, err := adapter.GetForBranch(context.Background(), "/repo", "missing")
	if !errors.Is(err, domain.ErrPullRequestNotFound) {
		t.Fatalf("error = %v, want ErrPullRequestNotFound", err)
	}
}

func TestAdapter_GetForBranch_GHFails_WrappedError(t *testing.T) {
	cmd := &fakeCommander{
		stderr: []byte("error connecting to github.com"),
		err:    errors.New("exit status 1"),
	}
	adapter := NewWithCommander(cmd, testLogger())

	_, err := adapter.GetForBranch(context.Background(), "/repo", "branch")
	if err == nil {
		t.Fatal("error = nil, want wrapped error")
	}
	if errors.Is(err, domain.ErrPullRequestNotFound) {
		t.Fatal("unexpected ErrPullRequestNotFound for a generic gh failure")
	}
}

func TestAdapter_GetForBranch_MalformedJSON_ReturnsError(t *testing.T) {
	cmd := &fakeCommander{stdout: []byte("not json")}
	adapter := NewWithCommander(cmd, testLogger())

	_, err := adapter.GetForBranch(context.Background(), "/repo", "branch")
	if err == nil {
		t.Fatal("error = nil, want decode error")
	}
}

func TestAdapter_GetForBranch_UnknownState_ReturnsError(t *testing.T) {
	cmd := &fakeCommander{stdout: []byte(`{"number":1,"title":"t","state":"QUEUED","headRefName":"b","statusCheckRollup":[]}`)}
	adapter := NewWithCommander(cmd, testLogger())

	_, err := adapter.GetForBranch(context.Background(), "/repo", "b")
	if err == nil {
		t.Fatal("error = nil, want unknown state error")
	}
}

func TestAdapter_GetForBranch_DraftPR_StateMappedToDraft(t *testing.T) {
	cmd := &fakeCommander{stdout: readFixture(t, "pr_open_draft.json")}
	adapter := NewWithCommander(cmd, testLogger())

	pr, err := adapter.GetForBranch(context.Background(), "/repo", "feature/draft-panel")
	if err != nil {
		t.Fatalf("GetForBranch() error = %v", err)
	}
	if pr.State != domain.PRStateDraft {
		t.Fatalf("State = %q, want DRAFT", pr.State)
	}
}

func TestAdapter_New_ProductionConstructor_UsesRealCommander(t *testing.T) {
	a := New(testLogger())
	if a == nil {
		t.Fatal("New() returned nil")
	}
	if a.cmd == nil {
		t.Fatal("New() left commander nil")
	}
}

var _ domain.PullRequestPort = (*Adapter)(nil)

func TestWithReviewStatus_DropsBotsAndAppliesViewerRule(t *testing.T) {
	got, err := withReviewStatus(readFixture(t, "review_threads.json"), domain.PullRequest{Number: 42})
	if err != nil {
		t.Fatalf("withReviewStatus() error = %v", err)
	}
	if want := (domain.PRComments{Resolved: 2, Unresolved: 3, AwaitingViewer: 2}); got.Comments != want {
		t.Fatalf("Comments = %+v, want %+v", got.Comments, want)
	}
}

func TestWithReviewStatus_ReadsMergeStateAndViewerReview(t *testing.T) {
	got, err := withReviewStatus(readFixture(t, "review_threads.json"), domain.PullRequest{Number: 42})
	if err != nil {
		t.Fatalf("withReviewStatus() error = %v", err)
	}
	if got.ReviewDecision != domain.PRReviewDecisionChangesRequested || got.MergeState != domain.PRMergeStateBlocked ||
		got.ViewerReview != domain.PRReviewStateCommented || !got.ViewerReviewRequested || !got.ViewerReviewPending {
		t.Fatalf("withReviewStatus() = decision %q merge %q viewer %q requested %v pending %v",
			got.ReviewDecision, got.MergeState, got.ViewerReview, got.ViewerReviewRequested, got.ViewerReviewPending)
	}
}

func TestWithReviewStatus_NeverReviewed_LeavesViewerFieldsEmpty(t *testing.T) {
	data := []byte(`{"data":{"viewer":{"login":"me"},"repository":{"pullRequest":{"viewerLatestReview":null,"viewerLatestReviewRequest":null,"pendingReviews":{"totalCount":0}}}}}`)
	got, err := withReviewStatus(data, domain.PullRequest{Number: 42})
	if err != nil {
		t.Fatalf("withReviewStatus() error = %v", err)
	}
	if got.ViewerReview != "" || got.ViewerReviewRequested || got.ViewerReviewPending {
		t.Fatalf("withReviewStatus() viewer %q requested %v pending %v, want all empty", got.ViewerReview, got.ViewerReviewRequested, got.ViewerReviewPending)
	}
}

func TestWithReviewStatus_MalformedJSON_ReturnsError(t *testing.T) {
	if _, err := withReviewStatus([]byte("{nope"), domain.PullRequest{}); err == nil {
		t.Fatal("withReviewStatus() error = nil, want decode error")
	}
}

func TestOwnerRepoFromURL(t *testing.T) {
	tests := []struct {
		url, owner, repo string
		wantErr          bool
	}{
		{url: "https://github.com/dnlopes/overseer/pull/42", owner: "dnlopes", repo: "overseer"},
		{url: "https://github.com/", wantErr: true},
		{url: "", wantErr: true},
	}
	for _, tt := range tests {
		owner, repo, err := ownerRepoFromURL(tt.url)
		if (err != nil) != tt.wantErr || owner != tt.owner || repo != tt.repo {
			t.Errorf("ownerRepoFromURL(%q) = %q, %q, %v", tt.url, owner, repo, err)
		}
	}
}

func TestAdapter_GetForBranch_ReviewThreadsFail_StillReturnsPR(t *testing.T) {
	cmd := &scriptedCommander{outputs: []fakeOutput{
		{stdout: readFixture(t, "pr_open_success.json")},
		{err: errors.New("graphql down")},
	}}
	pr, err := NewWithCommander(cmd, testLogger()).GetForBranch(context.Background(), "/repo", "b")
	if err != nil {
		t.Fatalf("GetForBranch() error = %v, want nil", err)
	}
	if pr.Number != 42 || pr.Comments.Total() != 0 {
		t.Fatalf("GetForBranch() = #%d comments %+v, want #42 with no comments", pr.Number, pr.Comments)
	}
}

func TestAdapter_GetForBranch_OpenPR_PopulatesComments(t *testing.T) {
	cmd := &scriptedCommander{outputs: []fakeOutput{
		{stdout: readFixture(t, "pr_open_success.json")},
		{stdout: readFixture(t, "review_threads.json")},
	}}
	pr, err := NewWithCommander(cmd, testLogger()).GetForBranch(context.Background(), "/repo", "b")
	if err != nil {
		t.Fatalf("GetForBranch() error = %v", err)
	}
	if want := (domain.PRComments{Resolved: 2, Unresolved: 3, AwaitingViewer: 2}); pr.Comments != want {
		t.Fatalf("Comments = %+v, want %+v", pr.Comments, want)
	}
}

type fakeOutput struct {
	stdout []byte
	stderr []byte
	err    error
}

type scriptedCommander struct {
	outputs []fakeOutput
	n       int
}

func (s *scriptedCommander) Run(context.Context, string, ...string) ([]byte, []byte, error) {
	out := s.outputs[s.n]
	s.n++
	return out.stdout, out.stderr, out.err
}

func TestAdapter_ListRequestedReviews_ParsesInboxForTheViewer(t *testing.T) {
	cmd := &fakeCommander{outputs: [][]byte{[]byte("osesantos\n"), readFixture(t, "search_requested_reviews.json"), emptySearch}}
	adapter := NewWithCommander(cmd, testLogger())

	inbox, err := adapter.ListRequestedReviews(context.Background())
	if err != nil {
		t.Fatalf("ListRequestedReviews() error = %v", err)
	}
	if inbox.Viewer != "osesantos" {
		t.Fatalf("Viewer = %q", inbox.Viewer)
	}
	if len(cmd.calls) != 3 || cmd.calls[1].dir != "" {
		t.Fatalf("calls = %+v, want a login lookup then two repo-independent searches", cmd.calls)
	}
	if !strings.Contains(strings.Join(cmd.calls[1].args, " "), "review-requested:osesantos") {
		t.Fatalf("search args = %v, want the viewer login in the query", cmd.calls[1].args)
	}
	if len(inbox.PullRequests) != 3 {
		t.Fatalf("PullRequests = %d, want 3", len(inbox.PullRequests))
	}

	bot := inbox.PullRequests[0]
	if !bot.AuthorIsBot || bot.Author != "dependabot" || bot.Repo != "OutSystems/OutSystems.ExternalLibraries.SDK.FileStorage" {
		t.Fatalf("bot PR = %+v", bot)
	}
	if bot.Checks != (domain.PRChecks{Total: 1, Pending: 1}) {
		t.Fatalf("bot Checks = %+v", bot.Checks)
	}
	if bot.CreatedAt.IsZero() || bot.UpdatedAt.IsZero() {
		t.Fatalf("bot timestamps not parsed: %+v", bot)
	}

	human := inbox.PullRequests[1]
	if human.AuthorIsBot || human.ReviewedByViewer || human.ViewerReviewPending || human.State != domain.PRStateOpen || human.Number != 92 {
		t.Fatalf("human PR = %+v", human)
	}
	if human.Checks.Total != 0 {
		t.Fatalf("human Checks = %+v, want none for a null rollup", human.Checks)
	}

	reviewed := inbox.PullRequests[2]
	if !reviewed.ReviewedByViewer || !reviewed.ViewerReviewPending || reviewed.State != domain.PRStateDraft {
		t.Fatalf("reviewed PR = %+v", reviewed)
	}
}

var emptySearch = []byte(`{"data":{"search":{"issueCount":0,"nodes":[]}}}`)

func TestAdapter_ListRequestedReviews_KeepsPullRequestsTheViewerAlreadyReviewed(t *testing.T) {
	reviewed := []byte(`{"data":{"search":{"issueCount":1,"nodes":[{"number":1259,"title":"t","url":"u","state":"OPEN","headRefName":"b",
		"author":{"login":"alice","__typename":"User"},"repository":{"nameWithOwner":"OutSystems/TimerManager"},
		"reviews":{"nodes":[{"author":{"login":"osesantos"},"state":"APPROVED"}]}}]}}}`)
	cmd := &fakeCommander{outputs: [][]byte{[]byte("osesantos"), readFixture(t, "search_requested_reviews.json"), reviewed}}

	inbox, err := NewWithCommander(cmd, testLogger()).ListRequestedReviews(context.Background())
	if err != nil {
		t.Fatalf("ListRequestedReviews() error = %v", err)
	}
	if q := strings.Join(cmd.calls[2].args, " "); !strings.Contains(q, "reviewed-by:osesantos -review-requested:osesantos -author:osesantos") {
		t.Fatalf("second search args = %v, want the viewer's reviewed PRs without the requested ones", cmd.calls[2].args)
	}
	if len(inbox.PullRequests) != 4 {
		t.Fatalf("PullRequests = %d, want the 3 requested plus the 1 reviewed", len(inbox.PullRequests))
	}
	if pr := inbox.PullRequests[3]; pr.Number != 1259 || !pr.ReviewedByViewer {
		t.Fatalf("reviewed PR = %+v, want #1259 marked as reviewed by the viewer", pr)
	}
}

func TestAdapter_ListRequestedReviews_LoginFailure_IsAnError(t *testing.T) {
	cmd := &fakeCommander{err: errors.New("boom"), stderr: []byte("not logged in")}
	adapter := NewWithCommander(cmd, testLogger())

	if _, err := adapter.ListRequestedReviews(context.Background()); err == nil {
		t.Fatal("ListRequestedReviews() error = nil, want an error")
	}
}

func TestAdapter_ListRequestedReviews_RetriesAnEmptyPage(t *testing.T) {
	empty := []byte(`{"data":{"search":{"issueCount":0,"nodes":[]}}}`)
	cmd := &fakeCommander{outputs: [][]byte{[]byte("osesantos"), empty, readFixture(t, "search_requested_reviews.json"), empty}}
	adapter := NewWithCommander(cmd, testLogger())

	inbox, err := adapter.ListRequestedReviews(context.Background())
	if err != nil {
		t.Fatalf("ListRequestedReviews() error = %v", err)
	}
	if len(inbox.PullRequests) != 3 || len(cmd.calls) != 4 {
		t.Fatalf("got %d PRs after %d calls, want 3 PRs after a login lookup, a retried search and the reviewed search", len(inbox.PullRequests), len(cmd.calls))
	}
}

func TestAdapter_ListRequestedReviews_RetriesAServerError(t *testing.T) {
	cmd := &scriptedCommander{outputs: []fakeOutput{
		{stdout: []byte("osesantos")},
		{err: errors.New("exit status 1"), stderr: []byte("gh: HTTP 504")},
		{stdout: readFixture(t, "search_requested_reviews.json")},
		{stdout: emptySearch},
	}}
	adapter := NewWithCommander(cmd, testLogger())

	inbox, err := adapter.ListRequestedReviews(context.Background())
	if err != nil {
		t.Fatalf("ListRequestedReviews() error = %v", err)
	}
	if len(inbox.PullRequests) != 3 || cmd.n != 4 {
		t.Fatalf("got %d PRs after %d calls, want 3 PRs after a login lookup, a retried search and the reviewed search", len(inbox.PullRequests), cmd.n)
	}
}

func TestAdapter_ListRequestedReviews_ClientErrorIsNotRetried(t *testing.T) {
	cmd := &scriptedCommander{outputs: []fakeOutput{
		{stdout: []byte("osesantos")},
		{err: errors.New("exit status 1"), stderr: []byte("gh: HTTP 401")},
	}}
	adapter := NewWithCommander(cmd, testLogger())

	if _, err := adapter.ListRequestedReviews(context.Background()); err == nil || cmd.n != 2 {
		t.Fatalf("err = %v after %d calls, want an error after one search", err, cmd.n)
	}
}

func TestAdapter_ListRequestedReviews_GivesUpAfterLastServerError(t *testing.T) {
	outputs := []fakeOutput{{stdout: []byte("osesantos")}}
	for range searchRetries {
		outputs = append(outputs, fakeOutput{err: errors.New("exit status 1"), stderr: []byte("gh: HTTP 504")})
	}
	cmd := &scriptedCommander{outputs: outputs}
	adapter := NewWithCommander(cmd, testLogger())

	if _, err := adapter.ListRequestedReviews(context.Background()); err == nil || cmd.n != 1+searchRetries {
		t.Fatalf("err = %v after %d calls, want an error after %d searches", err, cmd.n, searchRetries)
	}
}

func TestAdapter_ListRequestedReviews_AcceptsEmptyAfterLastRetry(t *testing.T) {
	cmd := &fakeCommander{outputs: [][]byte{[]byte("osesantos")}, stdout: []byte(`{"data":{"search":{"issueCount":0,"nodes":[]}}}`)}
	adapter := NewWithCommander(cmd, testLogger())

	inbox, err := adapter.ListRequestedReviews(context.Background())
	if err != nil {
		t.Fatalf("ListRequestedReviews() error = %v", err)
	}
	if len(inbox.PullRequests) != 0 || len(cmd.calls) != 2+searchRetries {
		t.Fatalf("got %d PRs after %d calls, want none after %d requested searches and one reviewed search", len(inbox.PullRequests), len(cmd.calls), searchRetries)
	}
}

func TestAdapter_OpenInBrowser_UsesGhWebFlag(t *testing.T) {
	cmd := &fakeCommander{}
	adapter := NewWithCommander(cmd, testLogger())

	if err := adapter.OpenInBrowser(context.Background(), "https://github.com/o/r/pull/7"); err != nil {
		t.Fatalf("OpenInBrowser() error = %v", err)
	}
	if len(cmd.calls) != 1 || strings.Join(cmd.calls[0].args, " ") != "pr view https://github.com/o/r/pull/7 --web" {
		t.Fatalf("calls = %+v", cmd.calls)
	}
}

func detailsCommander(t *testing.T) *fakeCommander {
	t.Helper()
	return &fakeCommander{outputs: [][]byte{
		readFixture(t, "pr_details.json"),
		readFixture(t, "pr_details.diff"),
		readFixture(t, "pr_details_graphql.json"),
	}}
}

func TestAdapter_GetDetails_ParsesFilesDiffConversationAndThreads(t *testing.T) {
	d, err := NewWithCommander(detailsCommander(t), testLogger()).GetDetails(context.Background(), "/repo", "535")
	if err != nil {
		t.Fatalf("GetDetails() error = %v", err)
	}
	if d.PullRequest.Number != 535 || d.PullRequest.BaseBranch != "main" || !strings.Contains(d.PullRequest.Body, "cron schedules") {
		t.Fatalf("PullRequest = %+v", d.PullRequest)
	}
	if d.PullRequest.MergeState != domain.PRMergeStateBlocked || d.PullRequest.ReviewDecision != domain.PRReviewDecisionChangesRequested {
		t.Fatalf("merge state = %q, review decision = %q", d.PullRequest.MergeState, d.PullRequest.ReviewDecision)
	}
	// Reviewers: latest review per person first, then the outstanding requests (teams by slug).
	wantReviewers := []domain.PRReviewer{
		{Login: "bob", State: domain.PRReviewStateChangesRequested},
		{Login: "me", State: domain.PRReviewStateApproved},
		{Login: "carol", State: domain.PRReviewStateRequested},
		{Login: "core", State: domain.PRReviewStateRequested},
	}
	if !slices.Equal(d.PullRequest.Reviewers, wantReviewers) {
		t.Fatalf("Reviewers = %+v, want %+v", d.PullRequest.Reviewers, wantReviewers)
	}
	if len(d.Files) != 3 || d.Files[0].Path != "ARCHITECTURE.md" || d.Files[0].Additions != 15 || d.Files[0].Deletions != 9 {
		t.Fatalf("Files = %+v", d.Files)
	}
	if !strings.HasPrefix(d.Diff, "diff --git") || strings.Count(d.Diff, "\ndiff --git") != 1 {
		t.Fatalf("Diff = %q", d.Diff[:min(len(d.Diff), 80)])
	}
	// Conversation: 2 issue comments + the 1 review with a body, oldest first; bots kept and flagged.
	if len(d.Conversation) != 3 {
		t.Fatalf("Conversation = %+v, want 3 entries", d.Conversation)
	}
	if c := d.Conversation[0]; c.Author != "dependabot" || !c.AuthorIsBot {
		t.Fatalf("Conversation[0] = %+v, want the bot comment first", c)
	}
	if c := d.Conversation[1]; c.Author != "bob" || c.ReviewState != "COMMENTED" {
		t.Fatalf("Conversation[1] = %+v, want bob's review", c)
	}
	if c := d.Conversation[2]; c.Author != "ana" || c.ReviewState != "" {
		t.Fatalf("Conversation[2] = %+v, want ana's comment", c)
	}
	if len(d.Threads) != 2 {
		t.Fatalf("Threads = %+v, want 2", d.Threads)
	}
	if th := d.Threads[0]; !th.Resolved || !th.Outdated || th.Path != "src/Scheduler.cs" || th.Line != 0 || len(th.Comments) != 2 {
		t.Fatalf("Threads[0] = %+v", th)
	}
	if th := d.Threads[1]; th.Resolved || th.Path != "src/Worker.cs" || th.Line != 40 || th.Comments[0].Body == "" || !strings.HasPrefix(th.DiffHunk, "@@") {
		t.Fatalf("Threads[1] = %+v", th)
	}
	// Authors keeps the summary rule: bots excluded.
	if want := []string{"bob"}; !slices.Equal(d.Threads[1].Authors, want) {
		t.Fatalf("Threads[1].Authors = %v, want %v", d.Threads[1].Authors, want)
	}
	if !d.Threads[1].Comments[1].AuthorIsBot {
		t.Fatalf("Threads[1].Comments[1] = %+v, want AuthorIsBot", d.Threads[1].Comments[1])
	}
}

func TestAdapter_GetDetails_PassesNumberAndRepoPathToGH(t *testing.T) {
	cmd := detailsCommander(t)
	if _, err := NewWithCommander(cmd, testLogger()).GetDetails(context.Background(), "/repo/path", "535"); err != nil {
		t.Fatalf("GetDetails() error = %v", err)
	}
	if len(cmd.calls) != 3 {
		t.Fatalf("commander called %d times, want 3 (pr view, pr diff, graphql)", len(cmd.calls))
	}
	for i, call := range cmd.calls {
		if call.dir != "/repo/path" {
			t.Fatalf("call %d dir = %q, want /repo/path", i, call.dir)
		}
	}
	if got := strings.Join(cmd.calls[0].args, " "); got != "pr view 535 --json "+prDetailsJSONFields {
		t.Fatalf("pr view args = %q", got)
	}
	if got := strings.Join(cmd.calls[1].args, " "); got != "pr diff 535" {
		t.Fatalf("pr diff args = %q", got)
	}
	if got := strings.Join(cmd.calls[2].args, " "); !strings.Contains(got, "owner=acme") || !strings.Contains(got, "repo=scheduler") || !strings.Contains(got, "number=535") {
		t.Fatalf("graphql args = %q", got)
	}
}

func TestAdapter_GetDetails_GraphQLFails_StillReturnsDetails(t *testing.T) {
	cmd := &scriptedCommander{outputs: []fakeOutput{
		{stdout: readFixture(t, "pr_details.json")},
		{stdout: readFixture(t, "pr_details.diff")},
		{err: errors.New("graphql down")},
	}}
	d, err := NewWithCommander(cmd, testLogger()).GetDetails(context.Background(), "/repo", "535")
	if err != nil {
		t.Fatalf("GetDetails() error = %v, want nil", err)
	}
	if len(d.Files) != 3 || d.Diff == "" || len(d.Threads) != 0 || len(d.Conversation) != 0 {
		t.Fatalf("GetDetails() = files %d diff %d threads %d conversation %d", len(d.Files), len(d.Diff), len(d.Threads), len(d.Conversation))
	}
}

func TestAdapter_GetDetails_DiffFails_IsAnError(t *testing.T) {
	cmd := &scriptedCommander{outputs: []fakeOutput{
		{stdout: readFixture(t, "pr_details.json")},
		{stderr: []byte("HTTP 502"), err: errors.New("exit 1")},
	}}
	if _, err := NewWithCommander(cmd, testLogger()).GetDetails(context.Background(), "/repo", "535"); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("GetDetails() error = %v, want the gh stderr wrapped", err)
	}
}

func TestParseGHJSON_RepoComesFromTheURL(t *testing.T) {
	pr, err := parseGHJSON([]byte(`{"number":7,"title":"t","state":"OPEN","headRefName":"b","url":"https://github.com/acme/scheduler/pull/7"}`))
	if err != nil {
		t.Fatalf("parseGHJSON() error = %v", err)
	}
	if pr.Repo != "acme/scheduler" {
		t.Fatalf("Repo = %q, want acme/scheduler", pr.Repo)
	}
}
