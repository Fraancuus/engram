# Remember Error Hardening Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task, with superpowers:test-driven-development inside each task. Steps use checkbox (`- [ ]`) syntax for tracking.

> **Literal code in this plan is a proposal, not a spec.** An implementer who shows by probe that a block cannot work returns BLOCKED once, with the evidence, and the orchestrator rules (`CLAUDE.md`, Subagent rules).

**Goal:** `(*neo4j.Store).Link` skips a target deleted while its statement runs, so `remember` answers with the stored id (#40). `remember` and `forget` quote at most 32 runes of an invalid `type` or `mode`, and `forget`'s not-found reply carries no store text (#41).

**Architecture:** `Link` runs its unchanged statement in a loop of at most `len(links) + 2` attempts (the number of link targets plus two), and reruns only while the error is `Neo.ClientError.Statement.EntityNotFound`. That error is recognised by `errors.As` to `*neo4jdriver.Neo4jError` in a new unexported `entityNotFound`. The handlers change one format verb each (`%q` to `%.32q`), and `doForget` wraps `engram.ErrNotFound` itself. The domain package, `mock/` and `cmd/` do not change.

**Tech Stack:** Go 1.26, standard library (`errors`, `fmt`, `sync`, `testing`), `github.com/neo4j/neo4j-go-driver/v5` v5.28.5 (already a dependency), Neo4j `5.26-community` from `docker-compose.yml`. No new dependency.

**Spec:** `openspec/changes/remember-error-hardening/design.md` (D1 to D9) and the delta specs `specs/write-race-safety/spec.md` and `specs/tool-error-text/spec.md`. Tasks: `openspec/changes/remember-error-hardening/tasks.md`.

## Global Constraints

- Branch `feat/remember-error-hardening`. Confirm it with `git branch --show-current` before the first edit. Stage files by name. Never push, rebase, amend or switch branch.
- Edit only `neo4j/store.go`, `neo4j/store_test.go`, `neo4j/graph_integration_test.go`, `mcp/remember.go`, `mcp/remember_test.go`, `mcp/forget.go`, `mcp/forget_test.go` and `CONTRIBUTING.md`. If a step seems to need anything else, stop and report. That includes `mock/`, `eval/`, `cmd/`, `schema/`, the root package, `plans/` and `openspec/changes/archive/`.
- The `Link` statement and its parameters stay exactly as they are (`neo4j/store.go:256-272`). Only the call around it changes.
- At most `len(links) + 2` attempts, no backoff, no sleep. The code string is exactly `Neo.ClientError.Statement.EntityNotFound`, matched on `Neo4jError.Code` after `errors.As`. No string matching on `err.Error()`.
- The only message texts that change are the three in design D4 and D5. No other error text changes.
- RED means an assertion fails against the old code, not a compile error. Where a function is new, a stub step makes the code compile with the old behaviour first.
- No test asserts wall time. The 30 s per-round context in the race test only stops a hang.
- Integration steps run from Git Bash with the stack up (`docker compose up -d --wait`) and `schema/001_init.cypher` applied. A `SKIP` that names `unavailable` proves nothing: report it and stop. Before the first integration run, record the memory ids (`MATCH (m:Memory) RETURN m.id`). After the last run, delete by exact id the rows your runs added and nothing else, and report the counts before, after the runs and after the cleanup. The new race test removes its own rows through `staleRows`.
- Memory on the dev machine is short: run one `go test` command at a time, only the packages a step names.
- After any import edit, `gofmt -l <file>` prints nothing. Edit Go files with the Edit tool.
- Run `graphify update .` after each task that changes Go code.
- Commit messages end with a blank line and a `Co-Authored-By:` trailer for the model that wrote the commit (the second `-m`). Replace `<model>` with that model's name.

## Review Focus

1. **The rerun must be bounded and must stop on any other error.** A loop that reruns on every error would hide an outage for several round trips, and a loop that reruns on nil would run the statement repeatedly. `TestEntityNotFound` pins the classifier. Review the loop shape against Step 1.5: `break` on `!entityNotFound(err)`, which covers nil.
2. **A source deleted mid-statement must still be `engram.ErrNotFound`, not the driver error.** The rerun reaches the existing `count(a) = 0` branch. `TestStoreLinkNotFound` covers the plain case; no test races the source, because no caller can (design D3). (Superseded in review: `TestStoreLinkSourceDeletedMidStatement` now races it; design D9.)
3. **The race test must be red first.** A green run alone does not show that `Link` and the delete overlapped. Step 1.4 runs it against today's `Link` and reports how many rounds failed. Zero failing rounds there means the test does not reach the race: stop and report.
4. **Multi-byte input.** `%.32q` counts runes, not bytes. A byte-based cut would split `語`. `TestDoRememberInvalidTypeEchoCapped/multi-byte` and `TestDoForgetInvalidModeEchoCapped/multi-byte` assert the exact 32-rune quote.
5. **`errors.Is` keeps matching after D5.** Any caller that branches on `engram.ErrNotFound` from `forget` must still see it. `TestDoForgetNotFoundHidesStoreText` asserts it, and `TestDoForgetNotFoundIsLegible` and `TestDoForgetSoftNotFound` stay green.

---

### Task 1: Adapter: store (`neo4j/`)

**Files:**
- Modify: `neo4j/store.go` (imports, lines 3-10; `Link`, lines 247-287; add `entityNotFound` after `recordValue`, which ends at line 709)
- Modify: `neo4j/store_test.go` (imports, line 3; append `TestEntityNotFound`)
- Modify: `neo4j/graph_integration_test.go` (imports, lines 5-13; append `TestStoreLinkSkipsATargetDeletedMidStatement`)

**Interfaces:**
- Consumes: `testStore` (`neo4j/store_integration_test.go:27`), `testDriver` (`neo4j/stats_integration_test.go:282`), `staleRows` (`neo4j/stale_integration_test.go:156`; `n` bare `:Memory` rows aged `at`, removed by exact id in `t.Cleanup`), `rawCount` (`neo4j/mutate_integration_test.go:17`; reads column `c`).
- Produces: `func entityNotFound(err error) bool` (unexported) in package `neo4j`. `(*Store).Link` keeps its signature. Task 2 relies on nothing from this task.

- [ ] **Step 1.1: Write the failing classifier test**

Replace the import line of `neo4j/store_test.go` and append the test:

```go
import (
	"errors"
	"fmt"
	"testing"

	neo4jdriver "github.com/neo4j/neo4j-go-driver/v5/neo4j"
)
```

```go
func TestEntityNotFound(t *testing.T) {
	t.Parallel()
	const code = "Neo.ClientError.Statement.EntityNotFound"
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"entity not found, wrapped twice", fmt.Errorf("link %q: %w", "a",
			fmt.Errorf("run: %w", &neo4jdriver.Neo4jError{Code: code})), true},
		{"another client error", &neo4jdriver.Neo4jError{Code: "Neo.ClientError.Statement.SyntaxError"}, false},
		{"a transient error", &neo4jdriver.Neo4jError{Code: "Neo.TransientError.Transaction.DeadlockDetected"}, false},
		{"plain error with the code as text", errors.New(code), false},
		{"nil", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := entityNotFound(tt.err); got != tt.want {
				t.Errorf("entityNotFound(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
```

Add a stub after `recordValue` in `neo4j/store.go`, so the test compiles and fails on the assertion:

```go
func entityNotFound(err error) bool { return false }
```

- [ ] **Step 1.2: Run it red**

Run: `go test -race -count=1 -run TestEntityNotFound -v ./neo4j/`
Expected: `--- FAIL: TestEntityNotFound/entity_not_found,_wrapped_twice`, and the other four subtests pass.

- [ ] **Step 1.3: Implement the classifier**

In `neo4j/store.go`, add `"errors"` to the import block (lines 3-10, before `"fmt"`), and replace the stub with:

```go
// entityNotFound reports whether err is Neo4j's EntityNotFound: another transaction deleted a
// node after this statement matched it and before the statement wrote to it. The driver does
// not retry it, because it is a client error.
func entityNotFound(err error) bool {
	var ne *neo4jdriver.Neo4jError
	return errors.As(err, &ne) && ne.Code == "Neo.ClientError.Statement.EntityNotFound"
}
```

Run: `go test -race -count=1 -run TestEntityNotFound -v ./neo4j/`
Expected: `--- PASS: TestEntityNotFound` with five passing subtests.

- [ ] **Step 1.4: Write the race test and run it red against today's `Link`**

Add `"sync"` to the imports of `neo4j/graph_integration_test.go` (after `"errors"`) and append:

```go
// TestStoreLinkSkipsATargetDeletedMidStatement races Link against a delete of one of its two
// targets, 100 rounds per delete, on rows two hours old with a one-hour cutoff, so a running
// engramd never sweeps them. Every round Link must return nil and the delete must succeed.
// Afterwards each source must have exactly one LINKS edge, to the target that stayed. A passing
// run does not show that the calls overlapped; the red run against Link without its rerun does
// (design D9). The test asserts no wall time: each round's 30 s context only stops a hang.
func TestStoreLinkSkipsATargetDeletedMidStatement(t *testing.T) {
	s := testStore(t)
	d := testDriver(t)
	now := time.Now().UTC().Truncate(time.Millisecond)
	cutoff := now.Add(-time.Hour)
	const rounds = 100

	for _, tc := range []struct {
		name string
		del  func(ctx context.Context, id engram.MemoryID) error
	}{
		{"Delete", func(ctx context.Context, id engram.MemoryID) error { return s.Delete(ctx, id) }},
		{"DeleteIfStale", func(ctx context.Context, id engram.MemoryID) error {
			deleted, err := s.DeleteIfStale(ctx, id, cutoff)
			if err == nil && !deleted {
				return errors.New("DeleteIfStale kept a stale row")
			}
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Per round: a source, a target that is deleted, and a target that stays.
			ids := staleRows(t, d, 3*rounds, now.Add(-2*time.Hour))
			srcs, gones := make([]string, rounds), make([]string, rounds)
			pairs := make([]map[string]any, rounds)
			linkErrs, delErrs := make([]error, rounds), make([]error, rounds)
			for i := range rounds {
				src, gone, kept := ids[3*i], ids[3*i+1], ids[3*i+2]
				srcs[i], gones[i] = string(src), string(gone)
				pairs[i] = map[string]any{"src": string(src), "kept": string(kept)}
				// A 0 to 2 ms head start, to Link on even rounds and to the delete on odd ones.
				lag := time.Duration(i%3) * time.Millisecond
				linkFirst := i%2 == 0
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				gate := make(chan struct{})
				var wg sync.WaitGroup
				wg.Add(2)
				go func() {
					defer wg.Done()
					<-gate
					if !linkFirst {
						time.Sleep(lag)
					}
					linkErrs[i] = s.Link(ctx, src, []engram.Link{{To: gone, Weight: 0.9}, {To: kept, Weight: 0.9}})
				}()
				go func() {
					defer wg.Done()
					<-gate
					if linkFirst {
						time.Sleep(lag)
					}
					delErrs[i] = tc.del(ctx, gone)
				}()
				close(gate)
				wg.Wait()
				cancel()
			}

			var failed int
			for i := range rounds {
				if linkErrs[i] != nil || delErrs[i] != nil {
					failed++
					t.Errorf("round %d: Link returned %v, %s returned %v; want nil and nil",
						i, linkErrs[i], tc.name, delErrs[i])
				}
			}
			t.Logf("%s: %d of %d rounds failed", tc.name, failed, rounds)
			const goneQ = `MATCH (m:Memory) WHERE m.id IN $ids RETURN count(m) AS c`
			if n := rawCount(t, goneQ, map[string]any{"ids": gones}); n != 0 {
				t.Errorf("%d deleted targets still exist, want 0", n)
			}
			const edgesQ = `MATCH (a:Memory)-[r:LINKS]->() WHERE a.id IN $ids RETURN count(r) AS c`
			if n := rawCount(t, edgesQ, map[string]any{"ids": srcs}); n != rounds {
				t.Errorf("LINKS edges from the sources = %d, want %d (one each)", n, rounds)
			}
			const keptQ = `UNWIND $pairs AS p
MATCH (:Memory {id: p.src})-[r:LINKS]->(:Memory {id: p.kept})
RETURN count(r) AS c`
			if n := rawCount(t, keptQ, map[string]any{"pairs": pairs}); n != rounds {
				t.Errorf("LINKS edges from a source to its kept target = %d, want %d", n, rounds)
			}
		})
	}
}
```

Run (Git Bash, stack up): `go test -race -count=1 -tags integration -run 'TestStoreLinkSkipsATargetDeletedMidStatement' -v ./neo4j/`
Expected: FAIL. Rounds fail with `Neo.ClientError.Statement.EntityNotFound` in both subtests (the issue measured about 60 of 100), and the `t.Logf` line gives the count. Report both counts. If either subtest shows 0 failing rounds, stop and report: the test does not reach the race. If the output shows `SKIP` with `unavailable`, stop.

- [ ] **Step 1.5: Rerun `Link` on `EntityNotFound`**

Replace `Link` in `neo4j/store.go` (lines 247-287, its doc comment included) with this block. The statement and the result handling are unchanged:

```go
// Link creates weighted [:LINKS] edges from `from` to each target, idempotently (MERGE).
// A target that does not exist, including one deleted while the statement runs, is silently
// skipped, and self-links are refused; an empty list is a no-op.
func (s *Store) Link(ctx context.Context, from engram.MemoryID, links []engram.Link) error {
	if len(links) == 0 {
		return nil
	}
	// The write happens in a unit CALL subquery so the outer `a` row survives even when no
	// targets match, letting count(a) distinguish a missing source from zero valid targets.
	const q = `
MATCH (a:Memory {id: $from})
CALL {
  WITH a
  UNWIND $links AS lk
  MATCH (b:Memory {id: lk.to})
  WHERE b.id <> a.id
  MERGE (a)-[r:LINKS]->(b)
  SET r.weight = lk.weight
}
RETURN count(a) AS c`
	rows := make([]map[string]any, len(links))
	for i, l := range links {
		rows[i] = map[string]any{"to": string(l.To), "weight": l.Weight}
	}
	params := map[string]any{"from": string(from), "links": rows}
	// A target deleted after MATCH found it fails the MERGE with EntityNotFound. The failed
	// attempt rolled back, and on the rerun the target no longer matches, so it is skipped like
	// one that was already gone. A deleted source reruns into the count(a) = 0 branch below.
	var res *neo4jdriver.EagerResult
	var err error
	// Each EntityNotFound means one matched node, the source or a target, was deleted and
	// committed, and a deleted node cannot match again. So the loop ends within the source plus
	// every target, plus one final clean attempt.
	attempts := len(links) + 2
	for range attempts {
		res, err = neo4jdriver.ExecuteQuery(ctx, s.driver, q, params, neo4jdriver.EagerResultTransformer)
		if !entityNotFound(err) {
			break
		}
	}
	if entityNotFound(err) {
		return fmt.Errorf("link %q: gave up after %d attempts: %w", from, attempts, err)
	}
	if err != nil {
		return fmt.Errorf("link %q: %w", from, err)
	}
	if len(res.Records) == 0 {
		return fmt.Errorf("link %q: %w", from, engram.ErrNotFound)
	}
	n, err := recordValue[int64](res.Records[0], "c")
	if err != nil {
		return fmt.Errorf("link %q: %w", from, err)
	}
	if n == 0 {
		return fmt.Errorf("link %q: %w", from, engram.ErrNotFound)
	}
	return nil
}
```

Run: `gofmt -l neo4j/` prints nothing, and `go build ./...` succeeds.

- [ ] **Step 1.6: Run the store tests green**

Run: `go test -race -count=1 -run TestEntityNotFound -v ./neo4j/`
Expected: PASS.

Run (Git Bash, stack up): `go test -race -count=1 -tags integration -run 'TestStoreLink(SkipsATargetDeletedMidStatement|NotFound)?$' -v ./neo4j/`
Expected: `--- PASS` for `TestStoreLink`, `TestStoreLinkNotFound`, and both subtests of `TestStoreLinkSkipsATargetDeletedMidStatement`, each logging `0 of 100 rounds failed`. No `SKIP`.

- [ ] **Step 1.7: Commit**

```bash
graphify update .
git add neo4j/store.go neo4j/store_test.go neo4j/graph_integration_test.go
git commit -m "fix(neo4j): Link skips a target deleted during its statement (#40)" -m "Co-Authored-By: <model> <noreply@anthropic.com>"
```

---

### Task 2: Adapter: handlers (`mcp/`)

**Files:**
- Modify: `mcp/remember.go:155`
- Modify: `mcp/forget.go:59` and `:63`
- Modify: `mcp/remember_test.go` (append after `TestDoRememberValidation`, which ends at line 577)
- Modify: `mcp/forget_test.go` (imports, lines 3-11; append two tests)

**Interfaces:**
- Consumes: `testHandlers`, `validRemember` (`mcp/remember_test.go:23`, `:44`), `mock.FakeStore` (`Puts`, `Forgot`, `PinnedIDs`, `Deleted`, `PinErr`, `DeleteErr`), `mock.FakeEmbedder.Last`, `maxContentBytes`, `maxEntityBytes`.
- Produces: the message texts of design D4 and D5. Nothing else depends on them.

- [ ] **Step 2.1: Write the failing echo tests**

Append to `mcp/remember_test.go`:

```go
func TestDoRememberInvalidTypeEchoCapped(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, value, quoted string }{
		{"long ascii", strings.Repeat("x", maxContentBytes), `"` + strings.Repeat("x", 32) + `"`},
		{"multi-byte", strings.Repeat("語", 40), `"` + strings.Repeat("語", 32) + `"`},
		{"short wrong value", "reference", `"reference"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := &mock.FakeStore{}
			emb := &mock.FakeEmbedder{Vec: engram.Vector{1}}
			in := validRemember()
			in.Type = tt.value
			_, err := testHandlers(emb, st).doRemember(context.Background(), in)
			want := "invalid type " + tt.quoted + ": want episodic, semantic, or procedural"
			if err == nil || err.Error() != want {
				t.Fatalf("err = %.80v, want %q", err, want)
			}
			if len(st.Puts) != 0 || emb.Last != "" {
				t.Errorf("an invalid type reached the embedder or the store")
			}
		})
	}
}
```

Append to `mcp/forget_test.go`, and add `"fmt"` to its imports after `"errors"`:

```go
func TestDoForgetInvalidModeEchoCapped(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, value, quoted string }{
		{"long ascii", strings.Repeat("x", maxContentBytes), `"` + strings.Repeat("x", 32) + `"`},
		{"multi-byte", strings.Repeat("語", 40), `"` + strings.Repeat("語", 32) + `"`},
		{"short wrong value", "nuke", `"nuke"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := &mock.FakeStore{}
			_, err := testHandlers(&mock.FakeEmbedder{}, st).doForget(context.Background(), ForgetInput{ID: "id1", Mode: tt.value})
			want := "invalid mode " + tt.quoted + ": want soft, hard, pin, or supersede"
			if err == nil || err.Error() != want {
				t.Fatalf("err = %.80v, want %q", err, want)
			}
			if len(st.Forgot)+len(st.PinnedIDs)+len(st.Deleted) != 0 {
				t.Error("an invalid mode reached the store")
			}
		})
	}
}

func TestDoForgetNotFoundHidesStoreText(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("i", maxEntityBytes)
	tests := []struct {
		name string
		in   ForgetInput
		st   *mock.FakeStore
		want string
	}{
		{"pin, store wording dropped", ForgetInput{ID: "missing", Mode: "pin"},
			&mock.FakeStore{PinErr: fmt.Errorf("pin %q: %w", "missing", engram.ErrNotFound)}, // as the Neo4j store wraps it
			`forget "missing": memory not found`},
		{"hard, id at its bound", ForgetInput{ID: long, Mode: "hard"},
			&mock.FakeStore{DeleteErr: fmt.Errorf("delete %q: %w", long, engram.ErrNotFound)},
			`forget "` + long + `": memory not found`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := testHandlers(&mock.FakeEmbedder{}, tt.st).doForget(context.Background(), tt.in)
			if !errors.Is(err, engram.ErrNotFound) {
				t.Fatalf("err = %v, want it to match engram.ErrNotFound", err)
			}
			if err.Error() != tt.want {
				t.Errorf("err = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}
```

- [ ] **Step 2.2: Run them red**

Run: `go test -race -count=1 -run 'TestDoRememberInvalidTypeEchoCapped|TestDoForgetInvalidModeEchoCapped|TestDoForgetNotFoundHidesStoreText' -v ./mcp/`
Expected: FAIL in `long_ascii` and `multi-byte` of both echo tests, and in both subtests of `TestDoForgetNotFoundHidesStoreText` (today's reply is `forget "missing": pin "missing": memory not found`). `short_wrong_value` passes in both echo tests.

- [ ] **Step 2.3: Cap the echoes and wrap the sentinel**

`mcp/remember.go:155`:

```go
		// %.32q quotes at most 32 runes: type is checked before any length bound.
		return "", 0, fmt.Errorf("invalid type %.32q: want episodic, semantic, or procedural", in.Type)
```

`mcp/forget.go:59`:

```go
		// %.32q quotes at most 32 runes: mode has no length bound.
		return ForgetOutput{}, fmt.Errorf("invalid mode %.32q: want soft, hard, pin, or supersede", in.Mode)
```

`mcp/forget.go:63`:

```go
			// Built from the sentinel, so the reply never carries the store's wording.
			return ForgetOutput{}, fmt.Errorf("forget %q: %w", id, engram.ErrNotFound)
```

- [ ] **Step 2.4: Run the handler tests green**

Run: `go test -race -count=1 -run 'TestDoRememberInvalidTypeEchoCapped|TestDoForgetInvalidModeEchoCapped|TestDoForgetNotFoundHidesStoreText|TestDoRememberValidation|TestDoForget' -v ./mcp/`
Expected: PASS for all, including the unchanged `TestDoRememberValidation`, `TestDoForgetValidation`, `TestDoForgetNotFoundIsLegible`, `TestDoForgetSoftNotFound` and `TestDoForgetStoreErrorSanitized`.

Run: `go test -race -count=1 ./mcp/`
Expected: `ok`.

- [ ] **Step 2.5: Commit**

```bash
graphify update .
git add mcp/remember.go mcp/remember_test.go mcp/forget.go mcp/forget_test.go
git commit -m "fix(mcp): cap echoed type and mode, drop store text from forget not-found (#41)" -m "Co-Authored-By: <model> <noreply@anthropic.com>"
```

---

### Task 3: Docs

**Files:**
- Modify: `CONTRIBUTING.md` (the paragraph at lines 75-81)

- [ ] **Step 3.1: Name the new guard**

Append this sentence to the paragraph that ends at `CONTRIBUTING.md:81`, after "then restore them.":

```markdown
`TestStoreLinkSkipsATargetDeletedMidStatement` is likewise the only guard of `Link`'s rerun when
a target is deleted while its statement runs; rerun it with the other on an image change.
```

Run: `grep -n "TestStoreLinkSkipsATargetDeletedMidStatement" CONTRIBUTING.md`
Expected: one line.

- [ ] **Step 3.2: Check that no doc quotes the old messages**

Run: `grep -rn -E "invalid type|invalid mode|store unavailable" README.md CONTRIBUTING.md docs/demo.md docs/engram-prd-v1.md`
Expected: no line that quotes these errors. If one does, update it in this step.

- [ ] **Step 3.3: Commit**

```bash
git add CONTRIBUTING.md
git commit -m "docs: name the Link race test as the guard of its rerun" -m "Co-Authored-By: <model> <noreply@anthropic.com>"
```

---

### Task 4: Review and verify

The orchestrator runs this task. Implementers do not dispatch agents.

- [ ] **Step 4.1: Reviews**

- `reviewer` agent, `model: opus`, on `git diff origin/main...HEAD -- '*.go'`: the loop shape (Review Focus 1), error wrapping, test coverage against the scenarios in `specs/`.
- `security-auditor` agent on `mcp/remember.go`, `mcp/forget.go` (echo caps, no store text in replies) and `neo4j/store.go` `Link` (parameterized, bounded, no new lock).
- A whole-branch review with skeptic agents that try to refute each finding, since `remember`'s auto-link is a write path.

Expected: every blocking finding is resolved, and the fix diffs get a scoped re-review.

- [ ] **Step 4.2: Gates**

Run: `go build ./...`, then `go test -race -coverprofile=cover.out ./...`, then `golangci-lint run ./...`, then `graphify update .`
Expected: all pass. `./eval` takes 5 to 6.5 minutes under `-race`.

- [ ] **Step 4.3: Integration**

Run (Git Bash, stack up, schema applied): `go test -race -count=1 -tags integration -p 2 -v ./...`
Expected: every package `ok`, no `SKIP` that names `unavailable`. Report the row counts before, after the runs and after the cleanup (Global Constraints).

- [ ] **Step 4.4: The eval is untouched**

Run: `git diff --stat origin/main -- eval/ cmd/eval/ cmd/eval-locomo/`
Expected: no output. CI runs the eval gate.

After this plan, `/visual-plan` runs on `plan.md` and `design.md` into `plans/remember-error-hardening/` for Franco's review. Every decision from that review goes back into `design.md` and `plan.md` before apply.

Franco's rulings (2026-12-01), recorded in `design.md` Open Questions: (1) approach A, the rerun in `Store.Link`; (2) three attempts, no backoff (superseded in review: targets plus two, see design Open Question 2); (3) the `forget` not-found rewrite (D5, task 2.3) stays in this PR.
