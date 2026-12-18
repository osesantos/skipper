# Mandatory rules you must follow all the time

1. at the beggining of the session, you MUST load the `bubbletea-designer` and `bubbletea-maintenance` skills. They provide deep context on how to work with the bubbletea framework.

---

# Skipper — Agent Reference

Everything an agent needs to navigate and extend this codebase without breaking its conventions.

---

## Project Overview

Skipper is a terminal-based dashboard for managing AI agent coding sessions. It is a **Bubble Tea v2** TUI application written in Go, following a strict **hexagonal (ports-and-adapters) architecture**.

Key capabilities:
- Create and manage tmux-backed coding sessions per Git project/worktree
- Real-time preview of agent and shell panes
- Pull-request tracking via GitHub CLI
- Agent-status detection (idle / running / waiting / dead) per session
- First Mate chat panel (`ctrl+o`) — an LLM meta-agent (Claude Code) that can control sessions
- Operator slash-commands: `/send`, `/enter`, `/new`, `/delete`, `/list`, `/help`, `/prs`, `/pr`, `/sessions` — also runnable from the k9s-style `:` prompt
- **PR tab and page** — a session with a pull request gets a `PR` tab in the inspector (`p` jumps to it) showing the header and description; Enter on it, or `:pr`, opens a full-screen page with Overview / Diff / Comments sections, vim-style scrolling and a themed diff
- **Triage inbox** — `:triage` lists the team's open RDODCF / RDINC tickets (via `acli`); the `triage-poll` job starts a triage session (project session in the `vault` project + the per-project `triage.commands` launcher) for fresh unassigned tickets
- **Review inbox** — `:prs` lists every open PR with a review requested from the operator, plus the open PRs they already reviewed; the `pr-review-poll` job starts a review session (detached worktree at the PR head + the configured `pullRequests.reviewCommand`) for eligible PRs
- **Swarm sessions** — 2–8 agents on one goal, coordinating through a shared message board served over loopback HTTP; Skipper wakes idle agents via tmux because agent CLIs do not poll

---

## Architecture Rules

These rules are the single source of truth. **ARCH-10 states: Skipper rules supersede generic skill advice.**

### ARCH rules (cross-layer)

| Rule | Summary |
|------|---------|
| **ARCH-01** | Dependencies flow inward only: secondary → service → domain ← primary. Domain has zero imports of services or adapters. |
| **ARCH-02** | Adapters translate; they don't decide. Validation and invariants live in `domain`, not adapters. |
| **ARCH-03** | Service method signatures use domain types or service-local Request/Response structs — never adapter types. |
| **ARCH-04** | Domain defines port interfaces; secondary adapters implement them. `var _ domain.Port = (*Impl)(nil)` in every adapter. |
| **ARCH-05** | Primary adapters (TUI) call services only — never repos or external systems directly. |
| **ARCH-06** | One `<Aggregate>Service` struct per domain aggregate. Methods are use-cases named with verbs. |
| **ARCH-07** | Error wrapping: `fmt.Errorf("context: %w", err)`. `errs.Wrap` is deprecated — do not use in new code. |
| **ARCH-08** | Compile-time interface conformance: `var _ Iface = (*Impl)(nil)` at package level for every port implementation. |
| **ARCH-09** | `*slog.Logger` injected via constructor. Never `log.Print*` or package-level loggers. |
| **ARCH-10** | Skipper rules WIN when they conflict with generic skill advice. |

### SVC rules (service layer)

| Rule | Summary |
|------|---------|
| **SVC-01** | One service struct per aggregate. |
| **SVC-02** | Request/Response structs for every use-case method (not bare parameter lists). |
| **SVC-04** | Wrap errors with `fmt.Errorf("ctx: %w", err)`; return domain sentinel errors unwrapped. |
| **SVC-05** | `*slog.Logger` injected via constructor; log INFO at use-case boundaries, WARN/ERROR on failures. |
| **SVC-06** | Methods named after business operations (`Create`, `Rename`, `Delete`, `List`, `Reorder`). Never `Save`. |

### SEC rules (secondary adapters)

| Rule | Summary |
|------|---------|
| **SEC-01** | One secondary adapter implements exactly one domain port; no domain logic inside. |
| **SEC-02** | All `os.*`, `net.*`, `exec.*` I/O lives in secondary adapters only. |
| **SEC-03** | One Go package per technology: `storage`, `tmux`, `git`, `claude`, `github`. |
| **SEC-04** | Persist via `paths.AtomicWrite` (write-to-tmp + rename). Never `os.WriteFile` on live user data. |
| **SEC-05** | Every persisted file carries a `schemaVersion` field. |
| **SEC-06** | On parse failure rename the file to `<file>.corrupted.<unix-ts>.json`; never delete user data. |

### TUI rules (primary adapter)

| Rule | Summary |
|------|---------|
| **TUI-01** | `components/` exports pure functions returning `string`. No `Init/Update/View` in components. |
| **TUI-02** | Each feature package: `model.go`, `messages.go` (if needed), `bindings.go`, optional `*_form.go`. |
| **TUI-03** | All lipgloss styles from `*styles.Styles` injected into the model. Never `lipgloss.NewStyle()` inside a component or feature model. |
| **TUI-04** | All cross-feature messages live in `internal/adapters/primary/tui/shared/messages.go`. |
| **TUI-05** | Typed messages, one per async result. No generic `EventMsg` with string discriminator. |
| **TUI-06** | Service calls inside `tea.Cmd` closures. Models never call services synchronously in `Update` or `View`. |
| **TUI-09** | Every top-level model handles `tea.WindowSizeMsg` and renders a "too small" message below configured minimum dimensions. |
| **TUI-10** | Theme structs in `styles/theme.go`, palettes in `styles/theme_<name>.go`. Never hard-code colors outside `styles/`. |
| **TUI-11** | Alt-screen via `altScreenModel` wrapper whose `View()` sets `v.AltScreen = true`. The v1 `tea.WithAltScreen()` option does not exist in Bubble Tea v2. |
| **TUI-12** | Key matching via `key.Matches(msg, binding)`. Never compare raw strings like `msg.String() == "enter"`. |
| **TUI-13** | Declare keybindings as `key.Binding` in a per-feature `bindings.go` file. |

