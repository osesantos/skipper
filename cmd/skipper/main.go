package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"

	"github.com/osesantos/skipper/internal/adapters/primary/boardhttp"
	"github.com/osesantos/skipper/internal/adapters/primary/tui/dashboard"
	"github.com/osesantos/skipper/internal/adapters/primary/tui/jobs"
	"github.com/osesantos/skipper/internal/adapters/primary/tui/shared"
	"github.com/osesantos/skipper/internal/adapters/primary/tui/styles"
	"github.com/osesantos/skipper/internal/adapters/secondary/agentstatus/claudecode"
	"github.com/osesantos/skipper/internal/adapters/secondary/agentstatus/opencode"
	agentstatusregistry "github.com/osesantos/skipper/internal/adapters/secondary/agentstatus/registry"
	claudeadapter "github.com/osesantos/skipper/internal/adapters/secondary/claude"
	"github.com/osesantos/skipper/internal/adapters/secondary/git"
	githubcli "github.com/osesantos/skipper/internal/adapters/secondary/github"
	jiraadapter "github.com/osesantos/skipper/internal/adapters/secondary/jira"
	"github.com/osesantos/skipper/internal/adapters/secondary/storage"
	"github.com/osesantos/skipper/internal/adapters/secondary/swarmboard"
	"github.com/osesantos/skipper/internal/adapters/secondary/tmux"
	"github.com/osesantos/skipper/internal/core/domain"
	"github.com/osesantos/skipper/internal/core/service"
	"github.com/osesantos/skipper/internal/shared/config"
	"github.com/osesantos/skipper/internal/shared/logger"
	"github.com/osesantos/skipper/internal/shared/omarchy"
	"github.com/osesantos/skipper/internal/shared/paths"
)

const pullRequestRefreshInterval = time.Minute

// pullRequestPollTimeout bounds one inbox poll, retries included.
const pullRequestPollTimeout = time.Minute

// triagePollTimeout bounds one triage poll: a search plus one view per ticket.
const triagePollTimeout = time.Minute

// boardShutdownTimeout bounds how long we wait for in-flight agent requests to
// drain when the TUI exits.
const boardShutdownTimeout = 5 * time.Second

