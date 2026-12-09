## 1. CI step

- [x] 1.1 Add `-timeout 20m` and a one-line comment to the `go test` step in `.github/workflows/ci.yml`; proof: the YAML parses and the step reads `go test -race -timeout 20m -coverprofile=cover.out ./...`

## 2. Docs

- [x] 2.1 Name the CI timeout in one sentence in `CLAUDE.md`, Verification, "Slow package"; proof: `git diff` shows only that sentence

## 3. Measurement

- [x] 3.1 Run `go test -race -count=1 -v ./eval/` once locally, list the five slowest tests in design.md, and describe any cheap cut as a follow-up; proof: design.md holds the numbers, and `git diff origin/main -- eval/ cmd/eval/` is empty

## 4. Gates

- [x] 4.1 `go build ./...`, `golangci-lint run ./...` and a YAML parse of `ci.yml` pass; proof: the outputs in verify.md
