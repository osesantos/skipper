package session

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/osesantos/skipper/internal/adapters/primary/tui/shared"
	"github.com/osesantos/skipper/internal/adapters/primary/tui/styles"
	"github.com/osesantos/skipper/internal/adapters/secondary/swarmboard"
	"github.com/osesantos/skipper/internal/core/domain"
	"github.com/osesantos/skipper/internal/core/service"
	"github.com/osesantos/skipper/internal/shared/paths"
	"github.com/osesantos/skipper/internal/testutil"
	"github.com/osesantos/skipper/internal/testutil/mocks"
)

func TestModel_SessionsLoadedRendersProjectTree(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)
	beta := testutil.MakeSession("beta", skipperID)

	updated, cmd := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha, beta}})

	if cmd == nil {
		t.Fatalf("Update() command = nil, want initial selection command")
	}
	msg, ok := cmd().(shared.SessionSelectedMsg)
	if !ok {
		t.Fatalf("initial selection msg type = %T, want shared.SessionSelectedMsg", cmd())
	}
	if msg.Session.ID != alpha.ID {
		t.Fatalf("initial SessionSelectedMsg.Session.ID = %v, want %v", msg.Session.ID, alpha.ID)
	}
	view := updated.(Model).View().Content
	for _, want := range []string{"▼ skipper", "alpha", "beta"} {
		if !strings.Contains(view, want) {
			t.Fatalf("View() missing %q: %q", want, view)
		}
	}
}

func TestModel_ReviewSessionsRenderBelowADivider(t *testing.T) {
	projectID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{projectID: "signer"})
	model.SetSize(80, 20)
	review := testutil.MakeSession("PR #92 feat: thing", projectID)
	_ = review.AssignReviewTarget(domain.PullRequestRef{Repo: "o/signer", Number: 92})
	mine := testutil.MakeSession("alpha", projectID)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{review, mine}})
	view := ansi.Strip(updated.(Model).View().Content)

	alpha, divider, pr := strings.Index(view, "alpha"), strings.Index(view, "── PR reviews"), strings.Index(view, "PR #92")
	if alpha < 0 || divider < 0 || pr < 0 || !(alpha < divider && divider < pr) {
		t.Fatalf("want alpha, then the divider, then the review session:\n%s", view)
	}
	if strings.Count(view, "signer") != 2 {
		t.Fatalf("want the signer group once in each block:\n%s", view)
	}
}

func TestModel_TriageSessionsRenderInTheirOwnBlockBelowReviews(t *testing.T) {
	signerID, vaultID := uuid.New(), uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{signerID: "signer", vaultID: "vault"})
	model.SetSize(80, 20)
	review := testutil.MakeSession("PR #92 feat: thing", signerID)
	_ = review.AssignReviewTarget(domain.PullRequestRef{Repo: "o/signer", Number: 92})
	triaging := testutil.MakeSession("RDODCF-7699 deploy failure", vaultID)
	_ = triaging.AssignTriageTarget("RDODCF-7699")
	mine := testutil.MakeSession("alpha", signerID)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{triaging, review, mine}})
	view := ansi.Strip(updated.(Model).View().Content)

	order := []int{
		strings.Index(view, "alpha"),
		strings.Index(view, "── PR reviews"),
		strings.Index(view, "PR #92"),
		strings.Index(view, "── Triage"),
		strings.Index(view, "RDODCF-7699"),
	}
	for i, pos := range order {
		if pos < 0 || (i > 0 && pos < order[i-1]) {
			t.Fatalf("want alpha, reviews divider, review, triage divider, triage session in that order:\n%s", view)
		}
	}
}

func TestModel_TriageDividerWithoutReviews_StillRenders(t *testing.T) {
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetSize(80, 20)
	triaging := testutil.MakeSession("RDINC-1 alert", uuid.New())
	_ = triaging.AssignTriageTarget("RDINC-1")

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{triaging}})
	view := ansi.Strip(updated.(Model).View().Content)

	if !strings.Contains(view, "── Triage") || strings.Contains(view, "PR reviews") {
		t.Fatalf("want only the triage divider:\n%s", view)
	}
}

