# howfastmake (hfm): specification

Status: draft for review, 2026-12-04. Read `design.md` first for the reasoning. This document states what the first complete version must do. "Must" is a requirement; "may" is optional.

## 1. Scope

In scope: one workspace, one active run at a time, macOS and Linux, Claude Code roles in herdr-core terminals, one non-Claude review lane, wiki updates through OpenWiki, pull requests through `gh`. The workspace may be a code repository or a project documentation repository that references several code repositories.

Out of scope for this version: several concurrent runs in one workspace, remote machines (`hc --on`), a web UI, automatic deployment of infrastructure between plan steps (the step waits for the user to confirm instead).

## 2. Prerequisites

`hfm doctor` must check and report each of: `hc` at or above the minimum version, `claude`, `python3` 3.10 or later, `git`, `gh` (needed only for publish), the non-Claude lane command (needed only if that lane is enabled), `openwiki` (needed only for documenter mode `cli` or `init: true`), that every path under `repos` is a git repository with the footprint of section 4.1, and that its asset version is not older than the installed hfm (a warning). A missing optional tool is a warning, a missing required tool is an error with exit code 1. Every missing tool must be reported with how to install it.

### 2.1 Installation

1. The Go module path is `github.com/soljarka/howfastmake`; the binary builds from `cmd/hfm` with no code generation step, so `go install github.com/soljarka/howfastmake/cmd/hfm@latest` works.
2. Each version tag must produce release binaries for darwin and linux on arm64 and amd64, with a checksum file.
3. `install.sh` at the repository root must install the latest release, or the one named by `HFM_VERSION`, to `~/.local/bin/hfm` (or `HFM_INSTALL_DIR`), verify the checksum before replacing anything, need no elevated rights, and warn when the directory is not on `PATH`. Running it again upgrades in place.
4. The binary must run with no files beside it: all assets are embedded.

## 3. CLI

One binary, `hfm`. Every command accepts `--json`. Exit codes: 0 success, 1 failure, 2 usage error, 3 refused by current state.

### 3.1 For the user and the conductor

| Command | Behaviour |
| --- | --- |
| `hfm init [--force] [--upgrade]` | Create `.hfm/` and `.claude/` content in the workspace, see section 4. Never overwrites an existing file without `--force`. `--upgrade` updates, in the workspace and every registered repository, the assets whose content still matches an older shipped version, and lists the files it left alone because they were edited. |
| `hfm repo add <path> [--name n]` | Register a code repository: add it to `repos` in `settings.yaml` and create its footprint, section 4.1. Refused if the path is not a git repository. |
| `hfm repo ls`, `hfm repo rm <name>` | List registered repositories with their asset version; unregister one without deleting its files. |
| `hfm doctor` | Section 2. |
| `hfm update [--version v] [--check]` | Replace the running binary with the latest release, or the named one, after verifying its checksum. `--check` only reports whether a newer release exists. Refused while a run is active. Does not modify any workspace or repository. |
| `hfm --version` | The version stamped at build time, `dev` for unstamped builds. |
| `hfm chat` | Attach to the conductor terminal if one is alive for this workspace; otherwise start it, with the mod loaded. Never starts a second conductor. |
| `hfm start <intent.md> [--name slug]` | Create the run directory `<records.root>/<yyyy-mm-dd>_<slug>/`, copy the intent into it, start the flow. Refused if a run is active. |
| `hfm status [--watch]` | Flow plan, role states, current iteration, pending questions. |
| `hfm flow show` | The flow plan with status and who decided each entry. |
| `hfm flow skip <phase> [--step n]` | Mark a pending phase skipped. |
| `hfm flow add <phase> [--step n] [--after <phase>]` | Insert a phase instance. |
| `hfm flow rerun <phase> [--step n]` | Run a finished phase again; for `review`, opens a new iteration. |
| `hfm flow approve [--step n]` | Accept the current step despite a failed review. |
| `hfm quick "<task>" [--repo name] [--new] [--wait]` | Give a small task to the `quick` role in the workspace or the named repository, section 7.1. Reuses a warm session unless `--new`. `--wait` blocks until the role reports and prints its result. Works with or without an active run. |
| `hfm answer <question-id> "<text>"` | Answer a relayed question. |
| `hfm pause`, `hfm resume`, `hfm abort` | Pause interrupts no session but starts no new phase. Abort kills all run terminals and marks the run aborted. |
| `hfm attach <role>` | `hc attach` to that role's terminal. |
| `hfm log [--follow]` | The run's event log. |