func main() {
	cfg, err := config.Load(paths.ConfigFile())
	if err != nil {
		fmt.Fprintf(os.Stderr, "skipper: load config: %v\n", err)
		os.Exit(1)
	}

	resolver := paths.NewResolver(cfg.Storage.DataDir)

	log, logCloser, err := logger.New(resolver.LogFile(), cfg.Logging.Level)
	if err != nil {
		fmt.Fprintf(os.Stderr, "skipper: initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer logCloser.Close()

	launchers, err := cfg.DomainLaunchers()
	if err != nil {
		log.Error("resolve launchers", "error", err)
		os.Exit(1)
	}
	var defaultLauncher domain.Launcher
	if len(launchers) > 0 {
		defaultLauncher = launchers[0]
	}

	labels, err := cfg.DomainLabels()
	if err != nil {
		log.Error("resolve labels", "error", err)
		os.Exit(1)
	}

	store, err := storage.New(resolver.DataFile(), log)
	if err != nil {
		log.Error("initialize storage", "error", err)
		os.Exit(1)
	}

	tmuxAdapter, err := tmux.New(log)
	if err != nil {
		log.Error("initialize tmux", "error", err)
		os.Exit(1)
	}
	if err := tmuxAdapter.EnsureExtendedKeys(context.Background()); err != nil {
		log.Warn("tmux: could not enable extended-keys", "error", err)
	}
	if err := tmuxAdapter.EnsureMouseMode(context.Background()); err != nil {
		log.Warn("tmux: could not enable mouse mode", "error", err)
	}

	gitAdapter, err := git.New(log)
	if err != nil {
		log.Error("initialize git", "error", err)
		os.Exit(1)
	}

	githubAdapter := githubcli.New(log)

	swarmBoard := swarmboard.New(resolver, log)

	transcripts := claudeadapter.NewTranscriptReader(claudeProjectsDir(), log)

	sessionSvc := service.NewSessionService(store.Sessions(), store.Projects(), tmuxAdapter, gitAdapter, swarmBoard, store.Reviews(), store.Triage(), transcripts, resolver, defaultLauncher, cfg.EditorCommand, log)
	projectSvc := service.NewProjectService(store.Projects(), gitAdapter, log)
	prSvc := service.NewPullRequestService(githubAdapter, store.Reviews(), log)
	autoReview, err := prSvc.ResolveAutoReview(context.Background(), service.ResolveAutoReviewRequest{Default: cfg.PullRequests.AutoReview})
	if err != nil {
		log.Error("resolve auto-review toggle", "error", err)
		os.Exit(1)
	}
	issueSvc := service.NewIssueService(jiraadapter.New(log), store.Triage(), log)
	autoTriage, err := issueSvc.ResolveAutoTriage(context.Background(), service.ResolveAutoTriageRequest{Default: cfg.Triage.AutoTriage})
	if err != nil {
		log.Error("resolve auto-triage toggle", "error", err)
		os.Exit(1)
	}
	swarmSvc := service.NewSwarmService(swarmBoard, swarmBoard, store.Sessions(), tmuxAdapter, resolver, cfg.Swarm.MaxMessagesPerSession, log)

	// The board server is what lets the agent processes talk to each other. It
	// binds loopback only; boardURL is empty when swarm mode is off, which is the
	// signal the TUI uses to refuse swarm session creation.
	var boardURL string
	if cfg.Swarm.Enabled {
		boardServer := boardhttp.New(swarmSvc, log)
		boardURL, err = boardServer.Start(cfg.Swarm.BoardAddr)
		if err != nil {
			log.Error("start swarm board server", "error", err)
			os.Exit(1)
		}
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), boardShutdownTimeout)
			defer cancel()
			if err := boardServer.Shutdown(shutdownCtx); err != nil {
				log.Warn("swarm board server shutdown", "error", err)
			}
		}()
	}

	// First Mate (optional: gracefully disabled when claude is not on PATH).
	var mateSvc *service.MateService
	claudeAgent, err := claudeadapter.New(log)
	if err != nil {
		log.Warn("first mate disabled: claude binary not found", "error", err)
	} else {
		mateSvc = service.NewMateService(claudeAgent, log)
	}

	agentStatusRegistry := agentstatusregistry.New()
	agentStatusRegistry.Register(claudecode.NewPaneDetector(tmuxAdapter))
	agentStatusRegistry.Register(opencode.NewPaneDetector(tmuxAdapter))
	agentStatusSvc := service.NewAgentStatusService(store.Sessions(), tmuxAdapter, agentStatusRegistry, log)

	prJob := buildPullRequestJob(sessionSvc, projectSvc, prSvc)
	schedulerJobs := []jobs.Job{
		prJob,
		buildPullRequestReviewJob(prSvc, cfg.PullRequests.PollInterval),
		buildTriagePollJob(issueSvc, sessionSvc, cfg.Triage.JQL, cfg.Triage.PollInterval),
	}
	if cfg.AgentStatus.Enabled {
		schedulerJobs = append(schedulerJobs, buildAgentStatusJob(agentStatusSvc, cfg.AgentStatus.RefreshInterval))
	}
	if cfg.Swarm.Enabled {
		schedulerJobs = append(schedulerJobs, buildSwarmNudgeJob(swarmSvc, cfg.Swarm.NudgeDebounce))
	}
	scheduler := jobs.New(schedulerJobs...)

	previewRefresh, err := cfg.PreviewRefreshDuration()
	if err != nil {
		log.Error("resolve preview refresh interval", "error", err)
		os.Exit(1)
	}

	discoveryPaths, err := cfg.ExpandedDiscoveryPaths()
	if err != nil {
		log.Warn("could not resolve project discovery paths, skipping autodiscovery", "error", err)
		discoveryPaths = nil
	}

	s := styles.NewWithTheme(cfg.Theme, cfg.DisableEmoji)
	dash := dashboard.New(s, *sessionSvc, *projectSvc, *prSvc, *issueSvc, mateSvc, swarmSvc, scheduler, launchers, labels, cfg.Dashboard.MinWidth, cfg.Dashboard.MinHeight, previewRefresh, discoveryPaths, boardURL, cfg.Swarm.MaxAgents, dashboard.ReviewOptions{
		Command:    cfg.PullRequests.ReviewCommand,
		AutoReview: autoReview.On,
		MaxPerPoll: cfg.PullRequests.MaxPerPoll,
	}, dashboard.TriageOptions{
		Commands:    cfg.Triage.Launchers(),
		ProjectName: cfg.Triage.ProjectName,
		AutoTriage:  autoTriage.On,
		MaxPerPoll:  cfg.Triage.MaxPerPoll,
		MaxAge:      cfg.Triage.MaxAge,
	})
	if styles.FollowsOmarchy(cfg.Theme) {
		dash = dash.WithThemeWatch(omarchy.Watch(omarchy.Dir()))
	}
	p := tea.NewProgram(altScreenModel{inner: dash})

	if _, err := p.Run(); err != nil {
		log.Error("run tui", "error", err)
		os.Exit(1)
	}
}

