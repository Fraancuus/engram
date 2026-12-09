# CI test timeout Implementation Plan

> **For agentic workers:** Use superpowers:subagent-driven-development to implement this plan task-by-task.

**Goal:** the CI test step no longer fails when `./eval` runs past Go's 10-minute default.

**Architecture:** one flag and one comment in `.github/workflows/ci.yml`, one sentence in `CLAUDE.md`. No Go code. Specs: `specs/ci-gates/spec.md`; context: `design.md`.

**Tech Stack:** GitHub Actions, `go test`.

---

## Task 1: CI step and docs

- [x] **Step 1:** In `.github/workflows/ci.yml`, change the `go test` step to `go test -race -timeout 20m -coverprofile=cover.out ./...` and add the comment line above it.
- [x] **Step 2:** In `CLAUDE.md` "Slow package", add the sentence naming the 20-minute CI timeout.
- [x] **Step 3:** Parse `ci.yml` as YAML; run `go build ./...` and `golangci-lint run ./...`.
- [x] **Step 4:** Commit `ci: give the CI test step a 20-minute timeout`.

## Task 2: Measurement

- [x] **Step 1:** `go test -race -count=1 -v ./eval/`; take the five slowest `--- PASS` lines.
- [x] **Step 2:** Write them into design.md with the follow-up, if any. Confirm `git diff origin/main -- eval/ cmd/eval/` is empty.
- [x] **Step 3:** Commit `docs(openspec): ...`.
