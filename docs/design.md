# howfastmake (hfm): high-level design

Status: draft for review, 2026-12-04. Source: `idea.md`. Companion documents: `spec.md` (what it must do, precisely) and `plan.md` (build order).

## 1. What hfm is

hfm turns a human-written `intent.md` into a pull request by running a set of Claude Code sessions, one per role, in herdr-core terminals. A Go engine owns the flow, the state and the records. It asks a small decision model only at real choice points and uses Python scripts for anything that can be computed. The user steers from one Claude Code chat, where a mod draws the live role diagram.

## 2. Decisions taken

| Topic | Decision | Origin |
| --- | --- | --- |
| Engine | Go daemon plus CLI in one binary, `hfm` | user |
| Chat front end | A Claude Code "conductor" session that calls `hfm` | user |
| Scripts | Python 3, standard library only, user-editable | idea.md, user |
| Session runtime | herdr-core, CLI `hc` (0.1.22 installed), not the older `herdr` multiplexer | idea.md, verified locally |
| Decision model | Pluggable `Decider`; Claude Haiku by default, Jev as an optional backend | user |
| Non-Claude review lane | Codex CLI by default, defined as a command in settings | user |
| Talking to roles | Per role: `attach`, `relay` or `none`; `attach` by default for spec and design | user |
| Review lanes | One short-lived terminal per lane, started by the engine | this design, see 7.3 |
| Ownership of documents | Enforced by a hook, not only by prompt | this design, see 8 |
| Workspace for multi-repository features | A main project documentation repository holds settings, records and runtime; each code repository carries its own agent specs and brief additions for the roles that run in it, see 4.1 | user |
| Living documentation | A `documenter` role updates OpenWiki before publish, running wherever a wiki exists: per code repository and, for the cross-repository picture, in the workspace | user, see 11 |
| Review verdict | The decision model judges the aggregated review; a script only aggregates, see 5.3 | user |
| Small tasks | A `quick` role does ad-hoc work outside the flow, asked for in the main chat, see 5.5 | user |
| Go version | Latest stable, upgraded before M1 | user |
| Install | One binary on `PATH` at `~/.local/bin/hfm`, from public GitHub releases of `github.com/soljarka/howfastmake`, see 12 | user |

## 3. Components

```
 user
  │ chat                                 attach (interactive roles)
  ▼                                              │
┌──────────────────────────┐                     │
│ Conductor                │                     │
│ Claude Code session      │                     │
│  - hfm skill             │                     │
│  - hfm mod (diagram)     │                     │
└───────────┬──────────────┘                     │
            │ hfm CLI (unix socket)              │
            ▼                                    ▼
┌──────────────────────────┐   hc    ┌──────────────────────────────┐
│ hfm engine (Go daemon)   │────────▶│ herdr-core                   │
│  - flow state machine    │◀────────│  terminals, one per role:    │
│  - session manager       │ events  │  spec, designer, planner,    │
│  - message router        │         │  implementer, pair, review   │
│  - records writer        │         │  lanes, documenter, publisher│
│  - decider client        │         └──────────────┬───────────────┘
│  - script runner         │                        │ hfm report / msg / ask
└──────┬─────────┬─────────┘◀───────────────────────┘
       │         │
       ▼         ▼
  Decider     Python scripts            Records: docs/<date>_<feature>/...
  (Haiku/Jev) (.hfm/scripts)            Runtime: .hfm/run/<run-id>/...
```

### 3.1 Engine (`hfm daemon`)

One daemon per workspace, started on demand by any `hfm` command and listening on `.hfm/run/hfm.sock`. It is launched inside herdr-core as a child of the conductor's terminal (`hc run --bg --parent <conductor> --outlive-parent --no-notify --name hfmd-<workspace>`), so its log is readable with `hc read` and it survives the conductor closing.

It contains:

- **Flow state machine.** An ordered list of phase instances with status, see section 5.
- **Session manager.** Starts, parks, resumes and kills role terminals through `hc`, see section 6.
- **Event loop.** Follows `hc events --label hfm.run=<id>` for status changes (`idle`, `working`, `blocked`, `error`, exit) and accepts reports from roles over its socket.
- **Message router.** Delivers role-to-role and role-to-user messages and logs every one.
- **Records writer.** Creates the record tree and is the only writer of `.metadata.md`.
- **Decider client** and **script runner**.

State is one JSON file per run, `.hfm/run/<run-id>/state.json`, written atomically after every transition, plus an append-only `events.jsonl`. After a crash the engine reloads the file and reconciles it with `hc ls --label hfm.run=<id>`.

### 3.2 Conductor

A normal Claude Code session using the `hfm-conductor` agent spec and the `hfm` skill. It does not orchestrate. It translates what the user says into `hfm` commands (`hfm flow skip review`, `hfm flow add design --step 2`), relays questions from roles set to `relay`, and explains status. Started with `hfm chat`, which runs it in an `hc` terminal so the engine can message it.

### 3.3 Role sessions

Each role is an interactive Claude Code session in its own `hc` terminal:

```sh
hc run --bg --parent <conductor> --outlive-parent --no-notify --name hfm-<run>-<role> \
  --label hfm.run=<id> --label hfm.role=<role> --label hfm.step=<n> \
  --cwd <repo> claude --agent hfm-<role> --session-id <uuid> \
  --add-dir <run directory> "<first message>"
```

`--cwd` is the workspace for workspace roles and the step's code repository for repository roles (4.1), so Claude Code loads that directory's `.claude/agents`. `--add-dir` gives a repository session access to the run records, which live in the workspace; it is omitted when both are the same directory.

Every session hfm starts is a child of the conductor's terminal, so herdr shows one tree: the conductor on top, the daemon, role sessions, review lanes and quick sessions beneath it. Three flags make that safe:

- `--parent <conductor>`: the daemon is not the conductor, so it names the parent explicitly. Checked against `hc` 0.1.22: any caller may set the parent.
- `--outlive-parent`: by default a child ends when its parent's program ends. Roles must survive the conductor being closed or restarted.
- `--no-notify`: by default `hc` types notes about children into the parent. The engine decides what the conductor hears, so those notes are off.

The tree is flat: all sessions are direct children of the conductor. Two limits follow from how `hc` works. A terminal's parent is fixed at launch, so if the conductor is replaced by a new terminal, sessions started earlier stay under the old one and only new sessions join the new tree; `hfm chat` therefore reattaches to the existing conductor terminal whenever it is still alive. And if hfm is driven from a shell that is not an `hc` terminal, there is no parent to use and sessions start as top-level terminals.

Interactive, never `claude -p`, so the user can attach, watch and steer. The first message is built by the engine from the role's brief and a context bundle, see section 9.

### 3.4 Decider

```go
type Decider interface {
    Decide(ctx, Question{ID, Prompt, Options []Option, Context string}) (Choice{OptionID, Confidence, Reason}, error)
}
```

The default backend calls `claude -p --model haiku` with a JSON schema, using the existing Claude Code login. The Jev backend calls its HTTP API. Options are always a closed list produced by the engine, so a bad answer is rejected, not interpreted. Below `decider.min_confidence` the question goes to the user.

### 3.5 Python scripts

Copied to `.hfm/scripts/` at init and run by the engine. First set: `review_summary.py` (combine lane files and compute the statistics the verdict is based on), `validate_lane.py` (schema check of one lane file), `scaffold.py` (create record directories), `metadata.py` (render `.metadata.md` from state). Each reads arguments and files, writes JSON to stdout, and exits non-zero on failure.

### 3.6 Mod

A Claude Code mod loaded into the conductor with `--plugin-dir .hfm/mod`. It opens a pane with one box per role, coloured by state, and a band above the prompt when a role is waiting for the user. It reads `.hfm/run/<run-id>/view.json`, a small projection the engine rewrites on every change, so the mod holds no logic.

