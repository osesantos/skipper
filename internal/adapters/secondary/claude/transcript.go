package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"

	"github.com/google/uuid"

	"github.com/osesantos/skipper/internal/core/domain"
)

var _ domain.AgentTranscriptPort = (*TranscriptReader)(nil)

// pullRequestCreate matches a shell command that runs `gh pr create`, not one
// that only mentions it (a grep, an echo).
var pullRequestCreate = regexp.MustCompile(`(?m)(?:^|[;&|(]|\$\()\s*gh\s+pr\s+create\b`)

var pullRequestURL = regexp.MustCompile(`https://github\.com/[\w.-]+/[\w.-]+/pull/\d+`)

func runsPullRequestCreate(cmd string) bool { return pullRequestCreate.MatchString(cmd) }

// TranscriptReader finds the PRs a Claude conversation opened in its JSONL
// transcripts under root (~/.claude/projects). Each file is read from where the
// previous call stopped, so a call costs only what was appended since.
type TranscriptReader struct {
	root   string
	logger *slog.Logger

	mu    sync.Mutex
	files map[string]*transcriptCursor
}

type transcriptCursor struct {
	offset  int64
	pending map[string]bool // tool_use IDs of `gh pr create` calls with no result yet
	urls    []string
}

func NewTranscriptReader(root string, logger *slog.Logger) *TranscriptReader {
	return &TranscriptReader{root: root, logger: logger, files: map[string]*transcriptCursor{}}
}

// CreatedPullRequests reads the conversation's transcript and its subagents'.
// The transcript lives in a folder named after the agent's working directory,
// which is why it is found by glob rather than by path.
func (r *TranscriptReader) CreatedPullRequests(ctx context.Context, conversationID uuid.UUID) ([]string, error) {
	id := conversationID.String()
	mains, err := filepath.Glob(filepath.Join(r.root, "*", id+".jsonl"))
	if err != nil {
		return nil, fmt.Errorf("find transcript %s: %w", id, err)
	}
	subagents, err := filepath.Glob(filepath.Join(r.root, "*", id, "subagents", "*.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("find subagent transcripts %s: %w", id, err)
	}
	return r.read(ctx, append(mains, subagents...))
}

// CreatedPullRequestsIn reads every conversation Claude ran in dir, so a
// conversation started by /clear or a restart is read too.
func (r *TranscriptReader) CreatedPullRequestsIn(ctx context.Context, dir string) ([]string, error) {
	folder := filepath.Join(r.root, projectFolder(dir))
	mains, err := filepath.Glob(filepath.Join(folder, "*.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("find transcripts in %s: %w", dir, err)
	}
	subagents, err := filepath.Glob(filepath.Join(folder, "*", "subagents", "*.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("find subagent transcripts in %s: %w", dir, err)
	}
	return r.read(ctx, append(mains, subagents...))
}

var nonAlphanumeric = regexp.MustCompile(`[^a-zA-Z0-9]`)

// projectFolder is the folder name Claude keeps a working directory's
// transcripts under: every character that is not a letter or digit becomes '-'.
func projectFolder(dir string) string { return nonAlphanumeric.ReplaceAllString(dir, "-") }

func (r *TranscriptReader) read(ctx context.Context, paths []string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var urls []string
	for _, path := range paths {
		cursor, err := r.advance(ctx, path)
		if err != nil {
			return nil, err
		}
		urls = append(urls, cursor.urls...)
	}
	return urls, nil
}

// advance reads the complete lines appended to path since the last call.
func (r *TranscriptReader) advance(ctx context.Context, path string) (*transcriptCursor, error) {
	cursor, ok := r.files[path]
	if !ok {
		cursor = &transcriptCursor{pending: map[string]bool{}}
		r.files[path] = cursor
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open transcript: %w", err)
	}
	defer f.Close()
	if _, err := f.Seek(cursor.offset, io.SeekStart); err != nil {
		return nil, fmt.Errorf("seek transcript: %w", err)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read transcript: %w", err)
	}
	complete := data[:bytes.LastIndexByte(data, '\n')+1]
	for line := range bytes.Lines(complete) {
		r.scanLine(ctx, path, cursor, line)
	}
	cursor.offset += int64(len(complete))
	return cursor, nil
}

type transcriptLine struct {
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type transcriptBlock struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Input struct {
		Command string `json:"command"`
	} `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

// scanLine records a Bash `gh pr create` call, then the PR URL its successful
// result printed last. Lines whose content is plain text are not tool calls.
func (r *TranscriptReader) scanLine(ctx context.Context, path string, cursor *transcriptCursor, line []byte) {
	var l transcriptLine
	if err := json.Unmarshal(line, &l); err != nil {
		r.logger.WarnContext(ctx, "skip unreadable transcript line", "path", path, "err", err)
		return
	}
	var blocks []transcriptBlock
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return
	}
	for _, b := range blocks {
		switch {
		case b.Type == "tool_use" && b.Name == "Bash" && runsPullRequestCreate(b.Input.Command):
			cursor.pending[b.ID] = true
		case b.Type == "tool_result" && cursor.pending[b.ToolUseID]:
			delete(cursor.pending, b.ToolUseID)
			found := pullRequestURL.FindAll(b.Content, -1)
			if b.IsError || len(found) == 0 {
				continue
			}
			if u := string(found[len(found)-1]); !slices.Contains(cursor.urls, u) {
				cursor.urls = append(cursor.urls, u)
			}
		}
	}
}
