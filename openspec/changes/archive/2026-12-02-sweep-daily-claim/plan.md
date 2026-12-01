# Sweep Daily Claim Implementation Plan

> **Numbering:** `tasks.md` 1.1-1.3 = Task 1 here; 2.1 = Task 2 Steps 2.1-2.7; 2.2 = Task 2 Steps 2.8-2.12; 3.1 = Task 3; 4.1-4.2 = Task 4; 5.x and 6.x = Tasks 5 and 6.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task, with superpowers:test-driven-development inside each task. Steps use checkbox (`- [ ]`) syntax for tracking.

> **Literal code in this plan is a proposal, not a spec.** An implementer who shows by probe that a block cannot work returns BLOCKED once, with the evidence, and the orchestrator rules (`CLAUDE.md`, Subagent rules). Every block below was dry-run on 2026-12-01 in a scratch copy of `7bb8252` against the dev stack: it compiles, `golangci-lint` reports 0 issues with and without the integration tag, and each red state named here failed as stated. One exception: TEI was down, so `TestStdioAllTools` (Task 3) was not run; the startup line was checked by running the scratch binary with stdin closed.

**Goal:** Processes that share a store take turns sweeping it: each tries every hour, and at most one granted run per 24 hours prunes, decided by one atomic statement on an `:OpsState` node in Neo4j.

**Architecture:** `schema/001_init.cypher` gains a uniqueness constraint on `:OpsState(key)`. `(*neo4j.Store).ClaimRun` runs one lock-first `MERGE` statement that records `now` and grants the claim when the last run is at least `window` old. `sweep` defines `type Claim func(ctx, now) (bool, error)`; `Run` passes it to `tick`, which asks it with the clock's `now` and sweeps with the same `now` only on a grant, draining a backlog in up to 24 passes. `cmd/engramd` wires a closure over `store.ClaimRun` by hand. The domain package, `mock/`, `mcp/` and the eval do not change.

**Tech Stack:** Go 1.26, standard library (`context`, `fmt`, `log/slog`, `sync`, `testing/synctest`, `time`), `github.com/neo4j/neo4j-go-driver/v5` v5.28.5 (already a dependency), Neo4j `5.26-community` from `docker-compose.yml`. No new dependency.

**Spec:** `openspec/changes/sweep-daily-claim/design.md` (D1 to D11) and the delta specs `specs/ops-state/spec.md` and `specs/sweep-schedule/spec.md`. Tasks: `openspec/changes/sweep-daily-claim/tasks.md`.

## Global Constraints

- Branch `feat/sweep-daily-claim`. Confirm it with `git branch --show-current` before the first edit. Stage files by name. Never push, rebase, amend or switch branch.
- Edit only `schema/001_init.cypher`, `neo4j/store.go`, `neo4j/claim_integration_test.go` (new), `sweep/sweep.go`, `sweep/sweep_test.go`, `cmd/engramd/main.go`, `cmd/engramd/stdio_integration_test.go`, `README.md`, `CLAUDE.md`, `CONTRIBUTING.md`, `docs/demo.md` and `docs/engram-prd-v1.md`. If a step seems to need anything else, stop and report. That includes `engram.go`, `mock/`, `mcp/`, `eval/`, `cmd/eval/`, `cmd/eval-locomo/`, `plans/` and `openspec/changes/archive/`.
- `sweep.New`, `SweepOnce`'s signature and result, and `Pruner` do not change. The eval calls them (`eval/arm.go:215`, `eval/locomo/run.go:122`).
- `sweep/sweep.go` never calls `time.Now`. `ClaimRun` never reads the database clock (`datetime()`); it stores the caller's `now`, converted with `.UTC()`.
- The claim statement is exactly the one in design D2: `MERGE`, the `SET o.claim_lock = true` / `REMOVE o.claim_lock` pair, then the `WHERE`. All values are parameters.
- RED means an assertion fails against the old code, not a compile error. Where a function is new, a stub step makes it compile with the wrong behaviour first.
- No test asserts wall time.
- Integration steps run from Git Bash with the stack up (`docker compose up -d --wait`) and the new `schema/001_init.cypher` applied. A `SKIP` that names `unavailable` proves nothing: report it and stop. The claim tests use keys that start with `claim-test-` and delete them by exact key in `t.Cleanup`; they never touch the key `sweep`.
- Memory on the dev machine is short: run one `go test` command at a time, only the packages a step names. `./eval` is never run under `-race` here; Task 6 runs the eval binary.
- After any import edit, `gofmt -l <file>` prints nothing. Edit Go files with the Edit tool.
- Run `graphify update .` after each task that changes Go code.
- Commit messages end with a blank line and a `Co-Authored-By:` trailer for the model that wrote the commit (the second `-m`). Replace `<model>` with that model's name.
- Task 2 Steps 2.8 to 2.12 (the drain) are dropped if Franco answers no to design Open Question 1. Then `tick` calls `SweepOnce` once, as today, and `TestTickDrain` is not added.

## Review Focus