### 3.2 For role sessions

| Command | Behaviour |
| --- | --- |
| `hfm report done\|blocked\|failed [--note t] [--file p]` | End or suspend the caller's current task. |
| `hfm msg --to <role> "<text>"` | Routed message. The engine resumes a parked target. |
| `hfm ask "<question>"` | Queue a question for the user; returns a question id. The answer arrives as a message. |
| `hfm guard` | Hook entry point; reads the tool call on stdin and allows or denies it, section 8. |
| `hfm context` | Print the caller's context bundle paths again. |

The caller is identified by `HC_TERMINAL_ID`. A role command from an unknown terminal must fail with exit code 3.

### 3.3 Internal

`hfm daemon` runs the engine. Other commands start it when the socket is absent.

## 4. Initialization

`hfm init` must create:

- `.hfm/settings.yaml` with every parameter of section 5 and a comment on each.
- `.hfm/briefs/<role>.md` for every role of section 6.
- `.hfm/scripts/`, `.hfm/schemas/`, `.hfm/mod/`.
- `.claude/agents/hfm-<role>.md` for every role, and `.claude/skills/hfm/SKILL.md`.
- A `.gitignore` entry for `.hfm/run/`.

### 4.1 Code repository footprint

`hfm repo add` must create in the code repository:

- `.claude/agents/hfm-<role>.md` for the repository roles only: implementer, pair, reviewer, documenter, publisher, quick.
- The guard hook entry in `.claude/settings.json`, merged into an existing file without changing other entries.
- `.hfm/briefs/<role>.md` for the same roles, containing only a comment that explains what belongs there.
- `.hfm/repo.yaml` with every permitted key commented out.
- `.hfm/version`.

It must not create `settings.yaml`, scripts, schemas, the mod, or a `run/` directory there. When the workspace is itself the only code repository, `hfm init` produces a single combined layout and `repos` stays empty.

Everything created is plain text the user may edit. The engine reads these files at the moment of use, so edits apply to the next session or phase without a restart.

## 5. settings.yaml

```yaml
version: 1
records:
  root: docs
repos: {}                    # name: path, maintained by `hfm repo add`; empty = the workspace is the code repository
decider:
  backend: claude            # claude | jev
  model: haiku
  min_confidence: 0.7        # below this, ask the user
  jev: { endpoint: "", api_key_env: JEV_API_KEY }
flow:
  phases:                    # auto = decider chooses; always | never override it
    spec: auto
    design: auto
    plan: auto
    step_spec: auto
    step_design: auto
    pair: auto
    document: auto           # auto = decider judges whether the change affects documented behaviour
    publish: always
review:
  mode: full                 # full | economy (single generic lane)
  verdict: decider           # decider | rule
  threshold: 7.5             # expected weighted average score, 0 to 10; evidence for the decider, a gate in rule mode
  max_iterations: 3
  hard_fail_on: []           # severities that fail without asking the decider
  rule_fail_on: [critical]   # rule mode only: severities that fail regardless of score
  lanes:
    architecture: { enabled: true, weight: 1.0 }
    style:        { enabled: true, weight: 0.5 }
    business:     { enabled: true, weight: 1.0 }
    testing:      { enabled: true, weight: 1.0 }
    security:     { enabled: true, weight: 1.0 }
    generic:      { enabled: false, weight: 1.0 }
    codex:
      enabled: true
      weight: 1.0
      external: true
      command: ["codex", "exec", "--full-auto"]   # receives the lane prompt as last argument
      optional: true         # a missing binary skips the lane with a warning
roles:
  spec:        { model: opus,   interaction: attach, retain: run }
  designer:    { model: sonnet, interaction: attach, retain: phase }
  planner:     { model: opus,   interaction: none,   retain: phase }
  implementer: { model: sonnet, interaction: none,   retain: step }
  pair:        { model: sonnet, interaction: none,   retain: step }
  reviewer:    { model: sonnet, interaction: none,   retain: iteration }
  documenter:  { model: sonnet, interaction: none,   retain: phase }
  publisher:   { model: haiku,  interaction: none,   retain: phase }
  observer:    { enabled: false, model: haiku, interaction: none, retain: run }
  quick:       { model: sonnet, interaction: relay,  retain: idle }
quick:
  idle_minutes: 30
  scratch_dir: .hfm/scratch   # git-ignored; default place for new files during an active run
sessions:
  nudge_after_idle_seconds: 60
  task_timeout_minutes: 60
git:
  branch_prefix: hfm/
  worktree: false
  commit_per_iteration: true
documenter:
  mode: agent                # agent | cli
  targets: auto              # auto | touched_repos | workspace | both
  wiki_dir: openwiki
  init: false                # run `openwiki code --init` where the wiki is missing
  cli_command: ["openwiki", "--update"]
publish:
  draft: true
  base: main
ownership: {}                # overrides of the table in section 8
```