---

## Repository Structure

```
skipper/
├── cmd/skipper/           # main.go — wires dependencies, starts tea.Program
├── internal/
│   ├── core/
│   │   ├── domain/        # Domain types, port interfaces, sentinel errors
│   │   └── service/       # Use-case services (SessionService, ProjectService, MateService, …)
│   ├── adapters/
│   │   ├── primary/
│   │   │   ├── boardhttp/  # HTTP board API for swarm agent processes (inbound adapter)
│   │   │   └── tui/       # Bubble Tea TUI (primary adapter)
│   │   │       ├── components/     # Pure rendering functions (TUI-01)
│   │   │       ├── dashboard/      # Root model — wires all panes; root.go, commands.go, bindings.go
│   │   │       ├── inspector/      # Right pane: preview tabs with polling + the swarm Agents Board
│   │   │       ├── jobs/           # Background scheduler (agent-status, PR status, PR inbox, triage inbox, branch cache)
│   │   │       ├── leftpane/       # Left pane: session list + session details
│   │   │       ├── mate/           # First Mate chat panel (model.go, confirm.go, bindings.go)
│   │   │       ├── prs/            # Review inbox page (`:prs`): PRs grouped by repo + review-session column
│   │   │       ├── pullrequest/    # Full-screen PR page (`:pr` / Enter on the PR tab): Overview, themed Diff, Comments
│   │   │       ├── session/        # Session list model + create/delete/rename forms
│   │   │       ├── triage/         # Support ticket inbox page (`:triage`): tickets grouped by Jira project + triage-session column
│   │   │       ├── sessiondetails/ # Session details card (repo, PR, merge verdict, your review)
│   │   │       ├── shared/         # Messages, helpers, emit utilities
│   │   │       └── styles/         # Styles, themes, glyphs
│   │   └── secondary/
│   │       ├── agentstatus/        # Agent-status detectors (claudecode, opencode, registry)
│   │       ├── claude/             # MateAgentPort impl — invokes `claude -p`
│   │       ├── git/                # GitAdapter impl — worktree management
│   │       ├── github/             # GitHub CLI adapter — PR status
│   │       ├── jira/               # Atlassian CLI (acli) adapter — triage inbox
│   │       ├── storage/            # JSON persistence (atomic writes, schema versioning)
│   │       ├── swarmboard/         # JSONL swarm board + bootstrap descriptor writer
│   │       └── tmux/               # TmuxAdapter impl — session create/kill/capture/send-keys
│   ├── shared/
│   │   ├── config/        # YAML config loader
│   │   ├── errs/          # Error helpers (deprecated wrapper — use fmt.Errorf in new code)
│   │   ├── logger/        # slog setup
│   │   └── paths/         # AtomicWrite, OS data-dir resolution
│   └── testutil/          # Golden files, ANSI strip helper, mock factories
├── .claude/
│   └── rules/             # Project rules (ARCH-*, TUI-*, SVC-*, SEC-*) — authoritative
└── AGENTS.md              # This file
```

---

## Key Packages and Their Roles

### `internal/core/domain`
Pure Go structs and interfaces. No I/O. Defines:
- `Session`, `Project`, `Label`, `SwarmMessage`, `Issue` aggregates
- Port interfaces: `SessionRepository`, `TmuxAdapter`, `GitAdapter`, `MateAgentPort`, `SwarmBoardRepository`, `SwarmDescriptorWriter`
- First Mate types (`domain/mate.go`): `MateMessage`, `MateAction`, `MateSessionContext`, `MateResponse`
- Swarm types: `SwarmMessage`, `SwarmRole`, `SwarmDescriptor`; bounds `SwarmMinAgents` / `SwarmMaxAgents`
- `InferAgentType(agentCommand string) AgentType` — maps a legacy session's agent command string to a typed `AgentType` (lives in `domain/agent_type.go`)
- `SwarmAgentAuthor(index int) string` — the canonical board author name for an agent (`agent-3`)
- Sentinel errors: `ErrTmuxSessionNotFound`, `ErrMateAgentNotFound`, `ErrSessionNotASwarm`, `ErrSwarmBoardCapReached`, etc.

**Agent tmux naming lives here and nowhere else.** `Session.AgentTmuxID(index)` returns `<uuid>-agent` for a single-agent session and `<uuid>-agent-<index>` for a swarm; `AgentTmuxIDs()` enumerates all of them. Never concatenate `"-agent"` by hand — that convention used to be duplicated across six call sites and is now centralised.

### `internal/core/service`
Use-case layer. Each file owns one aggregate:
- `session.go` — `SessionService`: Create, Rename, Delete, List, Reorder, AttachAgent, AttachShell, SendAgentPrompt, PreviewSession. Agent-targeting methods take an `AgentIndex` (ignored by single-agent sessions).
- `project.go` — `ProjectService`: Register, Rename, List
- `mate.go` — `MateService`: Chat
- `swarm.go` — `SwarmService`: Post, ListMessages, FlushNudges, Bootstrap
- `issue.go` — `IssueService`: ListTriageInbox, ResolveAutoTriage, SetAutoTriage, Dismiss, OpenInBrowser. `SessionService.CreateForIssue` / `AutoTriageIssues` start the triage sessions

#### Agent panes resume their conversation

tmux panes do not survive a reboot; session rows, worktrees and Claude's transcripts (`~/.claude/projects/<cwd>/<id>.jsonl`) do. A missing agent pane is recreated only on attach (`AttachAgent` → `ensureTmuxSession`), and the rules for *what* it runs live in `domain/agent_resume.go`:

- **New `claude` sessions** start each agent with `--session-id <AgentConversationID(i)>` and persist `ResumableAgents`. The ID is derived from the session ID and the agent's tmux name, so nothing else is stored.
- **Recreate** runs `<launcher> --resume <id> || <launcher>`. `<launcher>` is `AgentCommand` minus one trailing quoted argument, so `--permission-mode auto` is kept and a review or triage prompt is never re-sent. An unquoted trailing prompt is not detected; Skipper never writes one.
- **Older claude sessions** (no `ResumableAgents`) use `--continue` only when they have a worktree. A project session shares its directory with others (`vault` hosts every triage), so it starts as before.
- **The `||` fallback** catches an unknown ID, an empty `--continue` and a cleaned-up transcript (all exit 1). Claude deletes transcripts after `cleanupPeriodDays`, 30 by default.
- OpenCode and unknown agents are untouched.

