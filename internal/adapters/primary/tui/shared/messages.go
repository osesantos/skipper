package shared

import (
	"os/exec"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"

	"github.com/osesantos/skipper/internal/core/domain"
)

// SwarmBootstrappedMsg reports the outcome of briefing a new swarm's agents.
type SwarmBootstrappedMsg struct {
	SessionID uuid.UUID
	Err       error
}

// SessionCreatedMsg reports a newly created session. SwarmGoal is set only for
// swarm sessions and carries the operator's initial prompt through to
// bootstrapping — the goal is not persisted on the Session, it becomes the first
// message on the swarm's board.
type SessionCreatedMsg struct {
	Session   domain.Session
	SwarmGoal string
}

type SessionSelectedMsg struct{ Session domain.Session }

type SessionSelectionClearedMsg struct{}

type SessionsLoadedMsg struct {
	Sessions []domain.Session
	Err      error
}

type SessionReorderedMsg struct {
	Sessions []domain.Session
	FocusID  string
	Err      error
}

type SessionLabelCycledMsg struct {
	Sessions []domain.Session
	FocusID  string
	Err      error
}

type NewSessionPopupCloseMsg struct{}

type SessionCreateErrMsg struct{ Err error }

type SessionAttachReadyMsg struct {
	Command *exec.Cmd
	Err     error
}

type SessionAttachedMsg struct{ Err error }

type AgentEnterSentMsg struct{ Err error }

type PreviewSessionKilledMsg struct{ Err error }

type KillPreviewPopupCloseMsg struct{}

type SessionDeleteRequestedMsg struct{ Session domain.Session }

type SessionDeletedMsg struct{}

type SessionDeleteErrMsg struct{ Err error }

type NewSessionDeletePopupCloseMsg struct{}

type SessionRenameRequestedMsg struct{ Session domain.Session }

type ProjectRenameRequestedMsg struct {
	ProjectID   uuid.UUID
	CurrentName string
}

type SessionRenamedMsg struct{ Session domain.Session }

type SessionRenameErrMsg struct{ Err error }

type ProjectRenamedMsg struct{ Project domain.Project }

type ProjectRenameErrMsg struct{ Err error }

type RenamePopupCloseMsg struct{}

type HelpPopupCloseMsg struct{}

type ProjectsLoadedMsg struct {
	Projects []domain.Project
	Err      error
}

type ProjectRegisteredMsg struct{ Project domain.Project }

type ProjectRegisterErrMsg struct{ Err error }

type JobsTickMsg struct{ JobID string }

type JobsBatchMsg struct{ Cmds []tea.Cmd }

// OmarchyPaletteMsg carries the palette read from the active Omarchy theme; nil when Omarchy is absent.
type OmarchyPaletteMsg struct{ Palette map[string]string }

// PullRequestsLoadedMsg carries one poll of the review inbox. The dashboard
// decides whether to auto-review it (AutoReviewCompletedMsg follows when it does).
type PullRequestsLoadedMsg struct {
	Inbox domain.ReviewInbox
	Err   error
}

// PullRequestsReloadMsg is emitted by the PRs page to poll the review inbox now
// instead of waiting for the next tick.
type PullRequestsReloadMsg struct{}

// PullRequestOpenMsg is emitted by the PRs page when Enter lands on a PR: jump
// to its review session, starting one first when none exists.
type PullRequestOpenMsg struct{ PR domain.PullRequest }

// PullRequestReviewMsg is emitted by the PRs page to start a review session by
// hand, bypassing the auto-review eligibility rules (bots, own PRs, reviewed).
type PullRequestReviewMsg struct{ PR domain.PullRequest }

// PullRequestOpenInBrowserMsg is emitted by the PRs page, or by o on the sessions
// page, to open the PR's GitHub page in the browser.
type PullRequestOpenInBrowserMsg struct{ PR domain.PullRequest }

// PullRequestBrowserOpenedMsg reports the outcome of opening a PR in the browser.
type PullRequestBrowserOpenedMsg struct{ Err error }

// AutoReviewToggleMsg is emitted by the PRs page to flip auto-review on or off
// for the rest of the session; the config value is only the starting point.
type AutoReviewToggleMsg struct{}

// AutoReviewSavedMsg reports whether the toggle was persisted.
type AutoReviewSavedMsg struct{ Err error }

// AutoReviewCompletedMsg reports the review sessions one inbox poll started.
type AutoReviewCompletedMsg struct {
	Created []domain.Session
	Err     error
}

// PullRequestDismissMsg is emitted by the PRs page to toggle a PR's dismissal:
// a dismissed PR is restored, any other one is hidden from the inbox.
type PullRequestDismissMsg struct{ PR domain.PullRequest }

// PullRequestDismissedMsg reports the outcome of a dismissal toggle; Dismissed
// is the state the PR was moved to.
type PullRequestDismissedMsg struct {
	Ref       domain.PullRequestRef
	Dismissed bool
	Err       error
}

// PullRequestDetailsLoadedMsg carries what the PR page shows for one session's
// PR, or why it could not be fetched.
type PullRequestDetailsLoadedMsg struct {
	SessionID uuid.UUID
	Details   domain.PullRequestDetails
	Err       error
}

// PullRequestRefetchMsg is emitted by the PR page (r) to fetch the details again.
type PullRequestRefetchMsg struct{}

// ReviewSessionStartedMsg reports a review session started from the PRs page.
type ReviewSessionStartedMsg struct {
	Session domain.Session
	Err     error
}

// ReviewSessionReapedMsg reports the automatic deletion of a review session whose
// PR was merged or closed.
type ReviewSessionReapedMsg struct {
	Session domain.Session
	Err     error
}