## 4. Records and runtime layout

In the workspace where hfm is initialized:

```
.hfm/
  settings.yaml          all parameters
  briefs/<role>.md       prompt briefs, user-editable
  scripts/*.py           deterministic scripts, user-editable
  schemas/*.json         lane, summary, plan schemas
  mod/                   the diagram mod
  run/                   runtime, git-ignored: hfm.sock, <run-id>/state.json, events.jsonl, view.json, inbox/
.claude/
  agents/hfm-<role>.md   one agent spec per role
  skills/hfm/SKILL.md    conductor skill
docs/                    records root, configurable
  yyyy-mm-dd_feature-name/
    intent.md  spec.md  plan.md  mockups/  .metadata.md
    steps/NN_step-name/
      spec.md
      mockups/
      .iterations/N/
        decisions.md
        review/lanes/<lane>.json
        review/summary.json
        review/verdict.json
```

### 4.1 Workspace and code repositories

The workspace is the directory where `hfm init` was run. In a single-repository project it is the code repository, and everything below collapses into one directory. In a multi-repository project it is the main project documentation repository, and code repositories are registered with `hfm repo add <path>`.

Roles are split by where their sessions run:

| Runs in | Roles |
| --- | --- |
| Workspace | conductor, spec, planner, designer, observer, documenter (workspace wiki), quick |
| Code repository | implementer, pair, review lanes, documenter (repository wiki), publisher, quick |

Each registered code repository gets a small footprint, committed to that repository:

```
<code repo>/
  .claude/agents/hfm-<role>.md   only for repository roles; tools and model tuned per repository
  .claude/settings.json          the guard hook
  .hfm/
    briefs/<role>.md             repository-specific additions, empty by default
    repo.yaml                    optional overrides of a fixed list of settings
    version                      asset version stamp
```

No runtime lives in a code repository: the daemon, socket, state and records stay in the workspace.

**Briefs are layered.** The workspace brief holds the process contract: how to report, what to write where, the ownership rules. The repository brief holds what is specific to that codebase: conventions, test commands, what reviewers should weigh. The engine sends the workspace brief followed by the repository brief, so a repository can tune its coder and reviewers without being able to break the protocol.

**Settings are central, with a narrow override.** `settings.yaml` exists only in the workspace. A repository's `repo.yaml` may override only keys that are naturally per repository: review lanes and weights, base branch, draft flag, wiki directory, documenter mode, and the model of repository roles.

**Versions are tracked.** `hfm repo add` stamps the asset version. `hfm doctor` reports repositories whose assets are older than the installed hfm, and `hfm init --upgrade` updates files the user has not edited and lists the ones it left alone.

A task with no plan still gets one implicit step, `steps/01_main/`, with no step spec, so iterations always have a home. Records are history: each run directory describes what was decided at that time and is never updated by later runs.

## 5. Flow

### 5.1 Phases

`spec`, `design`, `plan`, then per step `step-spec`, `step-design`, `implement` (with optional `pair`), `review`, and finally `document` and `publish`. The engine keeps a **flow plan**: an ordered list of phase instances, each `pending`, `active`, `done`, `skipped` or `failed`.

### 5.2 Who decides what

| Point | Mechanism |
| --- | --- |
| Which run-level phases are needed (spec, design, plan) | Decider, after reading `intent.md` |
| Per step: step spec, step design, pair programmer, which review lanes | Decider, from `plan.md` step data and settings |
| Review verdict: pass, another iteration, or ask the user | Decider, from the aggregated summary |
| Whether another iteration is still allowed | Engine rule: `review.max_iterations` |
| Iteration limit reached without a pass | User |
| Anything the user says | Conductor issues an explicit flow command; it wins over the decider |

Every decision and override is appended to `events.jsonl` and shown in `.metadata.md`.