#### How a session's PRs are found

A session can open several PRs, in any repository, so the PR is not guessed from a branch any more. The per-minute `pr-status-refresh` job (`fanOutPRFetches` in `cmd/skipper/main.go`) asks, per session:

1. **A review session** shows only the PR it reviews (`ReviewPR`, by number).
2. **Saved PRs.** `SessionService.TrackPullRequests` reads Claude transcripts (`claude.TranscriptReader`), subagent transcripts included, and appends new URLs to `Session.PullRequestURLs`. A session with its own worktree reads **every** conversation in the worktree's Claude project folder (`CreatedPullRequestsIn`), because `/clear` or restarting `claude` in the pane starts a conversation under a new ID. A project session shares its folder, so it reads only its agents' own conversations (`AgentConversationID`). Only a Bash `gh pr create` call whose result is not an error counts, and the URL taken is the last one it printed: transcripts are full of PRs the agent merely read. The reader keeps a byte offset per file, so a poll reads only what was appended.
3. **Fallback:** nothing saved and the session has its own worktree → `gh pr view <branch>`. A project session never falls back: its checkout's branch belongs to every session in the project, which is how sessions used to show each other's PR.

Saved PRs are fetched by URL through `PullRequestService.GetByURL`; a merged or closed one is fetched once per run, then answered from memory. `PRStatusUpdatedMsg.PRs` carries all of them and `PR` is `domain.PrimaryPullRequest` (the last open or draft, else the last). Everything that predates the list — the PR tab, the `:pr` page, `o`, review reaping, the 📤/✅ overlay — reads `PR` only; the session details card lists the rest under `Other PRs`. The `:pr` page fetches by URL too, so a primary PR in another repository opens.

Only resumable Claude sessions have a transcript Skipper can find. OpenCode and older Claude sessions rely on the fallback, and a PR opened before a transcript was cleaned up (`cleanupPeriodDays`, 30 by default) is never found.

#### Why `SwarmService` splits posting from nudging

Agent CLIs do not loop — they finish a turn and idle at their prompt — so nothing would ever make agent 3 read what agent 2 wrote. Skipper has to poke them by typing into their tmux panes.

`Post` only records that a nudge is *due*; `FlushNudges` performs it, driven by the `swarm-nudge-flush` scheduler job at `swarm.nudgeDebounce`. That split keeps timing out of the service (so it stays deterministically testable) and coalesces a burst of posts into one round of pokes — the main defence against a swarm nudging itself into an endless conversation. The most recent author is skipped, since they just spoke.

Do **not** reintroduce timers inside the service; the flush interval is the debounce window.

#### Why briefing and submitting are separate

`Bootstrap` types each agent's briefing but deliberately does **not** send Enter. A pane exists milliseconds after creation, so tmux accepts the keystroke — but the agent CLI is still booting and swallows it, leaving the agent holding a prompt it never submitted. That was a real bug: every swarm looked stalled on creation.

`SubmitBriefings` sends the Enter, called by the same flush job, retrying `briefingSubmitAttempts` rounds. Enter is safe to repeat (submits a queued prompt, harmless newline otherwise), which is what makes a blind retry acceptable.

This is deliberately **retry, not readiness detection**. Modelling readiness would mean either importing the `claudecode` patterns into the service (breaks ARCH-01) or extending the status detectors, which currently hardcode pane index 0 and cannot target agent N. If you add per-pane status detection, this is the first thing worth revisiting.

`SessionService.SendAgentEnterAll` is the operator-facing version of the same primitive, exposed as `ctrl+e` (tab-aware) and `/enter <session>`.

#### Board verbosity is a prompt problem, not a validation problem

Left ungoverned, agents write multi-kilobyte essays per post — a real five-agent run averaged ~3KB across 38 posts, which makes the board unreadable at exactly the moment it matters most.

Two levers, and only one of them is the right one:

- **`boardConventions`** in `secondary/swarmboard/board.go` — the posting rules, shipped in the descriptor so an agent can re-read them. This is where to tune verbosity. Its sibling **`boardMethod`** governs *how agents work* rather than how they write it up; keep the two lists separate so it is obvious which you are changing.
- **`swarmContentMaxLen`** (8000) in `domain/swarm.go` is a *sanity guard*, not a style control. Do not lower it to force brevity: a rejected post is work the agent already paid for, and it will just retry.

The rules deliberately target **prose, not evidence**. The tables and held-out numbers inside those long posts are what caught a bad task premise in the run that motivated this; compressing them away would trade the feature's main benefit for a shorter scroll.

Both prompts (`swarmBootstrapPrompt`, `swarmNudgePrompt`) also carry a one-line brevity clause, because agents drift back to essays over a long session. Keep them short — they go through `tmux send-keys`, where a long string is the brittle part. There are length assertions on both.

#### `boardMethod` is derived from measurements, not prompt folklore

Each rule answers something observed on a real run, and the motivating measurement is in a comment beside it. Two worth knowing before you edit them:

- **Falsify-before-posting.** Across two runs, the one where agents attacked their own claims 11 times had 5 reversals; the one where they never did had 10. Pre-testing a claim roughly halves correction churn — this is the highest-value rule in the list.
- **Post a verdict unprompted.** Neither run did. The second run's review artefact exists only because the operator asked for it two thirds of the way in; left alone, a swarm keeps opening findings rather than concluding.

If you add a rule, tie it to something you measured on a board. The failure mode here is accumulating plausible-sounding instructions that dilute the ones that work.

### `internal/adapters/primary/tui/dashboard`
Root Bubble Tea model. Owns:
- All pane layout and sizing (`root.go`)
- All global key bindings (`bindings.go`)
- Operator slash-command execution (`commands.go`)
- Swarm bootstrapping after creation (`root.go`: `bootstrapSwarmCmd`)