1. **The claim must be exclusive on an existing node, not only on the first create.** Without the dummy write, every concurrent caller reads the old `last_run_at` and is granted, and the first-create case still passes because the constraint serializes it. Step 1.12 runs `TestStoreClaimRunExclusive` with the pair removed: `old run recorded` must fail (dry run: 50 of 50 rounds). Zero failing rounds means the test does not reach the race: stop and report.
2. **A wall-clock `now` is in the `Local` zone, and the driver refuses it.** `systemClock` returns `time.Now()`. `TestStoreClaimRunWindow/a_now_in_the_local_zone` pins the `.UTC()` conversion (Step 1.8).
3. **A denied claim must not run a pass, record stats or log.** It is 23 of 24 tries a day. `TestTickClaimDenied` logs at Debug into a buffer and asserts it stays empty.
4. **The drain must end.** `mock.FakeStore` returns the same candidates on every read, so a loop that only checks `pruned > 0` never stops. `TestTickDrain/full batches stop at the bound` asserts exactly 24 reads.
5. **The eval must not move.** `SweepOnce` becomes a wrapper over `pass`. Task 6 compares `go run ./cmd/eval --ci` with `main` apart from the p50 and p95 columns (dry run: equal).

---

### Task 1: Schema and adapter: store (`schema/`, `neo4j/`)

**Files:**
- Modify: `schema/001_init.cypher` (append after line 21)
- Modify: `neo4j/store.go` (add `ClaimRun` after `PruneCandidates`, which ends at line 546)
- Create: `neo4j/claim_integration_test.go`

**Interfaces:**
- Consumes: `testStore` (`neo4j/store_integration_test.go:27`), `testDriver` (`neo4j/stats_integration_test.go:282`), `recordValue[T]` (`neo4j/store.go:717`).
- Produces: `func (s *Store) ClaimRun(ctx context.Context, job string, now time.Time, window time.Duration) (bool, error)` in package `neo4j`. Task 3 calls it.

- [ ] **Step 1.1: Record the store's state**

From Git Bash:

```bash
docker compose exec -T neo4j cypher-shell --format plain "SHOW CONSTRAINTS YIELD name RETURN collect(name) AS c; MATCH (o:OpsState) RETURN count(o) AS ops, collect(o.key) AS keys;"
```

Report both lines. On the dev stack of 2026-12-01 they read `["entity_id", "memory_id"]` and `0, []`.

- [ ] **Step 1.2: Append the constraint**

Append to `schema/001_init.cypher`:

```cypher

// Operational state beside the memories: one node per periodic job, keyed by job name (the
// sweep's last run). Not a memory; no query over :Memory reads it.
CREATE CONSTRAINT ops_state_key IF NOT EXISTS
  FOR (o:OpsState) REQUIRE o.key IS UNIQUE;
```

- [ ] **Step 1.3: Apply it twice**

```bash
for i in 1 2; do docker compose exec -T neo4j cypher-shell < schema/001_init.cypher; echo "apply $i exit=$?"; done
docker compose exec -T neo4j cypher-shell --format plain "SHOW CONSTRAINTS YIELD name RETURN collect(name) AS c;"
```

Expected: `apply 1 exit=0`, `apply 2 exit=0`, and the list holds `ops_state_key` once.

- [ ] **Step 1.4: Write the window test**

Create `neo4j/claim_integration_test.go`:

```go
//go:build integration

package neo4j_test

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	eneo4j "github.com/Fraancuus/engram/neo4j"
	neo4jdriver "github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

// claimT0 is the virtual time the claim tests start from; ClaimRun never reads a clock.
var claimT0 = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

const claimWindow = 24 * time.Hour

// claimKeys returns n throwaway job keys and deletes their :OpsState nodes by exact key when the
// test ends, so the real "sweep" job is never touched.
func claimKeys(t *testing.T, d neo4jdriver.DriverWithContext, name string, n int) []string {
	t.Helper()
	keys := make([]string, n)
	for i := range keys {
		keys[i] = fmt.Sprintf("claim-test-%s-%d-%d", name, time.Now().UnixNano(), i)
	}
	t.Cleanup(func() {
		_, _ = neo4jdriver.ExecuteQuery(context.Background(), d,
			`UNWIND $keys AS k MATCH (o:OpsState {key: k}) DETACH DELETE o`,
			map[string]any{"keys": keys}, neo4jdriver.EagerResultTransformer)
	})
	return keys
}

// opsState reads the nodes of key: how many there are, and the last run and property names of one.
func opsState(t *testing.T, d neo4jdriver.DriverWithContext, key string) (nodes int64, last time.Time, props []string) {
	t.Helper()
	res, err := neo4jdriver.ExecuteQuery(context.Background(), d, `