func TestModel_NoDividerWithoutReviewSessions(t *testing.T) {
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetSize(80, 20)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{testutil.MakeSession("alpha", uuid.New())}})

	if view := ansi.Strip(updated.(Model).View().Content); strings.Contains(view, "PR reviews") {
		t.Fatalf("divider rendered with no review sessions:\n%s", view)
	}
}

func TestModel_RawGroupingModeRendersSessionsWithoutVirtualRows(t *testing.T) {
	skipperID := uuid.New()
	otherID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper", otherID: "other"})
	model.groupingMode = sessionGroupingNone
	model.SetSize(80, 20)
	alpha := testutil.MakeSession("alpha", skipperID)
	beta := testutil.MakeSession("beta", otherID)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha, beta}})

	view := updated.(Model).View().Content
	if strings.Contains(view, "▼ skipper") || strings.Contains(view, "▼ other") {
		t.Fatalf("View() rendered virtual group rows in raw mode: %q", view)
	}
	for _, want := range []string{"alpha", "beta"} {
		if !strings.Contains(view, want) {
			t.Fatalf("View() missing %q: %q", want, view)
		}
	}
}

func TestModel_SelectionEmitsClearedWhenCursorLandsOnGroup(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})

	updated, cmd := updated.(Model).Update(keyPress("k"))
	if cmd == nil {
		t.Fatalf("Update(k) command = nil, want SessionSelectionClearedMsg when cursor lands on group")
	}
	if _, ok := cmd().(shared.SessionSelectionClearedMsg); !ok {
		t.Fatalf("selection msg type = %T, want shared.SessionSelectionClearedMsg", cmd())
	}

	updated, cmd = updated.(Model).Update(keyPress("j"))
	if cmd == nil {
		t.Fatalf("Update(j) command = nil, want session selection")
	}
	msg, ok := cmd().(shared.SessionSelectedMsg)
	if !ok {
		t.Fatalf("selection msg type = %T, want shared.SessionSelectedMsg", cmd())
	}
	if msg.Session.ID != alpha.ID {
		t.Fatalf("SessionSelectedMsg.Session.ID = %v, want %v", msg.Session.ID, alpha.ID)
	}
}

func TestModel_LoadSessionsUsesRawSessions(t *testing.T) {
	alpha := testutil.MakeSession("alpha", uuid.New())
	svc, repo := newSessionServiceWithRepo(t)
	repo.EXPECT().List(mock.Anything).Return([]domain.Session{alpha}, nil).Once()
	model := New(styles.New(), svc, domain.DefaultLabels)

	msg := model.loadSessions()().(shared.SessionsLoadedMsg)

	if msg.Err != nil {
		t.Fatalf("loadSessions() err = %v", msg.Err)
	}
	if len(msg.Sessions) != 1 || msg.Sessions[0].ID != alpha.ID {
		t.Fatalf("loadSessions() sessions = %+v, want raw session list", msg.Sessions)
	}
}

func TestModel_GroupRowRendersDifferentlyWhenCursorMovesToIt(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})
	viewSessionFocused := updated.(Model).View().Content

	updated, _ = updated.(Model).Update(keyPress("k"))
	viewGroupFocused := updated.(Model).View().Content

	if viewSessionFocused == viewGroupFocused {
		t.Fatalf("View() did not change when cursor moved from session to group: %q", viewGroupFocused)
	}
}

func TestModel_RenderHasNoNumberPrefix(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})

	view := updated.(Model).View().Content
	if strings.Contains(view, "01.") || strings.Contains(view, "02.") {
		t.Fatalf("View() should not contain number prefixes: %q", view)
	}
}

func TestModel_NextGroupJumpsToNextProject(t *testing.T) {
	skipperID := uuid.New()
	otherID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper", otherID: "other"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)
	beta := testutil.MakeSession("beta", otherID)
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha, beta}})
	updated = navigateToTop(t, updated)

	updated, _ = updated.(Model).Update(keyPress("g"))

	got := updated.(Model).tree.SelectedID()
	if got != "project:"+skipperID.String() {
		t.Fatalf("SelectedID after 'g' = %q, want skipper group id", got)
	}
}