#### Key routing — read this before adding a key

**The inspector has no focus model and only receives keys the dashboard explicitly hands it.** `inspector.SetFocus(true)` is never called; the only focused pane is the left one. If you add an inspector key, you must forward it from `handleKey`, the way `tab`, `[` / `]` and `i` already are — otherwise `handleKey` or the left pane will consume it first and your key will appear dead.

Routing order in `Update`, which matters:

1. **Popup gate** — an open popup owns every key.
2. **Capture gate** — `m.inspector.CapturesInput()` (board compose) owns every key except `hardQuitKeyBinding`. This sits ahead of `ctrl+o` and quit on purpose: a half-typed message must not be cut short by a global shortcut.
2b. **Command line gate** — while the `:` prompt is open (`m.cmdlineActive`) it owns every key except `ctrl+c`; Enter runs the line through `executeCommand` (same parser as the chat's `/` commands), Esc discards it. The prompt replaces the help bar at the bottom while open; results land in the gap-line toast when the chat is hidden.
3. `ctrl+o` — toggles the chat panel.
4. **Chat branch** — when the chat is visible, only `hardQuitKeyBinding` quits; arrows pass through to the session list, `tab` to the inspector, everything else to the chat input.
5. `quitKeyBinding` — plain `q` or `ctrl+c`.
5b. On a full-width page `q` returns to the sessions page (`ctrl+c` still quits). `:` opens the command line; then, when a full-width page is open (`pagePRs` or `pageTriage`), every remaining key goes to that page instead of the sessions dashboard.
6. `handleKey`, then fallthrough to the left pane.

`quitKeyBinding` is `q`/`ctrl+c`; `hardQuitKeyBinding` is `ctrl+c` only. The split exists because `q` is a character the user means to type when an input owns the keyboard — matching the combined binding too early is what used to quit the app mid-sentence in the chat panel.

#### Paste is a separate message type

`tea.PasteMsg` is **not** a `tea.KeyPressMsg`. Any `Update` that only switches on key presses silently drops paste — which is exactly why you could not paste into the chat panel or the board's compose line at all. A model with a `textinput` must forward `tea.PasteMsg` explicitly; `textinput` itself knows how to consume it.

Paste is routed in `root.go` *before* the key branch and follows the same ownership rules as typing: the board's compose line first, then the chat panel, otherwise dropped. It must land in **exactly one** input — the fallthrough broadcast would otherwise deliver it to the chat and the board simultaneously when both are open.

### `internal/adapters/primary/tui/mate`
First Mate chat panel model (package `mate`, imported as `mateui`). Handles:
- Auto-detection of Agent mode (`» `) vs Operator mode (`$ `) based on `/` prefix
- Viewport-backed scrollable message history
- Spinner during LLM/command processing
- `MateRoleUser` / `MateRoleAgent` / `MateRoleSystem` message rendering

### `internal/adapters/primary/tui/inspector`
Right-pane preview with generation-counter-based polling (prevents chain doubling on `ForceRefreshMsg`).

Holds **six** views at fixed indexes — `ixAgent`, `ixBoard`, `ixSwarmAgent`, `ixShell`, `ixPullRequest`, `ixEditor` — and renders a subset chosen by `visibleIxs()`:

| Session type | Visible tabs |
|--------------|--------------|
| Ordinary | `Agent` · `Shell` · `PR` (while the session has one) · `Editor` (once revealed) |
| Swarm | `Agents Board` · `Agent N/M` · `Shell` · `PR` (while the session has one) · `Editor` (once revealed) |

Things to know before editing this package:

- `activeIx` indexes `views`, **not** the visible subset. The visible set is no longer a prefix, so anything iterating tabs must walk `visibleIxs()` — a bare `for i := range n` will render the wrong labels.
- `ixEditor` must stay last so `RevealEditorMsg` and the size loop need no knowledge of the swarm tabs.
- The `PR` tab fetches nothing. It renders the `PRStatusUpdatedMsg` the dashboard forwards (and replays from `m.prStatuses` on every `SessionSelectedMsg`), so it costs no extra `gh` call and appears the moment the per-minute status finds a PR. A not-found status hides it; any other error keeps the last known PR. Under the header it shows the merge verdict and the viewer's own review (`components.PullRequestStatusLines`, from `PullRequest.ViewerVerdict`): staged, requested (team requests included, via `viewerLatestReviewRequest`), or their latest approve / changes / comment. The session details block shows the same two facts as `Merge` and `Your review` rows (the merge row is cut to the column, since the `Checks` row already lists the checks). `HasPullRequest()` says whether the tab exists, `ShownPullRequest()` whether it is the active one — Enter dispatches on the latter before `ActivePreviewKind`, which reports no pane for it (so `x` does nothing there).
- `ActivePreviewKind() (service.PreviewKind, int, bool)` is the **only** way to learn what pane the active tab shows. Never map tab *labels* back to a kind: that is exactly how `x` on the Agents Board used to silently kill the shell.
- `CapturesInput()` reports that the board's compose line owns the keyboard; `CanCompose()` reports that the compose key would do something. The dashboard consults both.
- `swarmBoardLoadedMsg` / `swarmBoardPostedMsg` are routed to `ixBoard` explicitly, not to `activeIx`, so the board absorbs the tail of its own polling chain after the user tabs away.

### `internal/adapters/primary/tui/prs`
The review inbox page, opened with `:prs` and closed with Esc or `:sessions`. It renders only from `prs.Data`, which the dashboard rebuilds through `syncPRsPage()` whenever the inbox, sessions, projects or agent statuses change — the page never calls a service. Enter emits `PullRequestOpenMsg` (jump to the review session, starting one when none exists), `r` emits `PullRequestReviewMsg` (start one by hand, bypassing the auto-review eligibility rules). `d` emits `PullRequestDismissMsg`: the PR goes into `ReviewSettings.Dismissed` (`ReviewSettingsRepository`, persisted under `review` in `data.json`) and `PullRequestService.ListRequestedReviews` marks it `Dismissed` on every later poll, so the page hides it and `EligibleForAutoReview` skips it. `d` is a toggle: on a dismissed PR (shown with `h`) the dashboard calls `PullRequestService.Restore` instead, which takes it out of `Dismissed`, so it is listed and auto-review eligible again. `ReviewSettings` also carries `Handled` — PRs whose review session `SessionService.Delete` tore down by hand; the service marks them `ReviewedByViewer` so they stay listed but are never auto-reviewed again — and the persisted `AutoReview` toggle, which `main.go` resolves over the config default at startup. All three exist because the first real run auto-reviewed a PR twice: the toggle was lost on restart and a deleted session made its PR eligible again. `o` emits `PullRequestOpenInBrowserMsg`, served by `gh pr view <url> --web` through the github adapter (SEC-02: no `exec` in the TUI). `a` emits `AutoReviewToggleMsg`: the dashboard owns the switch (`ReviewOptions.AutoReview`, seeded from the persisted toggle or config) and persists each flip through `PullRequestService.SetAutoReview`, which is why the `pr-review-poll` job only *lists* the inbox and the dashboard decides whether to call `AutoReviewPullRequests` on it. `g`/`G` jump to the top/bottom — page-local, because the session list already uses those keys for group navigation. `R` emits `PullRequestsReloadMsg`: the dashboard fires the `pr-review-poll` job once through `jobs.Model.Run` (the timer keeps its cadence), because a request that lands on GitHub otherwise waits up to `pullRequests.pollInterval` to show. Bot-authored and dismissed PRs are hidden by the page itself (count in the header; `h` toggles both, page-local state). `o` on the sessions page emits the same `PullRequestOpenInBrowserMsg` for the selected session's PR, taken from the `pr-status-refresh` result in `prStatuses`. A PR whose repository is not a registered project is marked `no local repo` and cannot be reviewed from here.

#### Auto-review eligibility lives in the domain

`domain.EligibleForAutoReview` is the single rule for the `pr-review-poll` job: open, not draft, not dismissed, human author, not the viewer, repo registered as a project (matched on `Project.Name` == GitHub repo name), no session already carrying that `ReviewPR` ref, and no review by the viewer on GitHub (any state — `ose-pr-review` stages a PENDING review, so a finished review session makes its PR ineligible without any extra bookkeeping). `pullRequests.maxPerPoll` caps how many sessions one poll starts; the first run against a full inbox spreads over several polls on purpose.

Review sessions are ordinary sessions with `ReviewPR` set. The session list shows them below a `── PR reviews` divider row (`sessionNodeDivider`), grouped by project like the operator's own sessions above it; their group IDs carry a `review-project:` prefix so a project with sessions in both blocks stays unique in the tree. They are deleted automatically, worktree included, when the per-minute `pr-status-refresh` job reports their PR as merged or closed (`domain.ReviewFinished`, applied in the dashboard's `PRStatusUpdatedMsg` handler). The inbox poll is deliberately not the signal: a PR also leaves the inbox when the review request is withdrawn. Their worktree is a **detached** checkout of `pull/<n>/head` (`GitAdapter.CreateDetachedWorktree`), so there is no branch to collide with; `fanOutPRFetches` asks `gh pr view` by number for them because `ReviewBranch` sees `HEAD`.