func buildPullRequestJob(
	sessionSvc *service.SessionService,
	projectSvc *service.ProjectService,
	prSvc *service.PullRequestService,
) jobs.Job {
	return jobs.Job{
		ID:       "pr-status-refresh",
		Interval: pullRequestRefreshInterval,
		Run: func() tea.Cmd {
			return shared.Request(
				func(ctx context.Context) (pollData, error) {
					sessionsResp, err := sessionSvc.List(ctx, service.ListSessionsRequest{})
					if err != nil {
						return pollData{}, fmt.Errorf("list sessions: %w", err)
					}
					projectsResp, err := projectSvc.List(ctx, service.ListProjectsRequest{})
					if err != nil {
						return pollData{}, fmt.Errorf("list projects: %w", err)
					}
					return pollData{Sessions: sessionsResp.Sessions, Projects: projectsResp.Projects}, nil
				},
				func(data pollData, err error) tea.Msg {
					if err != nil {
						return nil
					}
					return shared.JobsBatchMsg{Cmds: fanOutPRFetches(sessionSvc, prSvc, data)}
				},
			)
		},
	}
}

// buildPullRequestReviewJob polls the review inbox; the dashboard decides whether
// to auto-review it, because that switch can be flipped from the :prs page.
func buildPullRequestReviewJob(prSvc *service.PullRequestService, interval time.Duration) jobs.Job {
	return jobs.Job{
		ID:       dashboard.PullRequestInboxJobID,
		Interval: interval,
		Run: func() tea.Cmd {
			return shared.RequestWithTimeout(pullRequestPollTimeout,
				func(ctx context.Context) (service.ListRequestedReviewsResponse, error) {
					return prSvc.ListRequestedReviews(ctx, service.ListRequestedReviewsRequest{})
				},
				func(resp service.ListRequestedReviewsResponse, err error) tea.Msg {
					return shared.PullRequestsLoadedMsg{Inbox: resp.Inbox, Err: err}
				},
			)
		},
	}
}

// buildTriagePollJob polls the triage inbox, plus the issues triage sessions
// still track, so the dashboard can reap finished triages and auto-triage new ones.
func buildTriagePollJob(issueSvc *service.IssueService, sessionSvc *service.SessionService, jql string, interval time.Duration) jobs.Job {
	return jobs.Job{
		ID:       dashboard.TriageInboxJobID,
		Interval: interval,
		Run: func() tea.Cmd {
			return shared.RequestWithTimeout(triagePollTimeout,
				func(ctx context.Context) (service.ListTriageInboxResponse, error) {
					sessions, err := sessionSvc.List(ctx, service.ListSessionsRequest{})
					if err != nil {
						return service.ListTriageInboxResponse{}, fmt.Errorf("list sessions: %w", err)
					}
					var tracked []string
					for _, sess := range sessions.Sessions {
						if sess.IsTriage() {
							tracked = append(tracked, sess.TriageIssue)
						}
					}
					return issueSvc.ListTriageInbox(ctx, service.ListTriageInboxRequest{Query: jql, TrackedKeys: tracked})
				},
				func(resp service.ListTriageInboxResponse, err error) tea.Msg {
					return shared.IssuesLoadedMsg{Inbox: resp.Inbox, Err: err}
				},
			)
		},
	}
}

// buildSwarmNudgeJob drives the swarm heartbeat. Agent CLIs do not loop, so a
// post from one agent would otherwise sit unread; this job periodically pokes
// every agent whose board has moved. The interval doubles as the debounce
// window: a burst of posts inside one tick costs a single round of pokes.
func buildSwarmNudgeJob(svc *service.SwarmService, interval time.Duration) jobs.Job {
	return jobs.Job{
		ID:       "swarm-nudge-flush",
		Interval: interval,
		Run: func() tea.Cmd {
			return shared.Request(
				func(ctx context.Context) (service.FlushSwarmNudgesResponse, error) {
					// Submitting freshly typed briefings comes first: a new swarm's
					// agents are still starting up when they are briefed, so the
					// Enter that submits their prompt has to be retried here.
					if _, err := svc.SubmitBriefings(ctx, service.SubmitSwarmBriefingsRequest{}); err != nil {
						return service.FlushSwarmNudgesResponse{}, err
					}
					return svc.FlushNudges(ctx, service.FlushSwarmNudgesRequest{})
				},
				func(_ service.FlushSwarmNudgesResponse, _ error) tea.Msg {
					// Nothing for the UI to react to: failures are logged in the
					// service, per-agent, so one dead pane stays visible without
					// interrupting the operator.
					return nil
				},
			)
		},
	}
}