MATCH (o:OpsState {key: $key})
RETURN count(o) AS c, max(o.last_run_at) AS last, collect(keys(o))[0] AS props`,
		map[string]any{"key": key}, neo4jdriver.EagerResultTransformer)
	if err != nil {
		t.Fatalf("read ops state %q: %v", key, err)
	}
	rec := res.Records[0]
	c, _ := rec.Get("c")
	nodes = c.(int64)
	if v, _ := rec.Get("last"); v != nil {
		last = v.(time.Time)
	}
	if v, _ := rec.Get("props"); v != nil {
		for _, p := range v.([]any) {
			props = append(props, p.(string))
		}
	}
	slices.Sort(props)
	return nodes, last, props
}

func TestStoreClaimRunWindow(t *testing.T) {
	s := testStore(t)
	d := testDriver(t)
	ctx := context.Background()
	keys := claimKeys(t, d, "window", 4)

	// One job, claimed in order; each row states the claim's time and what it must leave behind.
	for _, step := range []struct {
		name     string
		now      time.Time
		want     bool
		wantLast time.Time
	}{
		{"first claim", claimT0, true, claimT0},
		{"inside the window", claimT0.Add(time.Hour), false, claimT0},
		{"one nanosecond before the window ends", claimT0.Add(claimWindow - time.Nanosecond), false, claimT0},
		{"window boundary", claimT0.Add(claimWindow), true, claimT0.Add(claimWindow)},
	} {
		got, err := s.ClaimRun(ctx, keys[0], step.now, claimWindow)
		if err != nil || got != step.want {
			t.Fatalf("%s: ClaimRun = (%v, %v), want (%v, nil)", step.name, got, err, step.want)
		}
		if n, last, _ := opsState(t, d, keys[0]); n != 1 || !last.Equal(step.wantLast) {
			t.Fatalf("%s: %d nodes, last_run_at %v; want 1 and %v", step.name, n, last, step.wantLast)
		}
	}
	if _, _, props := opsState(t, d, keys[0]); !slices.Equal(props, []string{"key", "last_run_at"}) {
		t.Errorf("claimed node properties = %v, want [key last_run_at]", props)
	}

	t.Run("a run recorded by a clock ahead", func(t *testing.T) {
		if ok, err := s.ClaimRun(ctx, keys[1], claimT0.Add(72*time.Hour), claimWindow); !ok || err != nil {
			t.Fatalf("seed claim = (%v, %v)", ok, err)
		}
		if ok, err := s.ClaimRun(ctx, keys[1], claimT0.Add(claimWindow), claimWindow); ok || err != nil {
			t.Fatalf("claim behind the record = (%v, %v), want (false, nil)", ok, err)
		}
		if _, last, _ := opsState(t, d, keys[1]); !last.Equal(claimT0.Add(72 * time.Hour)) {
			t.Errorf("last_run_at = %v, want the record unchanged", last)
		}
	})
	t.Run("a now in the local zone", func(t *testing.T) {
		ok, err := s.ClaimRun(ctx, keys[2], claimT0.In(time.Local), claimWindow)
		if !ok || err != nil {
			t.Fatalf("ClaimRun = (%v, %v), want (true, nil)", ok, err)
		}
		if _, last, _ := opsState(t, d, keys[2]); !last.Equal(claimT0) {
			t.Errorf("last_run_at = %v, want the same instant as %v", last, claimT0)
		}
	})
	t.Run("a cancelled context", func(t *testing.T) {
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		if ok, err := s.ClaimRun(cctx, keys[3], claimT0, claimWindow); ok || err == nil {
			t.Fatalf("ClaimRun = (%v, %v), want (false, an error)", ok, err)
		}
	})
}
```

`sync` and `eneo4j` are first used in Step 1.10: leave both imports out of this step and add them there.

- [ ] **Step 1.5: Add the stub**

Append to `neo4j/store.go` after `PruneCandidates`:

```go
// ClaimRun is a stub until Step 1.7.
func (s *Store) ClaimRun(ctx context.Context, job string, now time.Time, window time.Duration) (bool, error) {
	return true, nil
}
```

- [ ] **Step 1.6: Run the window test, expect RED**

Run: `go test -race -count=1 -tags integration -run 'TestStoreClaimRunWindow' -v ./neo4j/`
Expected: FAIL at `inside the window: ClaimRun = (true, <nil>), want (false, nil)`. Report the line.

- [ ] **Step 1.7: Implement `ClaimRun`**

Replace the stub with:

```go
// ClaimRun records now as the last run of job and reports true when no run of job is recorded or
// the recorded one is at or before now minus window. Otherwise it reports false and records
// nothing. With the ops_state_key constraint of schema/001_init.cypher in place, exactly one of
// several callers that claim the same job at once is granted. now comes from the caller's clock;
// the statement never reads the database clock.
func (s *Store) ClaimRun(ctx context.Context, job string, now time.Time, window time.Duration) (bool, error) {
	// The SET and REMOVE take the node's write lock before the WHERE reads last_run_at, as in
	// DeleteIfStale, and leave no property behind. Without them every concurrent caller reads the
	// old time and is granted. MERGE under the uniqueness constraint makes the first claim of a
	// job exclusive as well; without the constraint each concurrent first caller creates a node.
	const q = `
MERGE (o:OpsState {key: $key})
SET o.claim_lock = true
REMOVE o.claim_lock
WITH o
WHERE o.last_run_at IS NULL OR o.last_run_at <= $notBefore
SET o.last_run_at = $now
RETURN count(o) AS claimed`
	// The driver refuses a time in the Local zone, which is what a wall clock returns.
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q, map[string]any{
		"key": job, "now": now.UTC(), "notBefore": now.Add(-window).UTC(),
	}, neo4jdriver.EagerResultTransformer)
	if err != nil {
		return false, fmt.Errorf("claim run %q: %w", job, err)
	}
	// count(o) always returns one row, so none is a malformed result.
	if len(res.Records) == 0 {
		return false, fmt.Errorf("claim run %q: no result row", job)
	}
	n, err := recordValue[int64](res.Records[0], "claimed")
	if err != nil {
		return false, fmt.Errorf("claim run %q: %w", job, err)
	}
	return n > 0, nil
}
```

- [ ] **Step 1.8: Show the `.UTC()` is load-bearing, then run GREEN**

Change `"now": now.UTC(), "notBefore": now.Add(-window).UTC(),` to `"now": now, "notBefore": now.Add(-window),` and run the Step 1.6 command.
Expected: FAIL in `a_now_in_the_local_zone` with `Neo.ClientError.Request.Invalid (... Illegal zone identifier: "Local")`. Report it, restore the `.UTC()` calls, and run again.
Expected: PASS, all three subtests.