func TestModel_PrevGroupJumpsToPreviousProject(t *testing.T) {
	skipperID := uuid.New()
	otherID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper", otherID: "other"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)
	beta := testutil.MakeSession("beta", otherID)
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha, beta}})

	updated, _ = updated.(Model).Update(keyPress("G"))

	got := updated.(Model).tree.SelectedID()
	if got != "project:"+skipperID.String() {
		t.Fatalf("SelectedID after 'G' from alpha = %q, want skipper group id", got)
	}
}

func TestModel_CtrlDownMovesCursorFiveRows(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	sessions := make([]domain.Session, 0, 10)
	for i := 0; i < 10; i++ {
		sessions = append(sessions, testutil.MakeSession("session-"+string(rune('a'+i)), skipperID))
	}
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: sessions})

	updated, cmd := updated.(Model).Update(tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModCtrl})

	if cmd == nil {
		t.Fatalf("Update(ctrl+down) cmd = nil, want selection emit")
	}
	msg, ok := cmd().(shared.SessionSelectedMsg)
	if !ok {
		t.Fatalf("cmd msg type = %T, want shared.SessionSelectedMsg", cmd())
	}
	wantID := sessions[5].ID
	if msg.Session.ID != wantID {
		t.Fatalf("SessionSelectedMsg.Session.ID = %v, want %v (initial session-a + 5 rows = session-f)", msg.Session.ID, wantID)
	}
}

func TestModel_CtrlUpMovesCursorFiveRowsClampedAtTop(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)
	beta := testutil.MakeSession("beta", skipperID)
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha, beta}})

	updated, _ = updated.(Model).Update(tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModCtrl})

	got := updated.(Model).tree.SelectedID()
	if !strings.HasPrefix(got, "project:") {
		t.Fatalf("SelectedID after ctrl+up from top = %q, want clamped at group row", got)
	}
}

func TestModel_ShiftDownReordersSelectedSession(t *testing.T) {
	skipperID := uuid.New()
	alpha := testutil.MakeSession("alpha", skipperID)
	alpha.Order = 1
	beta := testutil.MakeSession("beta", skipperID)
	beta.Order = 2
	svc, repo := newSessionServiceWithRepo(t)
	repo.EXPECT().Get(mock.Anything, alpha.ID).Return(alpha, nil).Once()
	repo.EXPECT().List(mock.Anything).Return([]domain.Session{alpha, beta}, nil).Twice()
	repo.EXPECT().Save(mock.Anything, mock.Anything).Return(nil).Twice()
	model := New(styles.New(), svc, domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha, beta}})

	_, cmd := updated.(Model).Update(tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift})

	if cmd == nil {
		t.Fatalf("Update(shift+down) cmd = nil, want reorder command")
	}
	msg, ok := cmd().(shared.SessionReorderedMsg)
	if !ok {
		t.Fatalf("cmd msg type = %T, want shared.SessionReorderedMsg", cmd())
	}
	if msg.Err != nil {
		t.Fatalf("SessionReorderedMsg.Err = %v, want nil", msg.Err)
	}
	if msg.FocusID != alpha.ID.String() {
		t.Fatalf("SessionReorderedMsg.FocusID = %q, want %q (the moved session)", msg.FocusID, alpha.ID.String())
	}
}

func TestModel_ShiftDownNoOpOnGroupRow(t *testing.T) {
	skipperID := uuid.New()
	alpha := testutil.MakeSession("alpha", skipperID)
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})
	updated, _ = updated.(Model).Update(keyPress("k"))

	_, cmd := updated.(Model).Update(tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift})

	if cmd != nil {
		t.Fatalf("Update(shift+down) on group row cmd = %#v, want nil", cmd)
	}
}

func TestModel_SessionReorderedMsgRestoresCursorOnMovedSession(t *testing.T) {
	skipperID := uuid.New()
	alpha := testutil.MakeSession("alpha", skipperID)
	alpha.Order = 1
	beta := testutil.MakeSession("beta", skipperID)
	beta.Order = 2
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha, beta}})

	updated, _ = updated.(Model).Update(shared.SessionReorderedMsg{
		Sessions: []domain.Session{beta, alpha},
		FocusID:  beta.ID.String(),
	})

	got := updated.(Model).tree.SelectedID()
	want := "session:" + beta.ID.String()
	if got != want {
		t.Fatalf("SelectedID after reorder = %q, want %q (focused on moved session)", got, want)
	}
}

