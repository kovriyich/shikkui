# ADR 004: Pinned Baseline `omacom/omarchy v4.6.3` & Milestones as Sole Roadmap

- **Status:** Accepted
- **Date:** 2026-12-25

## Context

`omacom/omarchy` moves fast (100 commits in 4 days on `quattro`, 78 releases in 18 months, 1,472 commits between `v4.5.0` and `v4.6.0`). Chasing moving upstream feature churn while building `shikkui` from `v0.1.0` to `v1.0.0` would constantly shift goalposts and derail core delivery.

Separately, maintaining a hand-edited Markdown roadmap file alongside GitHub Issues and Milestones inevitably causes status drift between prose checklists and actual open issues.

## Decision

1. **Pin the target baseline to `omacom/omarchy v4.6.3`** (`6d6d3af9b7`, recorded in `upstream/lock.json`) for all work through `v1.0.0`.
2. **Defer newer upstream Omarchy releases (`v4.7.0+`) automatically into the `v1.1.0` Milestone:** `upstream-sync.yml` continues classifying new releases (still filtering out ~71–81% Linux-only hardware/boot/systemd churn via `upstream/parity-matrix.yaml` v1.1), while routing new Tier-2 parity issues into `v1.1.0` instead of interrupting `v0.1.0`–`v1.0.0`.
3. **Use GitHub Milestones and Issues as the single source of truth for the roadmap** (`v0.1.0`, `v0.5.0`, `v1.0.0`, `v1.1.0`). Do not create or maintain a separate Markdown roadmap file in the repository.

## Consequences

Every contributor and fresh agent session builds against a fixed, well-documented `v4.6.3` contract until GA, with zero duplicate roadmap files to keep in sync and an already-triaged `v1.1.0` queue waiting the day `v1.0.0` ships.