### 5.1 repo.yaml

Optional, in a code repository's `.hfm/`. Only these keys are honoured, each replacing the workspace value for sessions and phases of that repository:

```yaml
review:
  lanes: { style: { enabled: false }, security: { weight: 2.0 } }
roles:
  implementer: { model: opus }     # repository roles only, quick included
publish: { base: develop, draft: false }
documenter: { mode: cli, wiki_dir: openwiki }
```

Any other key must produce an error naming the key and stating that it belongs in the workspace `settings.yaml`.

`interaction` is `attach`, `relay` or `none`. `retain` is `run`, `step`, `phase`, `iteration` or `idle` (quick only). Unknown keys must produce a warning; an invalid value must stop the command with the key name.

## 6. Roles

| Role | Task | Writes | Finishes when |
| --- | --- | --- | --- |
| spec | Question the user until the intent is unambiguous; write the main spec and step specs; handle spec change requests | `spec.md`, `steps/*/spec.md` | User confirms the spec in the session, role reports done |
| designer | Discuss UI with the user; produce static mockups | `mockups/**` | User confirms, role reports done |
| planner | Split the work into ordered steps with repository, dependencies and whether a step needs its own spec or design | `plan.md` | Plan passes the plan schema |
| implementer | Implement the current spec; from iteration 2, write `decisions.md` first | source code, `decisions.md` | Tests it was told to run pass, pair approval if a pair exists, role reports done |
| pair | Watch the spec and the working tree while the implementer works; send critique; approve | nothing | Sends approval to the implementer through the engine |
| reviewer (one per lane) | Review the step's diff within one scope | its lane file | Lane file validates |
| documenter | Bring the OpenWiki wiki in line with what the run changed, following `openwiki/INSTRUCTIONS.md` | `openwiki/**`, wiki pointers in `AGENTS.md` and `CLAUDE.md` | Wiki committed, role reports done |
| publisher | Write the pull request title and body; push; open the pull request | nothing in records | Pull request URL reported |
| observer (optional) | Watch the event log and flag anomalies to the user | nothing | Run ends |
| quick | Small ad-hoc tasks outside the flow, section 7.1 | source files within the limits of 7.1 | Role reports done with a short result |
| conductor | Chat front end | nothing | n/a |

Workspace roles (conductor, spec, planner, designer, observer, and the documenter for the workspace wiki) start in the workspace. The quick role starts in the workspace or in the repository named by `--repo`. Repository roles (implementer, pair, reviewer, publisher, and the documenter for a repository wiki) start in the step's code repository and use that repository's agent specs.

Every agent spec must state the role's scope, its allowed tools, what it must not do, and the reporting contract. No role except the conductor may start other agents.

## 7. Flow rules