func navigateToTop(t *testing.T, m tea.Model) tea.Model {
	t.Helper()
	for i := 0; i < 50; i++ {
		next, _ := m.(Model).Update(keyPress("k"))
		if next.(Model).tree.SelectedID() == m.(Model).tree.SelectedID() {
			return next
		}
		m = next
	}
	t.Fatalf("did not reach top after 50 'k' presses")
	return m
}

func TestModel_DKeyEmitsDeleteRequestedForSelectedSession(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})
	_, cmd := updated.(Model).Update(keyPress("d"))

	if cmd == nil {
		t.Fatalf("Update(d) command = nil, want delete-requested emit")
	}
	msg, ok := cmd().(shared.SessionDeleteRequestedMsg)
	if !ok {
		t.Fatalf("Update(d) msg type = %T, want shared.SessionDeleteRequestedMsg", cmd())
	}
	if msg.Session.ID != alpha.ID {
		t.Fatalf("SessionDeleteRequestedMsg.Session.ID = %v, want %v", msg.Session.ID, alpha.ID)
	}
	if msg.Session.Name != "alpha" {
		t.Fatalf("SessionDeleteRequestedMsg.Session.Name = %q, want %q", msg.Session.Name, "alpha")
	}
}

func TestModel_DKeyWithGroupNodeSelected_NoOp(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})
	updated, _ = updated.(Model).Update(keyPress("k"))
	_, cmd := updated.(Model).Update(keyPress("d"))

	if cmd != nil {
		t.Fatalf("Update(d) command = %#v, want nil when group node is selected", cmd)
	}
}

func TestModel_SessionDeletedMsg_TriggersReload(t *testing.T) {
	alpha := testutil.MakeSession("alpha", uuid.New())
	svc, repo := newSessionServiceWithRepo(t)
	repo.EXPECT().List(mock.Anything).Return([]domain.Session{alpha}, nil).Once()
	model := New(styles.New(), svc, domain.DefaultLabels)

	_, cmd := model.Update(shared.SessionDeletedMsg{})

	if cmd == nil {
		t.Fatalf("Update(SessionDeletedMsg) command = nil, want reload command")
	}
	msg, ok := cmd().(shared.SessionsLoadedMsg)
	if !ok {
		t.Fatalf("Reload msg type = %T, want shared.SessionsLoadedMsg", cmd())
	}
	if msg.Err != nil {
		t.Fatalf("Reload SessionsLoadedMsg.Err = %v, want nil", msg.Err)
	}
}

func TestModel_RKeyEmitsSessionRenameRequestedForSelectedSession(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})
	_, cmd := updated.(Model).Update(keyPress("r"))

	if cmd == nil {
		t.Fatalf("Update(R) command = nil, want rename-requested emit")
	}
	msg, ok := cmd().(shared.SessionRenameRequestedMsg)
	if !ok {
		t.Fatalf("Update(R) msg type = %T, want shared.SessionRenameRequestedMsg", cmd())
	}
	if msg.Session.ID != alpha.ID {
		t.Fatalf("SessionRenameRequestedMsg.Session.ID = %v, want %v", msg.Session.ID, alpha.ID)
	}
	if msg.Session.Name != "alpha" {
		t.Fatalf("SessionRenameRequestedMsg.Session.Name = %q, want %q", msg.Session.Name, "alpha")
	}
}

func TestModel_RKeyEmitsProjectRenameRequestedForSelectedGroup(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})
	updated, _ = updated.(Model).Update(keyPress("k"))
	_, cmd := updated.(Model).Update(keyPress("r"))

	if cmd == nil {
		t.Fatalf("Update(R) command = nil, want project-rename-requested emit")
	}
	msg, ok := cmd().(shared.ProjectRenameRequestedMsg)
	if !ok {
		t.Fatalf("Update(R) msg type = %T, want shared.ProjectRenameRequestedMsg", cmd())
	}
	if msg.ProjectID != skipperID {
		t.Fatalf("ProjectRenameRequestedMsg.ProjectID = %v, want %v", msg.ProjectID, skipperID)
	}
	if msg.CurrentName != "skipper" {
		t.Fatalf("ProjectRenameRequestedMsg.CurrentName = %q, want %q", msg.CurrentName, "skipper")
	}
}