### 5.3 Review loop

```
implement ──▶ (pair approves, if present) ──▶ review lanes in parallel
    ▲                                               │
    │                                    review_summary.py
    │                                               │
    │                                            decider
    │                                               │
    └── fail and iterations left ◀── verdict ── pass ──▶ next step or publish
                                        │
                              fail and limit reached ──▶ ask user
```

The verdict is a judgement, not arithmetic. The script merges the lane files and computes the weighted average, the counts per severity and the missing lanes, with no model call. The decider then receives that summary, the threshold, the iteration number and the implementer's `decisions.md`, and chooses one of: `pass`, `iterate`, `ask_user`. This lets it discount a finding that two lanes report twice, a "critical" that is plainly a style remark, or a finding the implementer already rejected with a sound reason, and lets it fail a review whose score is fine but which contains one real defect. The threshold and the severity counts are evidence it weighs, not gates.

What stays outside the model: `iterate` is only offered while iterations remain; severities listed in `review.hard_fail_on` (empty by default) fail the review without asking; a missing required lane is always put to the user; and a low-confidence answer goes to the user like any other decision. The choice, its reason and its confidence are written to `verdict.json` beside the summary. Setting `review.verdict: rule` replaces the decider with the plain threshold-and-severity rule.

On a failed review the engine opens iteration N+1, sends the implementer the summary path, and requires `decisions.md` in the new iteration directory before the next review starts.

### 5.4 User changes on the fly

The conductor maps requests to commands: `hfm flow skip <phase>`, `hfm flow add <phase> [--step n] [--after <phase>]`, `hfm flow rerun <phase>`, `hfm flow approve` (accept a failed review), `hfm pause`, `hfm resume`, `hfm abort`. The engine validates each against the current state and refuses with a reason when it cannot apply.

### 5.5 Quick tasks

Not everything deserves a run. For a small job needed now, such as a throwaway test script, the user tells the conductor and it calls `hfm quick "<task>" [--repo name]`. The engine starts a `quick` session, or reuses a warm one, with that directory's agent spec and brief. The result comes back into the main chat, so the user never leaves it.

What a quick task skips: intent, spec, plan, decider, pair, review, publish and the record tree. What it keeps: the agent spec and brief of the directory it runs in, the guard, a box in the diagram, and one line per task in a runtime log (`.hfm/run/quick.jsonl`).

Why a separate role and not the conductor doing the work itself: the conductor has no edit tools and its context stays small; the quick session gets the code repository's own tuning; it can run while a run is in progress; and the user can attach to it like any other role.

Rules that keep it small and safe:

- **It never commits, pushes or opens pull requests.** Changes stay in the working tree for the user to keep or discard.
- **It cannot touch records, wikis, `.hfm/` or `.claude/`.**
- **While a run is active in the same repository it may only create new files**, not edit existing ones, so it cannot collide with the implementer. New files go to `quick.scratch_dir` (git-ignored) unless the user names a path. Outside a run it may edit any source file.
- **It escalates instead of growing.** If the task turns out to need design decisions or touches more than a handful of files, the brief tells it to stop and say so, and the conductor offers `hfm start`.

The session stays warm for follow-ups ("also print the totals") and is killed after `quick.idle_minutes` without use. There is at most one per directory.

## 6. Session lifecycle

Each role has a retention setting:

| `retain` | Meaning | Default for |
| --- | --- | --- |
| `run` | Kept until the run ends | spec |
| `step` | Kept for one plan step, across iterations | implementer, pair |
| `phase` | Killed when its phase completes | planner, designer, documenter, publisher |
| `iteration` | New session every time | review lanes |
| `idle` | Kept warm between uses, killed after an idle timeout | quick |

A retained session that is not needed is **parked**: the terminal is killed and its Claude session id kept. It is resumed with `claude --resume <id>` when a message arrives for it, for example a spec change request during implementation. This keeps context without keeping idle processes.

