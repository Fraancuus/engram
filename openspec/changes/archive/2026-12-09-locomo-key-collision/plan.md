# Plan: locomo-key-collision

Spec: `specs/eval-external-check/spec.md`. Design: `design.md`.

1. Add the three rows and a `other` column to `TestLoadSessionsAndDates` in `eval/locomo/locomo_test.go`. Run `go test ./eval/locomo -run TestLoadSessionsAndDates`: the two duplicate rows fail with "Load accepted the conversation".
2. Rewrite `sessionKeys` in `eval/locomo/locomo.go` as a sorted walk with a `kind+n` to first-key map. Re-run: green. Commit `fix(eval/locomo): ...`.
3. Load the pinned file in a throwaway test and compare `Stats` to `pinned.want` (not committed).
4. Gates: `gofmt -l .`, `go build ./...`, `go vet ./...`, `go test -race -count=1 ./eval/locomo ./cmd/eval-locomo`, `golangci-lint run ./...`.