func TestModel_SessionRenamedMsg_TriggersReload(t *testing.T) {
	alpha := testutil.MakeSession("alpha", uuid.New())
	svc, repo := newSessionServiceWithRepo(t)
	repo.EXPECT().List(mock.Anything).Return([]domain.Session{alpha}, nil).Once()
	model := New(styles.New(), svc, domain.DefaultLabels)

	_, cmd := model.Update(shared.SessionRenamedMsg{Session: alpha})

	if cmd == nil {
		t.Fatalf("Update(SessionRenamedMsg) command = nil, want reload command")
	}
	if _, ok := cmd().(shared.SessionsLoadedMsg); !ok {
		t.Fatalf("Reload msg type = %T, want shared.SessionsLoadedMsg", cmd())
	}
}

func newSessionService(t *testing.T) service.SessionService {
	t.Helper()
	svc, _ := newSessionServiceWithRepo(t)
	return svc
}

func newSessionServiceWithRepo(t *testing.T) (service.SessionService, *mocks.MockSessionRepository) {
	t.Helper()
	repo := mocks.NewMockSessionRepository(t)
	projects := mocks.NewMockProjectRepository(t)
	tmux := mocks.NewMockTmuxAdapter(t)
	git := mocks.NewMockGitAdapter(t)
	defaultLauncher, _ := domain.NewLauncher("OpenCode", "opencode", domain.AgentTypeOpenCode)
	return *service.NewSessionService(repo, projects, tmux, git, swarmboard.New(paths.NewResolver(""), slog.Default()), mocks.NewMockReviewSettingsRepository(t), mocks.NewMockTriageSettingsRepository(t), mocks.NewMockAgentTranscriptPort(t), paths.NewResolver(""), defaultLauncher, "nvim", slog.Default()), repo
}

func keyPress(value string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Text: value, Code: []rune(value)[0]}
}

func TestModel_View_RendersUpdatedAtDurationRightAlignedOnEachSessionRow(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)
	alpha.UpdatedAt = time.Now().Add(-3 * time.Hour)
	beta := testutil.MakeSession("beta", skipperID)
	beta.UpdatedAt = time.Now().Add(-2 * 24 * time.Hour)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha, beta}})

	view := ansi.Strip(updated.(Model).View().Content)
	alphaRow := findRow(t, view, "alpha")
	betaRow := findRow(t, view, "beta")

	if !strings.Contains(alphaRow, "3h") {
		t.Errorf("alpha row missing '3h' duration: %q", alphaRow)
	}
	if !strings.Contains(betaRow, "2d") {
		t.Errorf("beta row missing '2d' duration: %q", betaRow)
	}

	if !rowSuffixIs(alphaRow, "3h") {
		t.Errorf("alpha row does not end with '3h' (not right-aligned): %q", alphaRow)
	}
	if !rowSuffixIs(betaRow, "2d") {
		t.Errorf("beta row does not end with '2d' (not right-aligned): %q", betaRow)
	}
}

func TestModel_View_DoesNotRenderDurationOnGroupRows(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.New(), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)
	alpha.UpdatedAt = time.Now().Add(-3 * time.Hour)

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})

	view := ansi.Strip(updated.(Model).View().Content)
	groupRow := findRow(t, view, "skipper")

	if strings.Contains(groupRow, "3h") {
		t.Errorf("group row should not carry a per-session duration label, got: %q", groupRow)
	}
}

func findRow(t *testing.T, view, marker string) string {
	t.Helper()
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, marker) {
			return line
		}
	}
	t.Fatalf("no row contains %q in view:\n%s", marker, view)
	return ""
}

func rowSuffixIs(row, suffix string) bool {
	trimmed := strings.TrimRight(row, " │")
	return strings.HasSuffix(trimmed, suffix)
}

func TestModel_RendersUnknownStatusGlyphBeforeAgentStatusesArrive(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.NewWithTheme("dark", true), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSessionWithWorktree("alpha", skipperID, "/tmp/wt", "branch")

	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})

	view := ansi.Strip(updated.(Model).View().Content)
	alphaRow := findRow(t, view, "alpha")
	if !strings.Contains(alphaRow, "? alpha") {
		t.Errorf("alpha row missing unknown-status glyph '? ': %q", alphaRow)
	}
}