Role state shown to the user:

| State | Source |
| --- | --- |
| not started, parked | engine |
| working | `hc` status `working` |
| idle | `hc` status `idle` |
| waiting for input | `hc` status `blocked`, or an open `hfm ask`, or an interactive phase awaiting the user |
| error | `hc` status `error` or unexpected exit |

Completion is explicit: a role ends its task with `hfm report done`. If a role goes idle without a report, the engine nudges it once, then marks it waiting for input.

## 7. Communication

### 7.1 Role to engine

Roles call the `hfm` CLI from their terminal. The engine identifies the caller from `HC_TERMINAL_ID`.

- `hfm report done|blocked|failed [--note text] [--file path]`
- `hfm msg --to <role> "<text>"`
- `hfm ask "<question>"` for roles in `relay` mode

### 7.2 Role to role

Messages go through the engine, which delivers them with `hc send`. The engine resumes a parked target first and records the message. The canonical case: the implementer finds the spec wrong, sends `hfm msg --to spec "..."`; the spec role edits `spec.md` and replies; the engine notifies everyone who has that spec in its context bundle.

### 7.3 Review lanes as terminals, not subagents

idea.md describes the panel as concurrent subagents. This design starts each lane as its own terminal instead. The token cost is the same, since a subagent is also a fresh context, and it gives three things: each lane appears in the diagram, the engine can validate and retry a single lane, and the Codex lane is handled the same way as the Claude lanes. A `generic` lane replaces the scoped lanes when `review.mode: economy`.

## 8. Ownership

| Document | Owner role |
| --- | --- |
| `intent.md` | user only |
| `spec.md` | spec |
| `plan.md` | planner |
| `mockups/**` | designer |
| `steps/*/spec.md` | spec |
| `steps/*/.iterations/*/decisions.md` | implementer |
| `steps/*/.iterations/*/review/lanes/<lane>.json` | that lane |
| `review/summary.json`, `review/verdict.json`, `.metadata.md` | engine |
| source code | implementer; quick, within the limits of 5.5 |
| `openwiki/**` and the wiki pointers in `AGENTS.md`, `CLAUDE.md` | documenter |

Two layers enforce this. Agent specs limit tools, for example reviewers have no edit tools outside their lane file. A `PreToolUse` hook, `hfm guard`, runs for every write in a role session and denies paths the role does not own, using the role name the engine put in the terminal's environment. The table lives in `settings.yaml`.

## 9. Context bundle

Every role's first message contains, built by the engine from `.hfm/briefs/<role>.md`:

1. The role brief: the workspace brief, then the repository brief for repository roles (4.1).
2. Paths to `intent.md`, the main `spec.md`, and the step `spec.md` when the role works on a step.
3. Role-specific inputs: the plan step, the previous review summary, the diff range.
4. The reporting contract: which `hfm` commands to call and when.

Paths, not contents, so the session reads current files and the first message stays small.

## 10. Git and publishing

`settings.yaml` lists the registered code repositories by name and path (`repos:`, maintained by `hfm repo add`). A plan step names its repository by that name, and the step's repository roles start in that directory (4.1).

Work happens on a branch `hfm/<run-slug>` in each repository a step touches; worktrees are optional (`git.worktree: true`). The implementer commits at the end of each iteration; the engine records commit ids. Publishing produces one pull request per code repository touched, plus one for the workspace repository carrying the run records when it is a separate repository. The publisher role writes the pull request text and runs `gh pr create`. `gh` is not installed on this machine; `hfm doctor` reports that.

## 11. Living documentation (OpenWiki)

Run records are history and go stale. OpenWiki is the current description of the project: a linked Markdown wiki in `openwiki/` inside a repository, with pointers in `AGENTS.md` and `CLAUDE.md` so every later session, including hfm roles, reads it.

The `document` phase runs after the last step passes review and before `publish`. The documenter is not tied to one place; it runs wherever a wiki exists. `documenter.targets` selects where:

- `auto` (default): one repository documenter in each touched code repository that has `openwiki/`; then, if the workspace is a separate repository and has `openwiki/`, one workspace documenter for the cross-repository picture, with read access to the touched repositories. Where no wiki exists, nothing runs.
- `touched_repos`, `workspace`, `both`: force one or both passes.

Repository passes run first and concurrently, so the workspace pass can refer to what they wrote. A single-repository project gets exactly one pass.

The trade-off behind this: a repository documenter keeps the wiki next to the code, ships it in the same pull request, and can be tuned per repository, but sees only its own repository. A workspace documenter sees the whole feature and writes to the project documentation repository, but its changes merge in a separate pull request from the code. Running each where its wiki lives gives per-repository detail and one project-level description, and either can be switched off.

Two modes, chosen in settings:

- `agent` (default): a `documenter` Claude Code session gets the context bundle and the run's diff range, follows `openwiki/INSTRUCTIONS.md`, and edits the wiki pages directly. It knows the intent and spec, and uses the existing Claude login.
- `cli`: the engine runs `openwiki --update` in the target with no hfm session. OpenWiki's own agent does the work and needs its own model credentials.

With a forced target, a repository with no `openwiki/` directory is skipped with a warning unless `documenter.init: true`, in which case `openwiki code --init` runs first. The phase is not part of the review loop; the documenter's commit is separate so it is easy to inspect in the pull request.

## 12. Installation and updates

hfm is one file. Briefs, agent specs, the conductor skill, scripts, schemas and the mod are embedded in the binary and written out by `hfm init`, so a new machine needs only the binary and the tools `hfm doctor` checks.

The repository is public at `github.com/soljarka/howfastmake`, which is also the Go module path.

- **Releases.** A version tag triggers a workflow that builds binaries for macOS and Linux on arm64 and x86_64, stamps the version into them, and publishes them with checksums on GitHub Releases.
- **Install script.** `curl -fsSL https://raw.githubusercontent.com/soljarka/howfastmake/main/install.sh | sh` detects the platform, downloads the matching binary, verifies its checksum, and places it at `~/.local/bin/hfm`. It needs no Go toolchain and no elevated rights, and warns if that directory is not on `PATH`.
- **From source.** `go install github.com/soljarka/howfastmake/cmd/hfm@latest` for people who have Go.
- **Updates.** `hfm update` fetches the latest release, verifies it and replaces the binary. Workspaces and repositories are not touched by an update; `hfm doctor` then reports which have older assets and `hfm init --upgrade` refreshes them.
- **After install.** `hfm doctor` is the next step. Each missing tool is reported with the command or link to install it. hfm does not install its prerequisites itself.

Not in this version: a Homebrew tap, Windows builds, automatic update checks.

## 13. Risks and open points

1. **Mod API fit.** The pane, timer and file-read calls the diagram needs must be confirmed against the mod types during M7. Fallback: `hfm status --watch` in a terminal.
2. **herdr-core is young** (0.1.x). All `hc` use goes through one Go package with a recorded minimum version, and `hfm doctor` checks it.
3. **Background permission prompts.** A role that hits a permission dialog shows as `blocked`. Agent specs and settings must pre-allow what each role needs; the rest surfaces as waiting for input.
4. **Hook-based ownership** depends on agent-scoped hooks behaving as documented; confirm in M3. Fallback: a workspace-level hook that reads the role from the environment.
5. **Codex lane output.** Codex must produce the lane JSON; the lane command wraps it and `validate_lane.py` gates it, with one retry.
6. **Cost.** A full run starts many sessions. Settings expose model per role, economy review mode and iteration limits; the engine records token usage per role where Claude Code reports it.
7. **OpenWiki CLI details.** Command names come from its public documentation and are not yet checked against an installed copy; it needs Node.js 22 or later. Confirm in M6.