- [ ] **Step 1.9: Commit**

```bash
git add schema/001_init.cypher neo4j/store.go neo4j/claim_integration_test.go
git commit -m "feat(neo4j): ClaimRun records a job's last run on an OpsState node" -m "Co-Authored-By: <model> <noreply@anthropic.com>"
```

- [ ] **Step 1.10: Write the exclusivity test**

Add `"sync"` and `eneo4j "github.com/Fraancuus/engram/neo4j"` to the imports and append:

```go
func TestStoreClaimRunExclusive(t *testing.T) {
	stores := []*eneo4j.Store{testStore(t), testStore(t)} // two drivers, as two engramd processes
	d := testDriver(t)
	ctx := context.Background()
	res, err := neo4jdriver.ExecuteQuery(ctx, d,
		`SHOW CONSTRAINTS YIELD name WHERE name = 'ops_state_key' RETURN count(*) AS c`,
		nil, neo4jdriver.EagerResultTransformer)
	if err != nil {
		t.Fatalf("show constraints: %v", err)
	}
	if c, _ := res.Records[0].Get("c"); c.(int64) != 1 {
		t.Fatal("constraint ops_state_key is missing: apply schema/001_init.cypher")
	}

	const callers, rounds = 20, 50
	for _, tc := range []struct {
		name string
		old  bool // a run older than the window is recorded before the round
	}{{"node missing", false}, {"old run recorded", true}} {
		t.Run(tc.name, func(t *testing.T) {
			bad := 0
			for r, key := range claimKeys(t, d, "exclusive", rounds) {
				if tc.old {
					if ok, err := stores[0].ClaimRun(ctx, key, claimT0.Add(-25*time.Hour), claimWindow); !ok || err != nil {
						t.Fatalf("round %d: seed claim = (%v, %v)", r, ok, err)
					}
				}
				granted := make([]bool, callers)
				errs := make([]error, callers)
				start := make(chan struct{})
				var wg sync.WaitGroup
				for i := range callers {
					wg.Add(1)
					go func() {
						defer wg.Done()
						<-start
						now := claimT0.Add(time.Duration(i) * time.Millisecond)
						granted[i], errs[i] = stores[i%2].ClaimRun(ctx, key, now, claimWindow)
					}()
				}
				close(start)
				wg.Wait()
				n := 0
				for i := range callers {
					if errs[i] != nil {
						t.Fatalf("round %d caller %d: %v", r, i, errs[i])
					}
					if granted[i] {
						n++
					}
				}
				if nodes, _, _ := opsState(t, d, key); n != 1 || nodes != 1 {
					bad++
					t.Errorf("round %d: %d of %d callers granted, %d nodes; want 1 and 1", r, n, callers, nodes)
				}
			}
			if bad > 0 {
				t.Logf("%d of %d rounds not exclusive", bad, rounds)
			}
		})
	}
}
```

- [ ] **Step 1.11: Run it GREEN**

Run: `go test -race -count=1 -tags integration -run 'TestStoreClaimRunExclusive' -v ./neo4j/`
Expected: PASS, both subtests (dry run: 5.7 s).

- [ ] **Step 1.12: Break the lock, expect RED, restore**

Delete the lines `SET o.claim_lock = true` and `REMOVE o.claim_lock` from `ClaimRun`'s statement and run the Step 1.11 command.
Expected: FAIL in `old_run_recorded` with `N of 50 rounds not exclusive` (dry run: 50 of 50, every caller granted); `node_missing` still passes, because the constraint serializes the first create. Report N. Restore the two lines and run Step 1.11 again: PASS.

- [ ] **Step 1.13: Lint, graph, commit**

```bash
gofmt -l neo4j/ && golangci-lint run --build-tags integration ./neo4j/... && graphify update .
git add neo4j/claim_integration_test.go
git commit -m "test(neo4j): the claim is exclusive under 20 concurrent callers" -m "Co-Authored-By: <model> <noreply@anthropic.com>"
```

Expected: `gofmt` prints nothing, lint `0 issues.`

---

### Task 2: Adapter: sweep (`sweep/`)

**Files:**
- Modify: `sweep/sweep.go` (doc and `Claim` before `Sweeper`, line 25; `SweepOnce`, lines 66-94; `Run` and `tick`, lines 96-136; the `record` comment, lines 138-139)
- Modify: `sweep/sweep_test.go` (`startRun`, lines 286-296; every `s.tick(context.Background())`; `TestRunCancelledDuringFirstDelay`, lines 339-349; append the new tests)

**Interfaces:**
- Consumes: nothing from Task 1.
- Produces: `type Claim func(ctx context.Context, now time.Time) (granted bool, err error)` and `func (s *Sweeper) Run(ctx context.Context, firstDelay time.Duration, claim Claim)`. Task 3 calls `Run` with a closure. Unexported: `func (s *Sweeper) tick(ctx context.Context, claim Claim)`, `func (s *Sweeper) pass(ctx context.Context, now time.Time) (pruned, read int, err error)`, `const maxPassesPerRun = 24`.

- [ ] **Step 2.1: Change the signatures, with the claim ignored**

In `sweep/sweep.go`, before `// Sweeper periodically hard-prunes decayed memories.`:

```go
// Claim asks whether this process may sweep at now. Run consumes it; engramd implements it with a
// closure over (*neo4j.Store).ClaimRun, so processes that share a store take turns. A false result
// means another process has swept within the window.
type Claim func(ctx context.Context, now time.Time) (granted bool, err error)
```

Change `func (s *Sweeper) Run(ctx context.Context, firstDelay time.Duration)` to take `claim Claim` as its third parameter, and both `s.tick(ctx)` calls in it to `s.tick(ctx, claim)`. Change `func (s *Sweeper) tick(ctx context.Context)` to `func (s *Sweeper) tick(ctx context.Context, claim Claim)` and leave its body as it is.

So the tree keeps building, `cmd/engramd/main.go:83` becomes `sweeper.Run(ctx, sweepFirstDelay, nil)`: a nil claim sweeps on every tick, today's behaviour. Task 3 replaces the nil.

- [ ] **Step 2.2: Update the existing tests**

In `sweep/sweep_test.go`:
- every `s.tick(context.Background())` becomes `s.tick(context.Background(), nil)` (9 call sites);
- `func startRun(s *Sweeper, firstDelay time.Duration) (stop func())` takes `claim Claim` as its third parameter and calls `s.Run(ctx, firstDelay, claim)`;
- every `startRun(s, time.Minute)` and `startRun(s, 0)` passes `nil` as the third argument, except in `TestRunCancelledDuringFirstDelay`, which becomes:

```go
func TestRunCancelledDuringFirstDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := runSweeper(fixedClock{}, 0)
		c := &claimRec{granted: true}
		stop := startRun(s, time.Minute, c.claim)
		time.Sleep(30 * time.Second)
		stop() // returns only when Run has returned
		if got := s.Stats(); got != (engram.SweepStats{}) {
			t.Fatalf("Stats() = %+v after cancelling inside the first delay, want zero", got)
		}
		if calls, _ := c.state(); calls != 0 {
			t.Fatalf("claim asked %d times inside the first delay, want 0", calls)
		}
	})
}
```

- [ ] **Step 2.3: Write the claim tests**

Append to `sweep/sweep_test.go`:

```go
// claimRec is a Claim that answers granted and err, counts its calls and keeps the last now it
// was asked with. The mutex keeps it race-clean when Run calls it from its own goroutine.
type claimRec struct {
	mu      sync.Mutex
	calls   int
	lastNow time.Time
	granted bool
	err     error
	panics  bool
}

func (c *claimRec) claim(_ context.Context, now time.Time) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	c.lastNow = now
	if c.panics {
		panic("claim boom")
	}
	return c.granted, c.err
}

func (c *claimRec) state() (calls int, lastNow time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls, c.lastNow
}

func (c *claimRec) grant() { c.mu.Lock(); c.granted = true; c.mu.Unlock() }

// debugSweeper logs every level into logs, so a test can assert that nothing was logged.
func debugSweeper(p Pruner, d engram.DecayModel, c engram.Clock, batch int, logs *bytes.Buffer) *Sweeper {
	return New(p, d, c, time.Hour, 30*24*time.Hour, 0.02, batch,
		slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
}

func TestTickClaimGranted(t *testing.T) {
	t.Parallel()
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}
	s := statsSweeper(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0})
	c := &claimRec{granted: true}
	s.tick(context.Background(), c.claim)
	if calls, now := c.state(); calls != 1 || !now.Equal(statsT0) {
		t.Fatalf("claim asked %d times at %v, want once at the injected clock's %v", calls, now, statsT0)
	}
	if want := statsT0.Add(-30 * 24 * time.Hour); !p.PruneBefore.Equal(want) {
		t.Errorf("pass cutoff = %v, want the claim's now minus grace, %v", p.PruneBefore, want)
	}
	want := engram.SweepStats{LastRunAt: statsT0, LastPruned: 1, TotalPruned: 1}
	if got := s.Stats(); got != want {
		t.Errorf("Stats() = %+v, want %+v", got, want)
	}
}

func TestTickClaimDenied(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}
	s := debugSweeper(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0}, 100, &logs)
	c := &claimRec{granted: false}
	s.tick(context.Background(), c.claim)
	if calls, _ := c.state(); calls != 1 {
		t.Fatalf("claim asked %d times, want 1", calls)
	}
	if !p.PruneBefore.IsZero() || len(p.Deleted) != 0 {
		t.Errorf("a denied claim ran a pass: cutoff %v, deletes %v", p.PruneBefore, p.Deleted)
	}
	if got := s.Stats(); got != (engram.SweepStats{}) {
		t.Errorf("Stats() = %+v, want zero", got)
	}
	if logs.Len() != 0 {
		t.Errorf("a denied claim logged:\n%s", logs.String())
	}
}

func TestTickClaimError(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}
	s := debugSweeper(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0}, 100, &logs)
	s.tick(context.Background(), (&claimRec{err: errors.New("neo4j down")}).claim)
	if !p.PruneBefore.IsZero() || len(p.Deleted) != 0 {
		t.Errorf("a failed claim ran a pass: cutoff %v, deletes %v", p.PruneBefore, p.Deleted)
	}
	if got := s.Stats(); got != (engram.SweepStats{}) {
		t.Errorf("Stats() = %+v, want zero", got)
	}
	if n := strings.Count(logs.String(), "level=ERROR"); n != 1 || !strings.Contains(logs.String(), "neo4j down") {
		t.Errorf("want one error record naming the cause, got %d:\n%s", n, logs.String())
	}
}

func TestTickClaimPanicRecovered(t *testing.T) {
	t.Parallel()
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}
	s := statsSweeper(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0})
	s.tick(context.Background(), (&claimRec{panics: true}).claim)
	if !p.PruneBefore.IsZero() || s.Stats() != (engram.SweepStats{}) {
		t.Fatalf("a panicking claim ran a pass or recorded: cutoff %v, stats %+v", p.PruneBefore, s.Stats())
	}
	s.tick(context.Background(), (&claimRec{granted: true}).claim)
	if got := s.Stats().TotalPruned; got != 1 {
		t.Errorf("the attempt after a panic pruned %d, want 1", got)
	}
}

func TestRunAsksClaimEveryAttempt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := runSweeper(fixedClock{}, 0)
		c := &claimRec{granted: false}
		stop := startRun(s, time.Minute, c.claim)
		defer stop()

		time.Sleep(time.Minute)
		synctest.Wait()
		if calls, _ := c.state(); calls != 1 || s.Stats().TotalPruned != 0 {
			t.Fatalf("first attempt denied: %d calls, %d pruned; want 1 and 0", calls, s.Stats().TotalPruned)
		}
		c.grant()
		time.Sleep(time.Hour)
		synctest.Wait()
		if calls, _ := c.state(); calls != 2 || s.Stats().TotalPruned != 1 {
			t.Fatalf("second attempt granted: %d calls, %d pruned; want 2 and 1", calls, s.Stats().TotalPruned)
		}
	})
}
```

