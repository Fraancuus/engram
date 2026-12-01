The domain package, `mock/` and `cmd/` do not change (design D8), so the order is the adapters
(`neo4j`, then `mcp`), then docs, review and verify. Every Go task runs under `go test -race`.
RED means an assertion fails against the old code, not a compile error.

## 1. Adapter: store (`neo4j/`)

- [x] 1.1 RED then GREEN: `entityNotFound(err error) bool` in `neo4j/store.go` reports a `*neo4jdriver.Neo4jError` with code `Neo.ClientError.Statement.EntityNotFound`, found through `errors.As` (design D2). Proof: `TestEntityNotFound` in `neo4j/store_test.go` (unit, no build tag; table: the code wrapped twice is true; `Neo.ClientError.Statement.SyntaxError`, `Neo.TransientError.Transaction.DeadlockDetected`, a plain error whose text is the code, and nil are false). RED is the stub `return false` failing the true case. Done: red on `entity_not_found,_wrapped_twice`, green after.
- [x] 1.2 RED then GREEN: `(*Store).Link` reruns its unchanged statement while the error is `entityNotFound`, at most `linkAttempts = 3` attempts, and its doc comment says a target deleted during the statement is skipped too (design D1). Proof: `TestStoreLinkSkipsATargetDeletedMidStatement` in `neo4j/graph_integration_test.go` (integration tag; 100 rounds against `Delete` and 100 against `DeleteIfStale`; every `Link` nil, every delete succeeds, no deleted target left, each source has exactly one `LINKS` edge and it points to its kept target). It is run red against today's `Link` first, and the number of failing rounds is reported. `TestStoreLink` and `TestStoreLinkNotFound` still pass. Done: red against old `Link` with 76 of 100 (`Delete`) and 44 of 100 (`DeleteIfStale`) rounds failing; green with 0 of 100 in both subtests on three runs (`-count=3`). The stack must be up and the schema applied: a `SKIP` that names `unavailable` proves nothing. The `remember` requirement in `specs/write-race-safety` is proved by composition, since the handler does not change: this test (`Link` returns nil under the race), plus the existing `TestDoRememberAutoLinkAtThreshold` and `TestDoRememberSupersedesProcedural` (a nil `Link` gives the new id and applies `supersedes`), plus `TestDoRememberLinkErrorIsSanitized` and `TestDoRememberRetriedCorrectionIdempotent` (a failing `Link` and the retry that heals it).

## 2. Adapter: handlers (`mcp/`)

- [x] 2.1 RED then GREEN: `validateRememberScalars` quotes an invalid `type` with `%.32q` (design D4). Proof: `TestDoRememberInvalidTypeEchoCapped` in `mcp/remember_test.go` (100 000 ASCII bytes give exactly 32 quoted; 40 × `語` give 32 runes, unescaped; `reference` gives the old message; the store sees no call). `TestDoRememberValidation` passes unchanged. Done: red on `long_ascii` and `multi-byte`, green after.
- [x] 2.2 RED then GREEN: `doForget` quotes an invalid `mode` with `%.32q` (design D4). Proof: `TestDoForgetInvalidModeEchoCapped` in `mcp/forget_test.go` (the same three inputs, with `nuke` as the short one; no store op runs). `TestDoForgetValidation` passes unchanged. Done: red on `long_ascii` and `multi-byte`, green after.
- [x] 2.3 RED then GREEN: `doForget` answers `forget %q: %w` with `engram.ErrNotFound` itself, not the store's error (design D5). Proof: `TestDoForgetNotFoundHidesStoreText` in `mcp/forget_test.go` (mode `pin` with `PinErr` = `pin "missing": memory not found` gives exactly `forget "missing": memory not found`; mode `hard` with a 256-byte id quotes the whole id; both match `engram.ErrNotFound` with `errors.Is`). `TestDoForgetNotFoundIsLegible` and `TestDoForgetSoftNotFound` pass unchanged. Done: both subtests red, green after; kept (Franco's ruling). Drop this task if Franco answers no to design Open Question 3.

## 3. Docs

- [x] 3.1 `CONTRIBUTING.md`: one sentence after the paragraph on `TestStoreWriterNeverAcknowledgesADeletedRow`. It says that `TestStoreLinkSkipsATargetDeletedMidStatement` is the only guard of `Link`'s rerun, and is rerun with it whenever the Neo4j image changes. Proof: `grep -n "TestStoreLinkSkipsATargetDeletedMidStatement" CONTRIBUTING.md` prints the line. Done (line 83).
- [x] 3.2 Proof that no doc describes the old messages: `grep -rn -E "invalid type|invalid mode|store unavailable" README.md CONTRIBUTING.md docs/demo.md docs/engram-prd-v1.md` prints nothing that quotes these errors. If it does, update that text in this task. Done: the grep printed nothing.

## 4. Review

- [ ] 4.1 `reviewer` agent, `model: opus`, on the Go diff: idiomatic shape of the rerun loop, error wrapping, the missing test case, and whether the tests prove the scenarios in `specs/`.
- [ ] 4.2 `security-auditor` agent on the MCP boundary (`mcp/remember.go`, `mcp/forget.go`: echo caps, no store text in replies) and the Cypher (`Link`: still parameterized, rerun bounded, no new lock).
- [ ] 4.3 Whole-branch review with skeptic agents that try to refute each finding, because `remember`'s auto-link is a write path (`openspec/config.yaml`, verify). Every blocking finding is resolved before 5.x.

## 5. Verify

- [ ] 5.1 `go build ./...`, `go test -race -coverprofile=cover.out ./...` and `golangci-lint run ./...` pass; `graphify update .` is run.
- [ ] 5.2 Integration from Git Bash, with the stack up and `schema/001_init.cypher` applied: `go test -race -count=1 -tags integration -p 2 -v ./...`. No `SKIP` may name `unavailable`. The rows these runs leave in the shared store are counted before and after, and the ones they added are deleted by exact id.
- [ ] 5.3 `git diff --stat origin/main -- eval/ cmd/eval/ cmd/eval-locomo/` prints nothing, so `eval/baseline.json` is untouched. The eval gate runs in CI; no figure can move (design, Context).