#### 📤 means a staged review is waiting to be submitted

`ose-pr-review` stages a PENDING review and the operator must submit it on GitHub, which is easy to forget once the agent goes 💤. `PullRequest.ViewerReviewPending` comes from the per-minute `pr-status-refresh` poll (`reviewStatusQuery` counts `PENDING` reviews; only their author can see them, so any count is the viewer's). It used to come from the inbox poll, but that runs every `pullRequests.pollInterval` (5 minutes), so the icon was up to 5 minutes late both ways. The inbox query still reads it for the `:prs` page.

`domain.WithReviewStates` lays `AgentStatusReviewPending` (📤) or `AgentStatusReviewApproved` (✅, the viewer approved and was not asked again) over the detected statuses for review sessions, picked from `PullRequest.ViewerVerdict`, unless the agent is running or waiting on a dialog. A re-request or a newly staged review takes the ✅ away again. The dashboard keeps `m.agentStatuses` raw (the `:prs` page reads it) and hands only the overlaid copy to the session list, through `refreshLeftPaneStatuses` on every agent-status tick and every `PRStatusUpdatedMsg`. It is never produced by a detector.

`github.Adapter.ListRequestedReviews` resolves the viewer login first because GraphQL search does not expand `@me`, and `review-requested:<login>` already includes team requests. GitHub search intermittently answers an empty page for a query that has results (seen during a degraded-performance incident), so an empty page is retried `searchRetries` times before it is believed.

GitHub clears the review request the moment the viewer submits a review, so `review-requested:` alone loses every PR a review session already reviewed — which is how the `:prs` page once missed all of them. A second search, `reviewed-by:<login> -review-requested:<login> -author:<login>`, brings them back (GraphQL search has no `OR` across qualifiers). Its empty page is not retried: no reviewed PRs is a normal answer.

### `internal/adapters/primary/tui/triage`
The support-ticket inbox page, opened with `:triage`. It is the `prs` page's twin: same keys (Enter, `r`, `d`, `o`, `a`, `h`, `R`, `g`/`G`, Esc/`q`), same rule that it renders only from `triage.Data` rebuilt by `syncTriagePage()`, same persisted settings shape (`TriageSettings` under `triage` in `data.json`: `AutoTriage`, `Dismissed`, `Handled`). The two are deliberately separate types rather than one generic inbox: their columns and eligibility rules differ. Revisit if a third inbox appears.

Things to know before editing it:

- **Eligibility is `domain.EligibleForAutoTriage`:** not done, unassigned, created within `triage.maxAge`, not dismissed or handled, a launcher exists for the project, no session yet carrying that `TriageIssue`. `maxAge` exists because every unassigned open ticket on the first run was months old; without it the first poll triages a stale backlog.
- **Triage sessions are project sessions** (no worktree) in `triage.projectName` (default `vault`), listed below a `── Triage` divider with `triage-project:` group IDs.
- **They stop at the skill's confirm prompts.** The launchers do not override the Confirm tier, so nothing posts to Jira unattended. Keep it that way for RDINC: the customer reads those comments.
- **Done signal:** the inbox JQL excludes done tickets, so `ListTriageInbox` also fetches every tracked key the query left out (`IssueTrackerPort.GetIssues`) and the dashboard reaps sessions whose issue's status category is `done` (`domain.TriageFinished`). Leaving the query alone (team changed, reassigned) is not "done".
- **`acli` quirks**, all pinned by fixtures in `secondary/jira/testdata`: `workitem search` rejects `created`, and `--fields key` alone answers a list of nulls, so search asks for `summary` and only yields keys; every issue then comes from one `workitem view` (4 at a time). A failed view keeps the key alone, which is never eligible and never done. Some RDINC statuses have the category `undefined`; anything not `done` counts as open.

### `internal/adapters/primary/tui/pullrequest`
The full-screen pull request page, opened with Enter on the inspector's `PR` tab or with `:pr`, closed with `esc` or `q`. Three sections — Overview (meta, merge verdict, reviewers, description, files), Diff, Comments — cycled with `tab` / `]` / `[`, each with its own viewport so scroll positions are independent. Scrolling is the viewport's default key map (`j`/`k`, arrows, `ctrl+d`/`ctrl+u`, `pgup`/`pgdn`) plus `g`/`G`; `r` emits `PullRequestRefetchMsg`, `o` opens the browser. On the Diff, `/` opens a vim-style search prompt, `n`/`N` cycle the hits and `esc` clears the search before it closes the page.

Why it is a page and not a focus mode on the tab: the session list owns `j`/`k`/arrows and `g`/`G`, and the inspector has no focus model. A full-width page already takes every key by the existing routing rule (`root.go`, "a full-width page takes the keys"), so the tab stays a read-only preview and nothing about session navigation changes meaning.

Things to know before editing it:

- **It renders only what the dashboard hands it.** `SetPullRequest` shows the header from the per-minute status at once; `fetchPullRequestDetailsCmd` runs `PullRequestService.GetDetails` (three `gh` calls: `pr view --json …,files`, `pr diff`, a GraphQL conversation query) and `PullRequestDetailsLoadedMsg` fills the page. The dashboard drops a result whose `SessionID` is not `prPageSessionID`, so a page that moved on never shows another PR's details.
- **Refetch**: `r`, and automatically when a `PRStatusUpdatedMsg` for the same session carries an `UpdatedAt` newer than the loaded details (`pullRequestPageIsStale`). A page still loading is never stale, so the first fetch is not doubled.
- **The diff is parsed, not `gh --color`.** `parseUnifiedDiff` turns the text into files › hunks › numbered lines; `renderDiff` draws a rule with the file name between files, hunk headers and changed rows on the theme's running/dead tints, dimmed context and line-number gutters (`styles.PullRequestStyles.Diff`, TUI-10). **Split view** (old left, new right; each run of `-` lines is paired row by row with the run of `+` lines after it, `splitRows`) is the default; the page falls back to unified below `splitMinWidth` (100 columns) and `s` toggles it by hand. Every row is cut to the page width so tints stay aligned — there is no sideways scroll. Context is whatever `gh pr diff` gives (3 lines); more would mean fetching the PR head and base into the project repo and running `git diff -U<n>` locally, which José chose not to do. Rendering happens once in `SetDetails` (and on `s`/resize), never per key.
- **Diff search is marked at render time and painted separately.** `diffRows` takes the query and records each row's hit cells unpainted; `paintDiff` applies `DiffStyles.Match`, and `MatchCurrent` on the hit `n`/`N` last jumped to, through `lipgloss.StyleRanges` (which keeps the row tint on both sides of the hit) and returns the rows that have one. The split lets a jump recolour the current hit without rendering the diff again, keeps the line-number gutter out of the hits and lets a search survive the `s` toggle and a resize. A jump centres the hit in the viewport. Smartcase like vim: an all-lower-case query ignores case. The `/` prompt is a `textinput`; `CapturesInput()` tells the dashboard it owns the keyboard, and the dashboard's capture gate (the same one the Agents Board's compose line uses) routes keys and paste to it ahead of `q`, `:` and quit. Search is Diff-only: the markdown sections have no plain text to paint.
- **The merge verdict is GitHub's, spelled out by the domain.** `GetDetails` asks `gh pr view` for `reviewDecision`, `mergeStateStatus`, `latestReviews` and `reviewRequests` (`prDetailsJSONFields`); the per-minute status poll gets `reviewDecision` and `mergeStateStatus` from `reviewStatusQuery` too. That reverses an earlier choice to keep `mergeStateStatus` out of the poll for fear of a test merge per call: GitHub computes it once, answers `UNKNOWN` meanwhile and caches it until the PR moves, so the PR tab can show the verdict without opening the page. `PullRequest.MergeReadiness` turns the merge state into ready / mergeable-with-warnings / blocked and names the reasons (review decision first, then failing and pending checks). The Overview lists reviewers with their latest review, requested reviewers (teams by slug) as `review requested`, and leaves the PR author out.
- **Comments hide noise on purpose.** Bot comments (GraphQL `__typename == Bot`) are left out and counted in the section header; resolved or outdated threads collapse to one line; open threads show the last `hunkTailLines` of their hunk. A rule (the chat separator) closes every entry, like the Agents Board. Machine *users* (a login that is not a GitHub App) are not bots to GitHub and still show.

### `internal/adapters/primary/boardhttp`
Inbound HTTP adapter exposing a swarm session's board to the **agent processes**, which live outside Skipper. Requests flow inward through `SwarmService` like the TUI's do (ARCH-05).

The TUI does **not** use this server — it shares the process and reads the board through the service directly. There is no loopback round-trip and no WebSocket.

Binds loopback on an ephemeral port and has **no authentication**; that is deliberate for a single-developer machine and the reason it must not be exposed.

### `internal/adapters/secondary/swarmboard`
Implements both `SwarmBoardRepository` and `SwarmDescriptorWriter` over a per-session directory under the data dir (never inside the user's repo).

- The board is append-only JSONL, one record per line, each carrying its own `v` schema version — a file header could not be rewritten without losing the crash-safety of a plain append (SEC-05 satisfied per record).
- `Append` holds a mutex across sequence assignment *and* the write, so `Seq` stays gapless under concurrent posts from several agents. Reads take the same lock, so they never observe a half-written line.
- A malformed or partially-written line is **skipped with a warning**, never quarantined or deleted. This is a deliberate reading of SEC-06: a torn append must not cost the operator the rest of the conversation.

### `internal/adapters/secondary/claude`
Implements `MateAgentPort`. Invokes `claude -p <prompt>` as a subprocess. `TranscriptReader` implements `AgentTranscriptPort` over `~/.claude/projects` (or `$CLAUDE_CONFIG_DIR/projects`); see *How a session's PRs are found*.
- `Chat`: parses `<action>{...}</action>` fence for structured actions; uses `mateRequestTimeout = 60s` because LLM calls routinely exceed 30s

---

### `internal/shared/paths`
Every on-disk name comes from here: the data, config and state dirs, the log file and the `skipper/<id>` branch prefix.

**The data and config dirs fall back to the old name.** Skipper was called Overseer until it left its fork. `withLegacyFallback` picks `<base>/overseer` when it exists and `<base>/skipper` does not, so an old install keeps its sessions. The whole data dir falls back, not just `data.json`: `data.json` stores absolute `WorktreePath`s, and `Session.WorktreeIsInsideRoot` checks them against `WorktreeRoot()` before a delete. The state dir does not fall back (it only holds the log). Delete the fallback once nobody runs on the old folders.

## Markdown Rendering in Chat Panels

Both the First Mate chat panel and the swarm Agents Board render message bodies as markdown via `styles.Markdown` (`charm.land/glamour/v2`).

Rules if you touch either panel:

- **Glamour lives in `styles/`.** It has its own stylesheet system, so it is wrapped by `Styles.NewMarkdown(width)` rather than configured in feature code — otherwise TUI-03 ("all styles from `*styles.Styles`") is dead letter.
- **The stylesheet is pinned to `"dark"`, not `WithAutoStyle`.** Auto-detection probes the terminal background, which makes output depend on where the process runs and breaks golden tests.
- **Bodies are rendered once and cached.** Each panel keeps a `rendered []string` parallel to its message slice. Re-rendering the whole transcript per incoming message — which is what the plain-text version did — does not scale with glamour.
- **The two slices must stay index-for-index.** Anything that clears messages must clear `rendered` too; a session switch that cleared only one paired the new session's posts with the old session's bodies.
- **Only a width change invalidates the cache.** `applySizes`/`SetSize` also run on mode changes, which must not pay for a full re-render — hence the `markdown.Width() != vpWidth` guard.
- **System notices bypass markdown.** They are Skipper's own one-liners carrying paths and errors that reflowing would mangle.
- **`Render` never returns empty for non-empty input.** A glamour failure degrades to the raw text; a message must never vanish because it could not be prettified.

### The board appends by Seq, not by trust

The board polls deltas, and **the `generation` counter cannot deduplicate them**. Posting fires an immediate fetch while the scheduled poll is still in flight; both carry the *same* generation and the *same* cursor, so both return the same message and the guard sees nothing wrong. That shipped as a visible bug — the operator's own post rendered twice until a session switch rebuilt the list.

Two invariants hold it together, and both have regression tests:

1. **Append is idempotent.** A message with `Seq <= latestSeq` is skipped. Never append a delta on the assumption it is new.
2. **The cursor only moves forward.** A slow chain replaying an old delta must not rewind `latestSeq`.

`Seq` is also user-facing: `renderHeader` leads with `#N` because agents cite each other by it in the large majority of posts, and `boardConventions` tells them to use the same `#12` notation. Keep the field padded — an unpadded number ragged the timestamp column once the board passes 9 messages.

`swarmBoardPostedMsg` also bumps `generation` so the immediate fetch *replaces* the scheduled poll rather than racing it. That is only safe because the replacement reschedules — get it wrong and the board freezes after the first post, which is what `TestBoardView_PostRetiresTheOldPollWithoutStoppingPolling` exists to catch.

### Bordered-panel width

`lipgloss` treats a bordered style's `Width` as the **total** including the border glyphs, so the usable interior is `Width-2`. The chat panel's viewport was sized to the full width and so ran two columns wider than the box it drew into — invisible with plain text, obvious once messages gained a full-width separator. See `borderSideW` in `tui/mate/model.go`.

## Shared Utilities (`internal/adapters/primary/tui/shared`)

| Function | Purpose |
|----------|---------|
| `shared.Emit[T](msg T) tea.Cmd` | Wrap a message as a `tea.Cmd` |
| `shared.Request[T](fn, wrap)` | Async service call with 30s timeout |
| `shared.RequestWithTimeout[T](d, fn, wrap)` | Async service call with custom timeout |
| `shared.UpdateModel[T](m T, msg) (T, tea.Cmd)` | Type-safe model update |
| `shared.Broadcast(msg, forwarders...)` | Fan-out a message to multiple models |
| `shared.Forward[T](m *T) func(tea.Msg) tea.Cmd` | Forwarder factory for Broadcast |

---

## Chat Pane Scroll Behaviour

The First Mate chat panel (`internal/adapters/primary/tui/mate/model.go`) uses a `charm.land/bubbles/v2/viewport.Model` for scrollable message history.

**Scroll keys** (intercepted before reaching the text input):

| Key | Action |
|-----|--------|
| `↑` | Scroll up one line |
| `↓` | Scroll down one line |
| `PgUp` | Scroll up one page |
| `PgDn` | Scroll down one page |

**Auto-scroll behaviour**: new messages only snap the viewport to the bottom if `viewport.AtBottom()` was true before the message arrived. Scrolling up to read history will not be interrupted by incoming messages.

**Navigation while chat is open**: `↑` / `↓` are also forwarded to the session list via `chatPassthroughNav` so you can change the selected session while the chat panel is visible, but only when the key event is not consumed by the viewport first. (The viewport consumes them; use `j`/`k` in the session list area instead.)

---

## Development Workflow

### Adding a new feature

Use the `skipper-add-feature` skill — it provides the step-by-step hexagonal workflow:

```
1. Define domain types / port method in internal/core/domain/
2. Implement the service use-case in internal/core/service/
3. Implement any new secondary adapter in internal/adapters/secondary/<tech>/
4. Add typed messages to internal/adapters/primary/tui/shared/messages.go
5. Add TUI model/form in the appropriate feature package
6. Wire into dashboard/root.go (handle messages, route commands)
7. go build ./... && go test ./...
```

### Build and test

```bash
go build ./...          # must always be clean
go vet ./...            # must always be clean
go test ./... -race     # pre-existing tui/session mock failures are known; all others must pass
```

**Regenerating mocks** — `mockery` is not vendored. Add the interface to `.mockery.yml`, then:

```bash
go run github.com/vektra/mockery/v3@v3.5.1
```

This rewrites every mock, so expect cosmetic diffs in unrelated mock files if the pinned version differs from whatever generated the committed ones.

**Do not run `gofmt -w` on a whole directory.** Several committed files carry pre-existing formatting drift (`domain/agent_type.go`, `service/mate.go`, `tui/session/bindings.go`, and others). A directory-wide format sweeps them into your diff and buries the actual change. Format only the files you edited.

### Adding a new operator command

1. Add a handler function `cmdFoo(args []string) (tea.Model, tea.Cmd)` in `dashboard/commands.go`
2. Add the case to the `switch name` block in `executeCommand`
3. Update `/help` output in `cmdHelp`
4. Add a key binding to `bindings.go` if the command needs one

### Adding a new slash-command result message

All async results go through `shared.MateCommandResultMsg{Text, IsError}` — the chat panel renders them as dimmed system messages with `○ ` prefix. Only create a new message type if the result triggers a state change beyond rendering text in the chat.

---

## Available Skills

Load these at the start of every session (mandatory):

| Skill | When to use |
|-------|-------------|
| `bubbletea-designer` | Designing new TUI components, selecting Charmbracelet components, planning architecture |
| `bubbletea-maintenance` | Debugging existing Bubble Tea code, fixing layout issues, performance problems |
| `skipper-add-feature` | Step-by-step workflow for adding a new feature to Skipper |

---

## Coding Conventions

- **Go version**: 1.24+
- **Module**: `github.com/osesantos/skipper`
- **Error wrapping**: `fmt.Errorf("context: %w", err)` always; `%v` loses the chain
- **No global state**: no package-level vars except `key.Binding` declarations and compile-time conformance checks
- **Context**: always `context.Context` as the first parameter for I/O operations; use `context.Background()` inside `tea.Cmd` closures
- **UUID**: `github.com/google/uuid` for all IDs
- **Logging**: `slog.InfoContext`, `slog.WarnContext`, `slog.ErrorContext` with structured key-value pairs
- **Tests**: table-driven where possible; use `internal/testutil` helpers; golden files for viewport/render output
- **Mocks**: `internal/testutil/mocks/` — generated with mockery; never hand-write mocks
- **No raw key strings in Update**: `key.Matches(msg, binding)` only (TUI-12)
- **No `lipgloss.NewStyle()` in feature code**: use `*styles.Styles` (TUI-03)
- **All cross-feature messages**: in `shared/messages.go` (TUI-04)

---

## Adding a swarm-aware feature

Swarm sessions break several assumptions that held when every session had exactly one agent pane. If you touch anything agent-related, check all of these:

| Assumption | What to do instead |
|------------|--------------------|
| Pane name is `<uuid>-agent` | Use `Session.AgentTmuxID(index)` / `AgentTmuxIDs()` |
| A session has one agent | Loop `Session.AgentCount()` |
| The active tab implies a pane | Ask `inspector.ActivePreviewKind()`; it returns `false` for the Agents Board |
| A session is ordinary, a review or a swarm | Also a triage: `Session.IsTriage()` (`TriageIssue` set). The session list puts reviews and triages in their own blocks |
| One status per session is enough | `AgentStatusService.pollOne` reports `AgentStatusSwarm` — a distinct kind, *not* `Unknown`. Unknown means detection failed; this means it does not apply. Aggregating N panes needs a rule nobody has specified yet |
| Teardown kills three tmux sessions | `SessionService.Delete` kills shell + every agent pane + editor |
| Deleting a session removes all its data | The board **outlives** the session by default. `Delete` only purges it when `DeleteSessionRequest.PurgeBoard` is set, which the delete form arms with `p`. Board dirs under `<dataDir>/swarm/` therefore accumulate; nothing prunes them |

---

## Known Pre-Existing Test Failures

The `internal/adapters/primary/tui/session` package has 4 failing tests related to `CreateWorktree` mock expectations:

- `TestCreateForm_DefaultsToCreateWorktreeOn`
- `TestCreateForm_TabCyclesThroughWorktreeFields`
- `TestCreateForm_SpaceOnToggleSwitchesMode`
- `TestCreateForm_SubmitWorktreeMode_PassesPickedBaseBranch`

These are pre-existing and unrelated to agent work. Do not attempt to fix them unless explicitly asked. To confirm a failure is pre-existing rather than yours, test a clean tree instead of stashing:

```bash
TMPWT=$(mktemp -d)/baseline
git worktree add -q --detach "$TMPWT" HEAD
(cd "$TMPWT" && go test ./...)
git worktree remove --force "$TMPWT"
```

### Known test-helper footguns

Several dashboard commands bail out early when `leftPane.SelectedSessionID()` is empty. A test that only sends `SessionSelectedMsg` does **not** populate the list, so the command returns `nil` and the assertion passes without ever running the code under test. Use `selectInDashboard` (in `key_routing_test.go`), which sends `SessionsLoadedMsg` *and* `SessionSelectedMsg` and asserts the selection took.



`focusIdxOf` in `tui/session/create_form_test.go` returns `0` — not `-1` — for a field that is not in the focus order. Asserting `>= 0` to test for presence therefore always passes, and focusing a missing field silently focuses **Name** instead. Use an explicit `slices.Contains` check (see `hasField` in `create_form_swarm_test.go`).
