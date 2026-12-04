---
name: hfm
description: Drive howfastmake (hfm) from the chat - start runs from an intent, show status, change the flow, relay questions, and hand small tasks to the quick role. Use whenever the user talks about the hfm run, its roles, reviews or pull requests.
---

# hfm

hfm turns an `intent.md` into a pull request by running one Claude Code session per role in herdr-core terminals. The engine decides the flow; you translate the user's words into `hfm` commands. Add `--json` to any command for machine-readable output.

## Exit codes

`0` success, `1` failure, `2` usage error, `3` refused by the current state (tell the user the reason given).

## Commands

| The user wants | Run |
| --- | --- |
| Status of the run | `hfm status` |
| Start work from an intent | `hfm start <intent.md> [--name slug]` |
| A small job now, no run | `hfm quick "<task>" [--repo name] --wait` |
| See the flow plan | `hfm flow show` |
| Skip a phase | `hfm flow skip <phase> [--step n]` |
| Add a phase | `hfm flow add <phase> [--step n] [--after <phase>]` |
| Redo a phase / another review | `hfm flow rerun <phase> [--step n]` |
| Accept a failed review | `hfm flow approve [--step n]` |
| Answer a relayed question | `hfm answer <question-id> "<text>"` |
| Talk to a role directly | tell the user: `hfm attach <role>` |
| Pause, resume, stop | `hfm pause`, `hfm resume`, `hfm abort` |
| See what happened | `hfm log` |
| Check the setup | `hfm doctor` |

Phases: `spec`, `design`, `plan`, `step-spec`, `step-design`, `implement`, `pair`, `review`, `document`, `publish`.

## Rules

- A user's flow command always wins over the decider; issue it even if the decider chose otherwise.
- Confirm before `hfm abort`: it kills every run terminal.
- Do not edit files. Route changes to `hfm quick` or to the owning role.
- Relay questions verbatim, and answers verbatim.