- [ ] **Step 2.4: Run, expect RED**

Run: `go test -race -count=1 ./sweep/`
Expected: FAIL in exactly `TestRunAsksClaimEveryAttempt`, `TestTickClaimGranted`, `TestTickClaimPanicRecovered`, `TestTickClaimError` and `TestTickClaimDenied` (dry run). Every existing test passes.

- [ ] **Step 2.5: Ask the claim in `tick`**

> Note, 2026-12-01: the `tick` below is the pre-drain version; Steps 2.8-2.12 replace its `SweepOnce` call with the drain loop.

Replace `Run`'s doc comment and `tick` with:

```go
// Run makes attempts until ctx is cancelled: one once firstDelay has elapsed, then one per
// interval. A firstDelay of zero makes the first attempt immediately. Each attempt asks claim and
// sweeps only when it is granted; a nil claim is always granted. Each attempt recovers from a
// panic so one bad sweep cannot take the process down.
```

```go
// tick is one attempt. It reads now once, so the claim and the pass use the same time.
func (s *Sweeper) tick(ctx context.Context, claim Claim) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Error("sweep: recovered panic", "panic", r)
		}
	}()
	now := s.clock.Now()
	if claim != nil {
		granted, err := claim(ctx, now)
		if err != nil {
			s.log.Error("sweep claim failed", "err", err)
			return
		}
		if !granted {
			return // another process swept within the window
		}
	}
	n, err := s.SweepOnce(ctx, now)
	if err != nil {
		s.log.Error("sweep failed", "err", err)
		return
	}
	s.record(now, n)
	if n > 0 {
		s.log.Info("sweep pruned decayed memories", "count", n)
	}
}
```

- [ ] **Step 2.6: Run GREEN**

Run: `go test -race -count=1 ./sweep/`
Expected: `ok`.

- [ ] **Step 2.7: Commit**

```bash
gofmt -l sweep/ && graphify update .
go build ./... && go test -race -count=1 ./cmd/engramd/
git add sweep/sweep.go sweep/sweep_test.go cmd/engramd/main.go
git commit -m "feat(sweep): a pass needs the claim; Run asks it on every attempt" -m "Co-Authored-By: <model> <noreply@anthropic.com>"
```

Steps 2.8 to 2.12 are dropped if Franco answers no to design Open Question 1.

- [ ] **Step 2.8: Write the drain test**

Append to `sweep/sweep_test.go`:

```go
// countingPruner counts candidate reads and, from read failFrom on when it is set, fails them.
type countingPruner struct {
	*mock.FakeStore
	reads    int
	failFrom int
}

func (c *countingPruner) PruneCandidates(ctx context.Context, before time.Time, limit int) ([]engram.Memory, error) {
	c.reads++
	if c.failFrom > 0 && c.reads >= c.failFrom {
		return nil, errors.New("pass boom")
	}
	return c.FakeStore.PruneCandidates(ctx, before, limit)
}

func TestTickDrain(t *testing.T) {
	t.Parallel()
	two := []engram.Memory{{ID: "a"}, {ID: "b"}}
	for _, tc := range []struct {
		name       string
		cands      []engram.Memory
		r          float64
		failFrom   int
		wantReads  int
		wantPruned int
		wantErrors int
	}{
		// FakeStore returns the same rows on every read, so full batches run to the bound.
		{"full batches stop at the bound", two, 0.0199, 0, maxPassesPerRun, 2 * maxPassesPerRun, 0},
		{"a short read ends the attempt", two[:1], 0, 0, 1, 1, 0},
		{"a pass that prunes nothing ends it", two, 0.02, 0, 1, 0, 0},
		{"a later pass fails", two, 0, 2, 2, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			p := &countingPruner{FakeStore: &mock.FakeStore{PruneCands: tc.cands}, failFrom: tc.failFrom}
			s := debugSweeper(p, mock.FakeDecay{R: tc.r}, &stepClock{t: statsT0}, 2, &logs)
			s.tick(context.Background(), (&claimRec{granted: true}).claim)
			if p.reads != tc.wantReads {
				t.Errorf("passes = %d, want %d", p.reads, tc.wantReads)
			}
			want := engram.SweepStats{LastRunAt: statsT0, LastPruned: tc.wantPruned, TotalPruned: tc.wantPruned}
			if got := s.Stats(); got != want {
				t.Errorf("Stats() = %+v, want %+v", got, want)
			}
			if n := strings.Count(logs.String(), "level=ERROR"); n != tc.wantErrors {
				t.Errorf("%d error records, want %d:\n%s", n, tc.wantErrors, logs.String())
			}
		})
	}
}
```