1. A run starts with the decider question "which run-level phases does this intent need", options being the valid subsets of spec, design, plan, limited by `flow.phases`.
2. `plan.md` must contain a machine-readable block listing steps: `number`, `name`, `repo` (a key of `repos`, omitted in a single-repository workspace), `depends_on`, `needs_spec`, `needs_design`, `gate` (optional text the user must confirm before the step starts, for example "infrastructure deployed"). The engine parses this block; step directories are created from it.
3. With no plan phase, the flow plan contains one step, `01_main`.
4. Steps run in order, respecting `depends_on`. A step with a `gate` waits for `hfm flow approve` or an answer from the user.
5. Within a step: `step-spec` if needed, `step-design` if needed, then `implement`, then `review`.
6. If `pair` is active, the implementer's `report done` is refused until the engine has recorded a pair approval for the current iteration.
7. Review starts all enabled lanes concurrently. A lane that fails validation is retried once, then recorded as missing.
8. After the lanes finish, the engine runs `review_summary.py`, which aggregates and makes no judgement. The verdict is then reached in this order:
   - a required lane is missing: the user is asked;
   - a finding has a severity in `review.hard_fail_on`: fail;
   - `review.verdict: decider`: the decider is asked with the summary, the threshold, the iteration number and the current `decisions.md` as context, and the options `pass`, `iterate` (offered only while iterations remain) and `ask_user`;
   - `review.verdict: rule`: pass when the weighted average is at or above `review.threshold` and no finding has a severity in `review.rule_fail_on`, otherwise fail.
   The engine writes the outcome to `review/verdict.json`. `iterate` and fail are the same outcome.
9. On a fail or `iterate` with iterations left, iteration N+1 opens and the implementer receives the summary path. The next review is refused until `.iterations/<N+1>/decisions.md` exists and names every finding id from the previous summary with a disposition: `fixed`, `rejected` with a reason, or `deferred` with a reason.
10. On a fail at `max_iterations`, or on `ask_user`, the run waits for the user: approve, rerun, or abort. The user is shown the decider's reason.
11. After the last step passes, `document` runs. With `documenter.targets: auto`, a repository documenter runs in each touched code repository that has the wiki directory; after those finish, a workspace documenter runs if the workspace is a separate repository and has the wiki directory; with no wiki anywhere the phase is skipped silently. With a forced target, a target without a wiki directory is skipped with a warning unless `documenter.init` is true. In mode `cli` the engine runs `documenter.cli_command` in the target and commits the result; a non-zero exit marks the phase failed and waits for the user. Then `publish` runs once per repository that has commits from the run, including the workspace repository when it is separate from the code repositories.
12. A spec change request during implementation pauses nothing by default. When the spec role reports the spec changed, the engine messages the implementer and pair with the changed path.
13. A flow command from the user always overrides a decider choice and is recorded with origin `user`.
14. A decider answer below `min_confidence`, or an invalid one after one retry, becomes a question to the user.

### 7.1 Quick tasks

1. A quick task creates no run, no record directory and no flow plan, and makes no decider call. It is allowed in any run state, including when no run exists.
2. The first message is the layered brief for `quick` followed by the task. No context bundle is sent unless a run is active, in which case the paths to its intent and spec are included as background only.
3. At most one quick session exists per directory. A new task for a directory with a warm session is sent to it; a task arriving while it is working is refused with exit code 3 unless `--new` is given.
4. The session is killed after `quick.idle_minutes` without a task, and at `hfm abort` only if it was started with `--new` during that run.
5. The quick role must not commit, push, or create pull requests; its agent spec denies those commands and the guard denies them where it can recognise them.
6. The guard denies it every path of section 8 that has an owner or is marked nobody, and the wiki directory.
7. While a run is active and has touched or is scheduled to touch the same repository, the guard also denies it edits to existing files; it may only create new ones. With no path given by the user, new files go under `quick.scratch_dir`.
8. Each task appends one line to `.hfm/run/quick.jsonl`: time, directory, task text, files created or changed, outcome.
9. The role reports with `hfm report done --note "<result>"`, or `hfm report blocked --note "<why this needs a run>"` when the task is too large; the conductor shows the note to the user.

## 8. Ownership rules

Default table, paths relative to the run directory unless noted:

| Path | May write |
| --- | --- |
| `intent.md` | nobody (the engine copies it once) |
| `spec.md`, `steps/*/spec.md` | spec |
| `plan.md` | planner |
| `mockups/**`, `steps/*/mockups/**` | designer |
| `steps/*/.iterations/*/decisions.md` | implementer |
| `steps/*/.iterations/*/review/lanes/<lane>.json` | reviewer of that lane |
| `steps/*/.iterations/*/review/summary.json`, `steps/*/.iterations/*/review/verdict.json`, `.metadata.md` | engine |
| repository files outside the records root, `.hfm/` and the wiki directory | implementer; quick, under section 7.1 |
| `<wiki_dir>/**` in any repository; `AGENTS.md` and `CLAUDE.md` only for the wiki pointer section | documenter |
| `.hfm/**`, `.claude/**` in the workspace and in every registered repository | nobody during a run |

`hfm guard` must deny any write-capable tool call (Write, Edit, NotebookEdit, and Bash commands it can recognise as redirecting into a protected path) whose target the calling role may not write, and return a message naming the owner and the `hfm msg` command to use instead. Bash coverage is best effort and must be documented as such; agent specs deny Bash to roles that do not need it.

## 9. Data formats

### 9.1 Lane file

```json
{
  "lane": "security",
  "model": "claude-sonnet-5-5",
  "iteration": 2,
  "score": 8.0,
  "summary": "one paragraph",
  "findings": [
    {
      "id": "security-1",
      "severity": "critical | major | minor | nit",
      "file": "path/in/repo",
      "line": 42,
      "title": "short",
      "detail": "what is wrong and why",
      "suggestion": "optional"
    }
  ]
}
```

`score` is 0 to 10. Finding ids are unique within an iteration.

### 9.2 summary.json

```json
{
  "iteration": 2,
  "lanes": { "security": { "score": 8.0, "weight": 1.0, "findings": 1 } },
  "missing_lanes": [],
  "average_score": 7.9,
  "threshold": 7.5,
  "counts": { "critical": 0, "major": 2, "minor": 4, "nit": 1 },
  "rule_verdict": "pass | fail",
  "rule_fail_reasons": [],
  "findings": []
}
```

`findings` is the merged list sorted by severity, then lane. `rule_verdict` is what the plain rule would say; it is advisory in decider mode and binding in rule mode. Produced only by `review_summary.py`, with no model call.

### 9.2.1 verdict.json

```json
{
  "iteration": 2,
  "verdict": "pass | fail | ask_user",
  "origin": "decider | rule | hard_fail | user",
  "confidence": 0.86,
  "reason": "one or two sentences",
  "disagrees_with_rule": false
}
```

Written by the engine. When the user overrides (`hfm flow approve`, `hfm flow rerun`), the file is rewritten with origin `user` and the previous verdict kept under `superseded`.

### 9.3 state.json

Holds: run id, run directory, status (`active`, `paused`, `waiting_user`, `done`, `aborted`, `failed`), the flow plan (phase instances with status, origin `decider`/`user`/`rule`, timestamps), per role: terminal address, Claude session id, state, retention; current step and iteration; open questions; branches and commit ids per repository. Written atomically after each transition.

### 9.4 .metadata.md

Rendered by `metadata.py` from state: run id, dates, branches, commit ids per iteration, pull request URLs, decisions with origin, flow overrides, review scores per iteration.

### 9.5 view.json

For the mod: an array of roles with `id`, `label`, `state` (`not_started`, `parked`, `idle`, `working`, `waiting`, `error`), `detail`, plus the current phase, step, iteration, and open questions.

## 10. Sessions and messaging

