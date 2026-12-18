package claude

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"
)

var testConversation = uuid.MustParse("11111111-2222-3333-4444-555555555555")

func transcriptLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// copyFixture puts a testdata file where Claude keeps it under root and returns its path.
func copyFixture(t *testing.T, fixture, dst string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

func mainTranscript(root string) string {
	return filepath.Join(root, "-Users-me-work-api", testConversation.String()+".jsonl")
}

func TestTranscriptReader_CreatedPullRequests_OnlyCreatedOnes(t *testing.T) {
	root := t.TempDir()
	copyFixture(t, "transcript.jsonl", mainTranscript(root))

	got, err := NewTranscriptReader(root, transcriptLogger()).CreatedPullRequests(context.Background(), testConversation)

	if err != nil {
		t.Fatalf("CreatedPullRequests() error = %v", err)
	}
	want := []string{"https://github.com/acme/api/pull/11", "https://github.com/acme/web/pull/42"}
	if !slices.Equal(got, want) {
		t.Fatalf("CreatedPullRequests() = %v, want %v", got, want)
	}
}

func TestTranscriptReader_CreatedPullRequests_IncludesSubagents(t *testing.T) {
	root := t.TempDir()
	copyFixture(t, "transcript.jsonl", mainTranscript(root))
	copyFixture(t, "subagent.jsonl", filepath.Join(root, "-Users-me-work-api", testConversation.String(), "subagents", "agent-a1.jsonl"))

	got, err := NewTranscriptReader(root, transcriptLogger()).CreatedPullRequests(context.Background(), testConversation)

	if err != nil {
		t.Fatalf("CreatedPullRequests() error = %v", err)
	}
	if !slices.Contains(got, "https://github.com/acme/infra/pull/3") || len(got) != 3 {
		t.Fatalf("CreatedPullRequests() = %v, want the subagent's PR too", got)
	}
}

func TestTranscriptReader_CreatedPullRequests_NoTranscript(t *testing.T) {
	got, err := NewTranscriptReader(t.TempDir(), transcriptLogger()).CreatedPullRequests(context.Background(), testConversation)

	if err != nil || len(got) != 0 {
		t.Fatalf("CreatedPullRequests() = %v, %v; want none, nil", got, err)
	}
}

func TestTranscriptReader_CreatedPullRequests_ReadsWhatWasAppended(t *testing.T) {
	root := t.TempDir()
	path := mainTranscript(root)
	copyFixture(t, "subagent.jsonl", path)
	reader := NewTranscriptReader(root, transcriptLogger())
	if _, err := reader.CreatedPullRequests(context.Background(), testConversation); err != nil {
		t.Fatal(err)
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The tool_use lands in one read and its result, first half-written, in later ones.
	_, _ = f.WriteString(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"gh pr create --fill"}}]}}` + "\n" + `{"type":"user","message":{"content":[{"tool_use_id":"t2","type":"tool_result",`)
	got, err := reader.CreatedPullRequests(context.Background(), testConversation)
	if err != nil || len(got) != 1 {
		t.Fatalf("after a half-written line: %v, %v; want only the first PR", got, err)
	}
	_, _ = f.WriteString(`"content":"https://github.com/acme/infra/pull/4"}]}}` + "\n")
	_ = f.Close()

	got, err = reader.CreatedPullRequests(context.Background(), testConversation)
	want := []string{"https://github.com/acme/infra/pull/3", "https://github.com/acme/infra/pull/4"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("CreatedPullRequests() = %v, %v; want %v", got, err, want)
	}
}

func TestRunsPullRequestCreate(t *testing.T) {
	tests := []struct {
		cmd  string
		want bool
	}{
		{"gh pr create --fill", true},
		{"cd /w && gh pr create", true},
		{"make test; gh pr create", true},
		{"cat <<EOF\nx\nEOF\ngh pr create --body-file b", true},
		{"url=$(gh pr create --fill)", true},
		{"rg -l 'gh pr create' .", false},
		{`echo "gh pr create"`, false},
		{"gh pr view 9", false},
	}
	for _, tt := range tests {
		if got := runsPullRequestCreate(tt.cmd); got != tt.want {
			t.Errorf("runsPullRequestCreate(%q) = %v, want %v", tt.cmd, got, tt.want)
		}
	}
}

func TestTranscriptReader_CreatedPullRequestsIn_ReadsEveryConversationOfTheFolder(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "-Users-me--local-share-skipper-worktrees-a1b2")
	copyFixture(t, "transcript.jsonl", filepath.Join(folder, uuid.NewString()+".jsonl"))
	copyFixture(t, "subagent.jsonl", filepath.Join(folder, testConversation.String(), "subagents", "agent-a1.jsonl"))
	copyFixture(t, "subagent.jsonl", filepath.Join(root, "-Users-me-other", testConversation.String()+".jsonl"))

	got, err := NewTranscriptReader(root, transcriptLogger()).CreatedPullRequestsIn(context.Background(), "/Users/me/.local/share/skipper/worktrees/a1b2")

	if err != nil || len(got) != 3 || !slices.Contains(got, "https://github.com/acme/infra/pull/3") {
		t.Fatalf("CreatedPullRequestsIn() = %v, %v; want the folder's two conversations only", got, err)
	}
}

func TestProjectFolder(t *testing.T) {
	if got := projectFolder("/Users/jose.dos.santos/.local/share/overseer/worktrees/a65169fb"); got != "-Users-jose-dos-santos--local-share-overseer-worktrees-a65169fb" {
		t.Fatalf("projectFolder() = %q", got)
	}
}
