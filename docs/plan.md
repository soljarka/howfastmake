# howfastmake (hfm): implementation plan

Status: draft for review, 2026-12-04. Implements `spec.md` following `design.md`. Eight milestones, each ending in something runnable. Milestones 1 to 4 give a working single-step loop; 5 to 8 complete the version.

## Repository layout

```
cmd/hfm/                 main, command wiring
internal/
  engine/                daemon, socket server, event loop
  flow/                  flow plan, phase state machine, rules
  hc/                    the only package that talks to herdr-core
  session/               start, park, resume, kill; retention; nudges
  router/                messages, questions, inbox
  decider/               interface, claude backend, jev backend, fake
  records/               paths, scaffolding, ownership table
  guard/                 PreToolUse hook logic
  config/                settings.yaml load and validate
  scripts/               python runner
assets/                  embedded: briefs, agent specs, skill, scripts, schemas, mod
  scripts/*.py  scripts/tests/
docs/                    design.md, spec.md, plan.md
```

Latest stable Go, standard library plus a YAML parser and a CLI library. Python scripts use the standard library only and have their own `unittest` tests.

## Milestones

### M1. Skeleton, init, doctor

- `hfm` binary with command wiring, `--json`, exit codes.
- `config`: load and validate `settings.yaml`.
- `hfm init`: write all embedded assets with a version stamp (first versions of briefs and agent specs may be short).
- `hfm doctor`.

Done when: spec acceptance item 1 passes.

### M2. herdr-core adapter and sessions

- `hc` package: run, send, read, get, ls, kill, rm, label, and an event stream reader, all on `--json` output, with a minimum-version check.
- `session`: launch a role as a child of the conductor terminal (outliving it, without notes), with labels and a first message, detect first-message failure, state mapping, park and resume by Claude session id, cleanup by label.
- A fake `hc` for tests, driven by recorded JSON.

Done when: `hfm` can start a throwaway role session, see it go working then idle, park it, resume it with context intact, and kill it. This milestone also settles risk 2 and 3 of the design.

### M3. Engine, role commands, guard

- Daemon with socket, atomic `state.json`, `events.jsonl`, crash recovery by reconciling with `hc ls`.
- `hfm report`, `hfm msg`, `hfm ask`, `hfm answer`, `hfm context`; caller identification.
- `router` with parked-target resume and message wrapping.
- `hfm guard` and the ownership table; hook wiring in the agent specs.

Done when: two test roles exchange a message through the engine, and spec acceptance items 5 (guard part) and 7 pass. Settles design risk 4.

### M4. Single-step loop: implement and review

- `flow` with a fixed plan: one step `01_main`, phases implement then review.
- Records scaffolding (`scaffold.py`), context bundle builder.
- Implementer and reviewer agent specs and briefs, written properly.
- Review lanes launched concurrently, `validate_lane.py`, `review_summary.py` with tests, the verdict in `rule` mode and `verdict.json`, iteration loop with the `decisions.md` gate, max-iteration stop.
- `hfm start`, `hfm status`, `hfm log`, `hfm abort`.

Done when: spec acceptance items 9 and 10 pass and the rule-mode part of item 4 passes, with the spec given by hand.

### M5. Full flow and the decider

- `decider` with the Claude backend, the fake, and the confidence rule.
- Review verdict by the decider: its context, the three options, hard-fail and missing-lane handling.
- Spec, designer and planner roles; interaction modes `attach`, `relay`, `none`.
- Plan schema and parser, step directories, dependencies, gates.
- Decision points of spec section 7, flow commands (`skip`, `add`, `rerun`, `approve`), pause and resume.
- `metadata.py`.
- Quick role: `hfm quick`, warm session with idle timeout, its guard limits, `quick.jsonl`.

Done when: spec acceptance items 3, 4 and 6 pass, and item 15 passes in a single-repository workspace (the `--repo` case follows in M6).

### M6. Pair programmer, external lane, publish

- Pair role: started with the implementer, approval gate on `report done`.
- Codex lane through the configurable command, skipped with a warning when absent.
- Economy review mode.
- Code repositories: `hfm repo add|ls|rm`, the per-repository footprint, role placement, `--add-dir` for the run records, layered briefs, `repo.yaml` with its key whitelist, `hfm init --upgrade` and the doctor version check.
- Documenter role and `document` phase: `agent` and `cli` modes, `auto` and forced targets with the repository passes before the workspace pass, optional init, wiki ownership in the guard.
- Git branch handling, commit recording, publisher role, `gh pr create`, one pull request per repository.
- Jev decider backend.

Done when: spec acceptance items 2 and 11 to 14 pass end to end.

### M7. Conductor and mod

- `hfm-conductor` agent spec and the `hfm` skill; `hfm chat`.
- `view.json` projection.
- The mod: pane with role boxes, band for waiting roles, `/hfm` command; validated and tested with the mod tooling.

Done when: spec acceptance item 8 passes. If the mod API cannot do the pane as designed, ship `hfm status --watch` and record the gap.

### M8. Hardening

- Observer role.
- Timeouts, nudges, lane retry, decider retry.
- Token usage per role in `.metadata.md` where available.
- A scripted end-to-end test against a scratch repository using the fake decider.
- Distribution: release workflow on version tags (four platform binaries, checksums), `install.sh`, `hfm update`, install hints in doctor.
- README: install, quick start, settings reference.

Done when: all sixteen acceptance items of spec section 12 pass in one scripted session.

## Order and dependencies

M1 → M2 → M3 → M4 are strictly sequential. After M4, M5 and M7 can proceed in parallel (the mod only needs `view.json`), and M6 depends on M5. M8 is last.

## Testing approach

- Unit tests per Go package, with the fake `hc` and fake decider, so the flow rules are tested without any model call.
- Python `unittest` for each script.
- One live smoke test per milestone, run by hand, since it spends tokens.

## Before starting M1

1. Go is upgraded: 1.27.4 through asdf, pinned in `.tool-versions` (done).
2. `hfm` installs to `~/.local/bin/hfm`.