0. A repository role's first message is the workspace brief for that role followed by the repository's brief for it. A repository role is started in its repository with the run directory added as an extra directory; its effective settings are the workspace settings with that repository's `repo.yaml` applied.
1. Every terminal hfm starts (daemon, roles, review lanes, quick) must be a direct child of the conductor's terminal, started so that it outlives the conductor and sends it no automatic notes. The conductor's address is recorded in state when `hfm chat` starts it, or taken from `HC_TERMINAL_ID` of the first `hfm` command issued from an `hc` terminal. With no such terminal, sessions start without a parent and `hfm status` says so once.
1. Every run terminal must carry labels `hfm.run`, `hfm.role`, and `hfm.step` where relevant, and be named `hfm-<run-short>-<role>[-<lane>]`.
2. The first task is always passed in the launch command. If `hc` reports the first message was not sent, the engine reads the screen, and marks the role waiting for input instead of resending blindly.
3. The engine never sends to a terminal whose status is `blocked`.
4. Messages delivered to a role are wrapped with sender and reply instructions, for example `<hfm from="implementer" reply="hfm msg --to implementer">...</hfm>`.
5. All messages, questions and answers are appended to `events.jsonl`.
6. A role idle for `nudge_after_idle_seconds` without a report is nudged once; if still idle, it becomes `waiting`.
7. Parking stores the Claude session id; resuming uses `claude --resume <id>` with the same labels and name.
8. At run end or abort, no terminal labelled with that run id may remain.

## 11. Mod

1. A pane titled `hfm` showing one box per role in the flow plan, laid out left to right in flow order, review lanes grouped. Live quick sessions appear as boxes set apart from the flow, and are shown even when no run exists.
2. Colours: grey not started or parked, neutral idle, blue working, amber waiting for input, red error. State must also be written as text in the box, so colour is never the only signal.
3. The current phase, step and iteration shown above the boxes.
4. A band above the prompt while any role is waiting for the user, naming the role and how to reach it (`hfm attach spec` or an inline question for relay roles).
5. Refresh within two seconds of a change to `view.json`.
6. A slash command `/hfm` that shows status as text.

## 12. Acceptance

The version is complete when, in a scratch repository:

1. `hfm init` followed by `hfm doctor` succeeds, and every file of section 4 exists.
2. A trivial intent ("add a `--version` flag") runs with spec, plan and design skipped by the decider, one step, one review iteration, and ends at a draft pull request, with the record tree matching section 4 of `design.md`.
3. A two-step intent produces `plan.md`, two step directories, and step 2 starts only after step 1 passes.
4. A review seeded with a real critical finding causes iteration 2; `decisions.md` lists that finding; the second review passes; both `verdict.json` files have origin `decider` and a reason. With the fake decider scripted to answer below `min_confidence`, the run waits for the user instead. With `review.verdict: rule`, the same seeded review fails with origin `rule` and no decider call.
5. An implementer attempt to edit `spec.md` is denied by the guard, and `hfm msg --to spec` results in the spec role editing it.
6. `hfm flow skip review` from the conductor skips the review, and `.metadata.md` records the override with origin `user`.
7. Killing the daemon mid-run and running `hfm status` restores the run with correct role states.
8. The mod shows working, waiting and idle states changing during the run of item 2.
9. `hfm abort` leaves no run terminals in `hc ls`. Before the abort, every run terminal reports the conductor's terminal as its parent, and closing the conductor does not end them.
10. `review_summary.py` and `validate_lane.py` have unit tests covering aggregation, the advisory rule verdict (pass, fail by score, fail by severity), and a missing lane.
11. In a repository with an `openwiki/` directory, a run that changes documented behaviour ends with a separate wiki commit in the pull request; an implementer attempt to edit `openwiki/` is denied.
12. From a documentation workspace with two repositories registered by `hfm repo add`, a two-step intent produces one pull request per code repository and one for the workspace records. Each implementer ran with its own repository's agent spec, and a line placed in one repository's implementer brief appears in that implementer's first message and not in the other's.
13. In that workspace, with `openwiki/` present in one code repository and in the workspace, `targets: auto` produces a wiki commit in that repository's pull request and one in the workspace pull request, and nothing in the other repository.
14. A `repo.yaml` that disables the `style` lane removes that lane from reviews of that repository only; a `repo.yaml` containing `review.max_iterations` is rejected with an error.
15. With no run active, `hfm quick "write a script that prints the row count of data.csv" --wait` returns the result in the main chat, the script exists, no record directory or commit was created, and a follow-up task reaches the same session. During an active run in the same repository, a quick task that tries to edit an existing source file is denied while creating a new file succeeds.
16. On a machine without Go, the install script puts a working `hfm` on `PATH`; `hfm --version` prints the release version; `hfm update --check` reports no newer release.