- [ ] **Step 2.9: Split `SweepOnce` into `pass`, with one pass per attempt**

In `sweep/sweep.go`, after the `Claim` type:

```go
// maxPassesPerRun bounds the passes of one granted attempt: a day of hourly passes, the most a
// process that ran all day made before attempts needed a claim.
const maxPassesPerRun = 24
```

Keep `SweepOnce`'s doc comment, and replace its body so it reads:

```go
func (s *Sweeper) SweepOnce(ctx context.Context, now time.Time) (pruned int, err error) {
	pruned, _, err = s.pass(ctx, now)
	return pruned, err
}

// pass is SweepOnce that also reports how many candidates it read, so an attempt can tell a full
// batch from the end of the backlog.
func (s *Sweeper) pass(ctx context.Context, now time.Time) (pruned, read int, err error) {
```

The body of `pass` is today's `SweepOnce` body unchanged, except its two returns: `return 0, 0, fmt.Errorf("sweep candidates: %w", err)` and `return pruned, len(cands), nil`.

In `tick`, replace everything after the claim block with:

```go
	total := 0
	for i := range 1 { // Step 2.11 sets the bound to maxPassesPerRun
		n, read, err := s.pass(ctx, now)
		if err != nil {
			s.log.Error("sweep failed", "err", err, "pass", i+1)
			if i == 0 {
				return
			}
			break // keep what the earlier passes pruned
		}
		total += n
		if read < s.batch || n == 0 {
			break
		}
	}
	s.record(now, total)
	if total > 0 {
		s.log.Info("sweep pruned decayed memories", "count", total)
	}
```

- [ ] **Step 2.10: Run, expect RED**

Run: `go test -race -count=1 ./sweep/`
Expected: FAIL in exactly `TestTickDrain/full_batches_stop_at_the_bound` and `TestTickDrain/a_later_pass_fails` (dry run). Every `SweepOnce` test passes unchanged.

- [ ] **Step 2.11: Set the bound and the comments**

`for i := range 1 { // Step 2.11 ...` becomes `for i := range maxPassesPerRun {`. `tick`'s doc comment becomes:

```go
// tick is one attempt. It reads now once, so the claim and every pass use the same time. A
// granted attempt repeats the pass while the last one read a full batch and pruned something, at
// most maxPassesPerRun times: a short read is the end of the backlog, and a pass that pruned
// nothing would read the same rows again.
```

`record`'s comment becomes:

```go
// record stores a completed attempt. An attempt whose first pass returns an error never reaches
// it; one whose deletes all failed still records, with count 0.
```

- [ ] **Step 2.12: Run GREEN, lint, commit**

```bash
go test -race -count=1 ./sweep/ && gofmt -l sweep/ && golangci-lint run ./sweep/... && graphify update .
git add sweep/sweep.go sweep/sweep_test.go
git commit -m "feat(sweep): a granted attempt drains the backlog, at most 24 passes" -m "Co-Authored-By: <model> <noreply@anthropic.com>"
```

Expected: `ok`, nothing from `gofmt`, `0 issues.`

---

### Task 3: Command (`cmd/engramd/`)

**Files:**
- Modify: `cmd/engramd/main.go` (constants, lines 34-41; the sweep goroutine, lines 81-84; the startup log line, line 87)
- Modify: `cmd/engramd/stdio_integration_test.go:168`

**Interfaces:**
- Consumes: `(*eneo4j.Store).ClaimRun` (Task 1), `sweep.Claim` and `(*sweep.Sweeper).Run(ctx, firstDelay, claim)` (Task 2).
- Produces: nothing later tasks call.

- [ ] **Step 3.1: Check the stack, then write the failing check**

Run `docker compose up -d --wait` (TEI is needed: `TestStdioAllTools` skips with `tei unavailable` otherwise). In `cmd/engramd/stdio_integration_test.go:168`, the list becomes:

```go
	for _, want := range []string{"sweep_first_delay=1m0s", "sweep_interval=1h0m0s", "sweep_window=24h0m0s"} {
```

`main.go` still passes the nil claim of Step 2.1.

- [ ] **Step 3.2: Run, expect RED**

Run: `go test -race -count=1 -tags integration -run 'TestStdioAllTools' -v ./cmd/engramd/`
Expected: FAIL with `engramd startup log lacks sweep_window=24h0m0s`.

- [ ] **Step 3.3: Wire the claim**

The constants become (gofmt aligns the comments):

```go
	sweepFirstDelay = time.Minute
	sweepInterval   = time.Hour      // how often each process asks for the claim
	sweepWindow     = 24 * time.Hour // a store is swept at most once per window, by whichever process claims it first
	sweepJob        = "sweep"        // the :OpsState key of the sweep's last run
```

The goroutine calls:

```go
		sweeper.Run(ctx, sweepFirstDelay, func(ctx context.Context, now time.Time) (bool, error) {
			return store.ClaimRun(ctx, sweepJob, now, sweepWindow)
		})
```

The startup log line gains `"sweep_window", sweepWindow.String(),` after `"sweep_interval", sweepInterval.String(),`.

- [ ] **Step 3.4: Run GREEN**

Run the Step 3.2 command. Expected: PASS. Then `go build ./... && go test -race -count=1 ./cmd/engramd/`: `ok`.

- [ ] **Step 3.5: Commit**

```bash
gofmt -l cmd/ && golangci-lint run ./cmd/engramd/... && graphify update .
git add cmd/engramd/main.go cmd/engramd/stdio_integration_test.go
git commit -m "feat(engramd): take turns with a 24-hour claim on the sweep" -m "Co-Authored-By: <model> <noreply@anthropic.com>"
```

---

### Task 4: Docs

**Files:**
- Modify: `README.md:247`, `README.md:261`; `CLAUDE.md:21`, `CLAUDE.md:169`; `docs/demo.md:17`, `docs/demo.md:87-89`; `docs/engram-prd-v1.md:158`, `docs/engram-prd-v1.md:173`; `CONTRIBUTING.md` (after the paragraph that starts at line 83)

- [ ] **Step 4.1: Schema lines**

`README.md:247`, `CLAUDE.md:169` and `docs/demo.md:17` say the schema is applied once per fresh volume and again after an upgrade that changes it, as this one does. Add once, in README after line 247:

> Engram 2026-12 adds the constraint `ops_state_key`. On an existing volume, apply `schema/001_init.cypher` again. If it fails with `ConstraintCreationFailed` naming `OpsState`, run `MATCH (o:OpsState) DETACH DELETE o` in `cypher-shell` and apply it again; this loses only the time of the last sweep.

`CLAUDE.md:21` (repo map): `001_init.cypher`: constraints (including `ops_state_key` on the operational-state node `:OpsState`) + the vector index.

- [ ] **Step 4.2: The sweep's turns**

- `README.md:261`: sweep figures cover only this process's runs, and processes sharing a store take turns: each tries one minute in and then hourly, and only one run per 24 hours is granted, so the block is usually empty.
- `docs/demo.md:87-89`: the `sweep` section fills in only if this session's process wins the day's claim; in most takes it stays `null` and 0.
- `docs/engram-prd-v1.md:158`: "first pass one minute after start, then hourly" becomes "each process tries one minute after start and then hourly; the first try at least 24 hours after the last granted run sweeps, recorded on an `:OpsState` node". `:173`: the sweep stats are empty until this process's first granted run.

- [ ] **Step 4.3: `CONTRIBUTING.md`**

After the paragraph that starts at line 83, add:

> `TestStoreClaimRunExclusive` in `neo4j/` is the only guard of the sweep claim's exclusivity. Rerun it with the others when the Neo4j image changes, and once check that it fails with the `SET o.claim_lock = true` and `REMOVE o.claim_lock` lines taken out of `ClaimRun`, then restore them.

- [ ] **Step 4.4: Check and commit**

```bash
grep -rn "once per fresh volume" README.md CLAUDE.md docs/demo.md
grep -rn "ops_state_key\|24 hours\|TestStoreClaimRunExclusive" README.md CLAUDE.md CONTRIBUTING.md docs/demo.md docs/engram-prd-v1.md
git add README.md CLAUDE.md CONTRIBUTING.md docs/demo.md docs/engram-prd-v1.md
git commit -m "docs: re-apply the schema; sweeps take turns once a day" -m "Co-Authored-By: <model> <noreply@anthropic.com>"
```

Expected: every "once per fresh volume" line also names the re-apply; the second grep prints the new lines.

---

### Task 5: Review (orchestrator)

- [ ] **Step 5.1:** `architect` (fable) on design.md before Task 1, with `graphify query "sweep Run tick Pruner engramd wiring"` output in the brief. Blocking findings go into design.md and this plan first.
- [ ] **Step 5.2:** `reviewer` (`model: opus`) on the Go diff after Task 3.
- [ ] **Step 5.3:** `security-auditor` on `ClaimRun`'s Cypher and error text.
- [ ] **Step 5.4:** Skeptic pass that tries to refute the claim and the drain's termination (tasks.md 5.4). Every blocking finding is fixed before Task 6.

---

### Task 6: Verify (orchestrator)

- [ ] **Step 6.1:** `go build ./...`, `go test -race -coverprofile=cover.out ./...`, `golangci-lint run ./...`, `golangci-lint run --build-tags integration ./neo4j/... ./cmd/engramd/...`, `graphify update .`. Report `./eval`'s wall time.
- [ ] **Step 6.2:** From Git Bash, stack up, new schema applied: record memory ids and `:OpsState` keys, run `go test -race -count=1 -tags integration -p 2 -v $(go list ./... | grep -v '/eval$')`, then delete by exact id and key what the run added. No `SKIP` naming `unavailable`; no `claim-test-` key left. Report the counts.
- [ ] **Step 6.3:** `go run ./cmd/eval --ci` on the branch and on `main`; both pass; outputs equal without the p50 and p95 columns. `git diff --stat origin/main -- eval/ cmd/eval/ cmd/eval-locomo/` prints nothing.
- [ ] **Step 6.4:** The two manual scenarios of `sweep-schedule` (a session longer than the first delay that won the claim; one whose claim was denied): run each once and record the `memory_stats` sweep block in `verify.md`.