func TestModel_AgentStatusesUpdatedMsg_RendersStatusGlyphPerSession(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.NewWithTheme("dark", true), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	running := testutil.MakeSessionWithWorktree("running-sess", skipperID, "/tmp/wt-a", "branch-a")
	waiting := testutil.MakeSessionWithWorktree("waiting-sess", skipperID, "/tmp/wt-b", "branch-b")
	dead := testutil.MakeSessionWithWorktree("dead-sess", skipperID, "/tmp/wt-c", "branch-c")
	idle := testutil.MakeSessionWithWorktree("idle-sess", skipperID, "/tmp/wt-d", "branch-d")
	publish := testutil.MakeSessionWithWorktree("publish-sess", skipperID, "/tmp/wt-f", "branch-f")
	approved := testutil.MakeSessionWithWorktree("approved-sess", skipperID, "/tmp/wt-g", "branch-g")
	sessions := []domain.Session{running, waiting, dead, idle, publish, approved}
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: sessions})
	statuses := map[uuid.UUID]domain.AgentStatus{
		running.ID:  {Kind: domain.AgentStatusRunning},
		waiting.ID:  {Kind: domain.AgentStatusWaiting},
		dead.ID:     {Kind: domain.AgentStatusDead},
		idle.ID:     {Kind: domain.AgentStatusIdle},
		publish.ID:  {Kind: domain.AgentStatusReviewPending},
		approved.ID: {Kind: domain.AgentStatusReviewApproved},
	}

	updated, _ = updated.(Model).Update(shared.AgentStatusesUpdatedMsg{Statuses: statuses})

	view := ansi.Strip(updated.(Model).View().Content)
	cases := []struct {
		marker string
		glyph  string
	}{
		{"running-sess", "● running-sess"},
		{"waiting-sess", "◐ waiting-sess"},
		{"dead-sess", "■ dead-sess"},
		{"idle-sess", "○ idle-sess"},
		{"publish-sess", "⇡ publish-sess"},
		{"approved-sess", "✓ approved-sess"},
	}
	for _, tc := range cases {
		row := findRow(t, view, tc.marker)
		if !strings.Contains(row, tc.glyph) {
			t.Errorf("%q row missing status glyph %q in: %q", tc.marker, tc.glyph, row)
		}
	}
}

func TestModel_AgentStatusesUpdatedMsg_KeepsLabelBadgeIntact(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.NewWithTheme("dark", true), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSessionWithWorktree("alpha", skipperID, "/tmp/wt", "branch")
	alpha.Label = "WIP"
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})
	updated, _ = updated.(Model).Update(shared.AgentStatusesUpdatedMsg{
		Statuses: map[uuid.UUID]domain.AgentStatus{alpha.ID: {Kind: domain.AgentStatusRunning}},
	})

	view := ansi.Strip(updated.(Model).View().Content)
	alphaRow := findRow(t, view, "alpha")
	if !strings.Contains(alphaRow, "● alpha") {
		t.Errorf("alpha row missing running-status glyph: %q", alphaRow)
	}
	if !strings.Contains(alphaRow, "WIP") {
		t.Errorf("alpha row missing 'WIP' label badge: %q", alphaRow)
	}
}

func TestModel_AgentStatusesUpdatedMsg_DropsUnknownGlyphForMissingStatus(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.NewWithTheme("dark", true), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSessionWithWorktree("alpha", skipperID, "/tmp/wt-a", "branch-a")
	beta := testutil.MakeSessionWithWorktree("beta", skipperID, "/tmp/wt-b", "branch-b")
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha, beta}})

	updated, _ = updated.(Model).Update(shared.AgentStatusesUpdatedMsg{
		Statuses: map[uuid.UUID]domain.AgentStatus{alpha.ID: {Kind: domain.AgentStatusRunning}},
	})

	view := ansi.Strip(updated.(Model).View().Content)
	betaRow := findRow(t, view, "beta")
	if !strings.Contains(betaRow, "? beta") {
		t.Errorf("beta row should fall back to unknown '?' when no status given: %q", betaRow)
	}
}