// IssuesLoadedMsg carries one poll of the triage inbox. The dashboard reaps
// finished triage sessions and decides whether to auto-triage it.
type IssuesLoadedMsg struct {
	Inbox domain.TriageInbox
	Err   error
}

// IssuesReloadMsg is emitted by the triage page to poll the triage inbox now
// instead of waiting for the next tick.
type IssuesReloadMsg struct{}

// IssueOpenMsg is emitted by the triage page when Enter lands on an issue: jump
// to its triage session, starting one first when none exists.
type IssueOpenMsg struct{ Issue domain.Issue }

// IssueTriageMsg is emitted by the triage page to start a triage session by
// hand, bypassing the auto-triage eligibility rules (assigned, old, handled).
type IssueTriageMsg struct{ Issue domain.Issue }

// IssueOpenInBrowserMsg is emitted by the triage page to open the issue in the browser.
type IssueOpenInBrowserMsg struct{ Issue domain.Issue }

// IssueBrowserOpenedMsg reports the outcome of opening an issue in the browser.
type IssueBrowserOpenedMsg struct{ Err error }

// IssueDismissMsg is emitted by the triage page to hide an issue from the inbox for good.
type IssueDismissMsg struct{ Issue domain.Issue }

// IssueDismissedMsg reports the outcome of a dismissal.
type IssueDismissedMsg struct {
	Key string
	Err error
}

// AutoTriageToggleMsg is emitted by the triage page to flip auto-triage on or off.
type AutoTriageToggleMsg struct{}

// AutoTriageSavedMsg reports whether the toggle was persisted.
type AutoTriageSavedMsg struct{ Err error }

// AutoTriageCompletedMsg reports the triage sessions one inbox poll started.
type AutoTriageCompletedMsg struct {
	Created []domain.Session
	Err     error
}

// TriageSessionStartedMsg reports a triage session started from the triage page.
type TriageSessionStartedMsg struct {
	Session domain.Session
	Err     error
}

// TriageSessionReapedMsg reports the automatic deletion of a triage session
// whose issue is done.
type TriageSessionReapedMsg struct {
	Session domain.Session
	Err     error
}

// PageCloseMsg asks the dashboard to return to the sessions page.
type PageCloseMsg struct{}

// SessionFocusRequestedMsg moves the session list cursor to the given session
// and selects it, as if the operator had navigated there.
type SessionFocusRequestedMsg struct{ SessionID uuid.UUID }

// PRStatusUpdatedMsg carries every PR of a session; PR is the primary one the
// PR tab, the PR page and the review rules use.
type PRStatusUpdatedMsg struct {
	SessionID uuid.UUID
	PR        domain.PullRequest
	PRs       []domain.PullRequest
	Err       error
}

type AgentStatusesUpdatedMsg struct {
	Statuses map[uuid.UUID]domain.AgentStatus
	Err      error
}

type BranchesLoadedMsg struct {
	ProjectID     uuid.UUID
	Branches      []domain.BranchInfo
	DefaultBranch string
	LoadedAt      time.Time
	Err           error
}

type BranchCacheTickMsg struct{}

type ProjectCurrentBranchLoadedMsg struct {
	ProjectID uuid.UUID
	Branch    string
	Err       error
}

// ProjectDiscoveryCompletedMsg is emitted by the dashboard when the startup
// repo-discovery background job finishes. Count is the number of repositories
// newly registered during the scan. MissingPaths lists every configured
// discovery path that does not exist on disk; an empty slice means all paths
// were accessible.
type ProjectDiscoveryCompletedMsg struct {
	Count        int
	MissingPaths []string
	Err          error
}

// --- First Mate chat panel messages ---

// MateTogglePanelMsg is emitted when the user presses ctrl+o. The
// dashboard uses it to flip chatPanelVisible and resize child panels.
type MateTogglePanelMsg struct{}

// MateSubmitMsg is emitted by the chat panel when the user presses Enter.
// The dashboard receives it, attaches a live session context snapshot, and
// fires the MateService.Chat command. Keeping the service call in the
// dashboard ensures it always reads from the current cachedSessions rather
// than from a stale closure captured at panel construction time.
type MateSubmitMsg struct {
	UserMessage string
}

// MateChatResponseMsg carries the result of a completed Chat call from
// the MateService. The mate panel appends Text to history and, when
// Action is non-nil, asks the dashboard to open the confirmation popup.
type MateChatResponseMsg struct {
	Text   string
	Action *domain.MateAction
	Err    error
}

// MateConfirmActionMsg is emitted by the confirmation popup when the user
// presses y/Enter. The dashboard forwards it to the session service as a
// SendAgentPrompt call.
type MateConfirmActionMsg struct {
	Action domain.MateAction
}

// MateCancelActionMsg is emitted by the confirmation popup when the user
// presses Esc/n. The dashboard closes the popup without sending anything.
type MateCancelActionMsg struct{}

// MatePromptSentMsg is emitted after SendAgentPrompt completes. The
// mate panel uses it to append a system note to the chat history.
type MatePromptSentMsg struct {
	SessionName string
	Err         error
}

// MateCommandMsg is emitted by the chat panel when the user submits a
// line that starts with '/'. The dashboard parses the raw text, resolves
// session names against cachedSessions, and executes the command without
// calling the LLM.
type MateCommandMsg struct {
	Raw string
}

// MateCommandResultMsg carries the outcome of an operator command back
// to the chat panel, which renders it as a dimmed system message.
type MateCommandResultMsg struct {
	Text    string
	IsError bool
}