func buildAgentStatusJob(svc *service.AgentStatusService, interval time.Duration) jobs.Job {
	return jobs.Job{
		ID:       "agent-status-refresh",
		Interval: interval,
		Run: func() tea.Cmd {
			return shared.Request(
				func(ctx context.Context) (service.PollAllAgentStatusesResponse, error) {
					return svc.PollAll(ctx, service.PollAllAgentStatusesRequest{})
				},
				func(resp service.PollAllAgentStatusesResponse, err error) tea.Msg {
					return shared.AgentStatusesUpdatedMsg{Statuses: resp.Statuses, Err: err}
				},
			)
		},
	}
}

type pollData struct {
	Sessions []domain.Session
	Projects []domain.Project
}

func fanOutPRFetches(sessionSvc *service.SessionService, prSvc *service.PullRequestService, data pollData) []tea.Cmd {
	projectByID := make(map[uuid.UUID]domain.Project, len(data.Projects))
	for _, p := range data.Projects {
		projectByID[p.ID] = p
	}
	cmds := make([]tea.Cmd, 0, len(data.Sessions))
	for _, sess := range data.Sessions {
		project, ok := projectByID[sess.ProjectID]
		if !ok {
			continue
		}
		cmds = append(cmds, shared.Request(
			func(ctx context.Context) ([]domain.PullRequest, error) {
				return sessionPullRequests(ctx, sessionSvc, prSvc, sess, project)
			},
			func(prs []domain.PullRequest, err error) tea.Msg {
				return shared.PRStatusUpdatedMsg{SessionID: sess.ID, PR: domain.PrimaryPullRequest(prs), PRs: prs, Err: err}
			},
		))
	}
	return cmds
}

// sessionPullRequests fetches the PRs a session's agents opened. A review
// session only ever shows the PR it reviews; a session with none saved falls
// back to a single lookup by selector.
func sessionPullRequests(ctx context.Context, sessionSvc *service.SessionService, prSvc *service.PullRequestService, sess domain.Session, project domain.Project) ([]domain.PullRequest, error) {
	var urls []string
	if !sess.IsReview() {
		tracked, err := sessionSvc.TrackPullRequests(ctx, service.TrackPullRequestsRequest{SessionID: sess.ID})
		if err != nil {
			return nil, err
		}
		urls = tracked.URLs
	}
	if len(urls) == 0 {
		selector, err := pullRequestSelector(ctx, sessionSvc, sess, project)
		if err != nil {
			return nil, err
		}
		resp, err := prSvc.GetForBranch(ctx, service.GetPullRequestForBranchRequest{RepoPath: project.Path, Branch: selector})
		if err != nil {
			return nil, err
		}
		return []domain.PullRequest{resp.PullRequest}, nil
	}
	prs := make([]domain.PullRequest, 0, len(urls))
	for _, url := range urls {
		resp, err := prSvc.GetByURL(ctx, service.GetPullRequestByURLRequest{RepoPath: project.Path, URL: url})
		if err != nil {
			return nil, err
		}
		prs = append(prs, resp.PullRequest)
	}
	return prs, nil
}

// pullRequestSelector picks what `gh pr view` is asked for: the PR number for a
// review session (its worktree is a detached head, so there is no branch to
// resolve), otherwise the branch of the session's own worktree. A project
// session has none: its checkout's branch belongs to every session in the project.
func pullRequestSelector(ctx context.Context, sessionSvc *service.SessionService, sess domain.Session, project domain.Project) (string, error) {
	if sess.IsReview() {
		return strconv.Itoa(sess.ReviewPR.Number), nil
	}
	if !sess.HasWorktree() {
		return "", domain.ErrPullRequestNotFound
	}
	rb, err := sessionSvc.ReviewBranch(ctx, service.ReviewBranchRequest{Session: sess, Project: project})
	if err != nil {
		return "", err
	}
	if rb.Branch == "" {
		return "", domain.ErrPullRequestNotFound
	}
	return rb.Branch, nil
}

// claudeProjectsDir is where Claude Code keeps its conversation transcripts.
func claudeProjectsDir() string {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return filepath.Join(dir, "projects")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude", "projects")
}

type altScreenModel struct {
	inner tea.Model
}

func (m altScreenModel) Init() tea.Cmd {
	return m.inner.Init()
}

func (m altScreenModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	inner, cmd := m.inner.Update(msg)
	m.inner = inner
	return m, cmd
}

func (m altScreenModel) View() tea.View {
	v := m.inner.View()
	v.AltScreen = true
	return v
}