func TestModel_AgentStatusesUpdatedMsg_ErrorIsIgnored(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.NewWithTheme("dark", true), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	alpha := testutil.MakeSession("alpha", skipperID)
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{alpha}})
	updated, _ = updated.(Model).Update(shared.AgentStatusesUpdatedMsg{
		Statuses: map[uuid.UUID]domain.AgentStatus{alpha.ID: {Kind: domain.AgentStatusRunning}},
	})
	beforeView := ansi.Strip(updated.(Model).View().Content)

	updated, _ = updated.(Model).Update(shared.AgentStatusesUpdatedMsg{
		Statuses: nil,
		Err:      errAgentStatusPoll,
	})

	afterView := ansi.Strip(updated.(Model).View().Content)
	if beforeView != afterView {
		t.Errorf("errored AgentStatusesUpdatedMsg must not overwrite previous statuses\nbefore:\n%s\nafter:\n%s", beforeView, afterView)
	}
}

var errAgentStatusPoll = errPlaceholder("agent status poll failed")

type errPlaceholder string

func (e errPlaceholder) Error() string { return string(e) }

func TestModel_AgentStatusesUpdatedMsg_SelectionWinsOverStatusTint(t *testing.T) {
	skipperID := uuid.New()
	model := New(styles.NewWithTheme("dark", true), newSessionService(t), domain.DefaultLabels)
	model.SetProjectNames(map[uuid.UUID]string{skipperID: "skipper"})
	model.SetSize(80, 20)
	model.SetFocus(true)
	running := testutil.MakeSessionWithWorktree("running-sess", skipperID, "/tmp/wt-a", "branch-a")
	other := testutil.MakeSessionWithWorktree("other-sess", skipperID, "/tmp/wt-b", "branch-b")
	updated, _ := model.Update(shared.SessionsLoadedMsg{Sessions: []domain.Session{running, other}})
	updated, _ = updated.(Model).Update(shared.AgentStatusesUpdatedMsg{
		Statuses: map[uuid.UUID]domain.AgentStatus{
			running.ID: {Kind: domain.AgentStatusRunning},
			other.ID:   {Kind: domain.AgentStatusRunning},
		},
	})

	rawView := updated.(Model).View().Content
	focusedRow := findRow(t, rawView, "running-sess")
	unfocusedRow := findRow(t, rawView, "other-sess")

	selBgSeq := bgColorTriplet(styles.DarkTheme().SelectionBg)
	runBgSeq := bgColorTriplet(styles.DarkTheme().StatusRunningBg)

	if !strings.Contains(focusedRow, selBgSeq) {
		t.Errorf("focused running-sess row should carry SelectionBg %q in ANSI:\n%q", selBgSeq, focusedRow)
	}
	if strings.Contains(focusedRow, runBgSeq) {
		t.Errorf("focused running-sess row must NOT carry StatusRunningBg %q (selection precedence violated):\n%q", runBgSeq, focusedRow)
	}
	if strings.Contains(unfocusedRow, runBgSeq) {
		t.Errorf("unfocused other-sess row must NOT carry StatusRunningBg %q (status tint removed):\n%q", runBgSeq, unfocusedRow)
	}
}

func bgColorTriplet(c interface {
	RGBA() (uint32, uint32, uint32, uint32)
}) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("48;2;%d;%d;%d", r>>8, g>>8, b>>8)
}

func TestRenderSessionNode_LongName_IsCutToOneLineKeepingTheAge(t *testing.T) {
	render := renderSessionNode(styles.New(), nil)
	item := sessionNode{kind: sessionNodeSession, label: "PR #414 chore(RTAFB-9935): bump dependencies and split versions", updatedAt: time.Now().Add(-2 * time.Hour)}

	row := ansi.Strip(render(item, 0, 1, 40, false, false, false))

	if strings.Contains(row, "\n") || ansi.StringWidth(row) > 40 {
		t.Fatalf("row wraps or overflows 40 cells: %q", row)
	}
	if !strings.Contains(row, "…") || !strings.HasSuffix(strings.TrimRight(row, " "), "2h") {
		t.Fatalf("row = %q, want an ellipsised name followed by the age", row)
	}
}
