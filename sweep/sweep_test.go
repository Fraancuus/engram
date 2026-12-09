package sweep

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/mock"
)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Unix(1_700_000_000, 0).UTC() }

func testSweeper(p Pruner, d engram.DecayModel) *Sweeper {
	return New(p, d, fixedClock{}, time.Hour, 30*24*time.Hour, 0.02, 100,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestSweepOncePrunesBelowFloor(t *testing.T) {
	t.Parallel()
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}, {ID: "b"}}}
	s := testSweeper(p, mock.FakeDecay{R: 0}) // R=0 < hardFloor(0.02)
	n, err := s.SweepOnce(context.Background(), fixedClock{}.Now())
	if err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if n != 2 || len(p.Deleted) != 2 {
		t.Errorf("pruned %d (deleted %v), want 2", n, p.Deleted)
	}
}

func TestSweepOnceKeepsAboveFloor(t *testing.T) {
	t.Parallel()
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}
	s := testSweeper(p, mock.FakeDecay{R: 1}) // R=1 >= hardFloor
	n, err := s.SweepOnce(context.Background(), fixedClock{}.Now())
	if err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if n != 0 || len(p.Deleted) != 0 {
		t.Errorf("pruned %d, want 0 (above floor)", n)
	}
}

func TestSweepOnceSkipsPinned(t *testing.T) {
	t.Parallel()
	// PruneCandidates already excludes pinned; this pins the defensive in-loop check too.
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "pinned", Pinned: true}}}
	s := testSweeper(p, mock.FakeDecay{R: 0})
	n, err := s.SweepOnce(context.Background(), fixedClock{}.Now())
	if err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if n != 0 || len(p.Deleted) != 0 {
		t.Errorf("pinned memory pruned: n=%d deleted=%v", n, p.Deleted)
	}
}

func TestSweepOnceErrorsPropagate(t *testing.T) {
	t.Parallel()
	p := &mock.FakeStore{PruneErr: errors.New("boom")}
	if _, err := testSweeper(p, mock.FakeDecay{R: 0}).SweepOnce(context.Background(), fixedClock{}.Now()); err == nil {
		t.Error("want error when PruneCandidates fails")
	}
	// A Delete failure is best-effort: logged and skipped, not fatal — the sweep continues.
	p2 := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}, DeleteErr: errors.New("boom")}
	n, err := testSweeper(p2, mock.FakeDecay{R: 0}).SweepOnce(context.Background(), fixedClock{}.Now())
	if err != nil {
		t.Errorf("Delete failure should not fail the sweep: %v", err)
	}
	if n != 0 {
		t.Errorf("pruned = %d, want 0 (delete failed)", n)
	}
}

func TestSweepOnceAtFloorKeeps(t *testing.T) {
	t.Parallel()
	// The prune condition is strictly < hardFloor(0.02), so a memory at exactly the floor
	// is kept.
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}
	n, err := testSweeper(p, mock.FakeDecay{R: 0.02}).SweepOnce(context.Background(), fixedClock{}.Now())
	if err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if n != 0 || len(p.Deleted) != 0 {
		t.Errorf("memory at exactly the floor pruned: n=%d", n)
	}
}

func TestNewGuardsConstruction(t *testing.T) {
	t.Parallel()
	// nil log + interval/batch <= 0 are defaulted at construction; the delete-error log path
	// must not panic on a nil logger.
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}, DeleteErr: errors.New("boom")}
	sw := New(p, mock.FakeDecay{R: 0}, fixedClock{}, 0, time.Hour, 0.02, 0, nil)
	if _, err := sw.SweepOnce(context.Background(), fixedClock{}.Now()); err != nil {
		t.Fatalf("SweepOnce with defaulted config: %v", err)
	}
}

// A superseded semantic memory decays on the fast curve (S=2 d), so once past
// the grace period it is pruned while its live twin (S=60 d) survives.
func TestSweepPrunesSupersededSemantic(t *testing.T) {
	t.Parallel()
	day0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	lastAccessed := day0.AddDate(0, 0, 10) // day 10 for both memories
	const grace = 30 * 24 * time.Hour
	const floor = 0.02
	ctx := context.Background()

	for _, tc := range []struct {
		name     string
		day      int
		wantGone bool
	}{
		{"day 40 is inside grace: last access is not before now-30d", 40, false},
		{"day 41 is past grace: R=exp(-31/2) is below floor", 41, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := mock.NewMemStore()
			for _, m := range []engram.Memory{
				{ID: "stale", Namespace: "ns", Type: engram.Semantic, LastAccessed: lastAccessed},
				{ID: "live", Namespace: "ns", Type: engram.Semantic, LastAccessed: lastAccessed},
			} {
				if err := store.Put(ctx, m); err != nil {
					t.Fatal(err)
				}
			}
			if err := store.Supersede(ctx, []engram.MemoryID{"stale"}); err != nil {
				t.Fatal(err)
			}
			s := New(store, engram.TypeAwareDecay{}, fixedClock{}, time.Hour, grace, floor, 100,
				slog.New(slog.NewTextHandler(io.Discard, nil)))
			n, err := s.SweepOnce(ctx, day0.AddDate(0, 0, tc.day))
			if err != nil {
				t.Fatalf("SweepOnce: %v", err)
			}
			_, staleKept := store.Snapshot("stale")
			_, liveKept := store.Snapshot("live")
			if staleKept == tc.wantGone || !liveKept {
				t.Errorf("pruned %d: stale kept=%v (want %v), live kept=%v (want true)", n, staleKept, !tc.wantGone, liveKept)
			}
		})
	}
}

// stepClock is a settable virtual clock; the mutex keeps it race-clean.
type stepClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *stepClock) Now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *stepClock) set(t time.Time) { c.mu.Lock(); c.t = t; c.mu.Unlock() }

type panicPruner struct{}

func (panicPruner) PruneCandidates(context.Context, time.Time, engram.MemoryID, int) ([]engram.Memory, error) {
	panic("boom")
}
func (panicPruner) DeleteIfStale(context.Context, engram.MemoryID, time.Time) (bool, error) {
	return false, nil
}

var statsT0 = time.Unix(1_700_000_000, 0).UTC()

func statsSweeper(p Pruner, d engram.DecayModel, c engram.Clock) *Sweeper {
	return New(p, d, c, time.Hour, 30*24*time.Hour, 0.02, 100,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestStatsBeforeFirstTick(t *testing.T) {
	t.Parallel()
	got := testSweeper(&mock.FakeStore{}, mock.FakeDecay{}).Stats()
	if got != (engram.SweepStats{}) {
		t.Errorf("Stats() = %+v, want zero", got)
	}
}

func TestTickAccumulatesAtVirtualTime(t *testing.T) {
	t.Parallel()
	clk := &stepClock{t: statsT0}
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}, {ID: "b"}}}
	s := statsSweeper(p, mock.FakeDecay{R: 0}, clk)
	s.tick(context.Background(), nil, nil)
	clk.set(statsT0.Add(time.Hour))
	p.PruneCands = nil
	s.tick(context.Background(), nil, nil)
	want := engram.SweepStats{LastRunAt: statsT0.Add(time.Hour), LastPruned: 0, TotalPruned: 2}
	if got := s.Stats(); got != want {
		t.Errorf("Stats() = %+v, want %+v", got, want)
	}
}

func TestTickPruneBoundaryRecorded(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		r    float64
		want int
	}{{"at floor", 0.02, 0}, {"just below", 0.0199, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}
			s := statsSweeper(p, mock.FakeDecay{R: tc.r}, &stepClock{t: statsT0})
			s.tick(context.Background(), nil, nil)
			want := engram.SweepStats{LastRunAt: statsT0, LastPruned: tc.want, TotalPruned: tc.want}
			if got := s.Stats(); got != want {
				t.Errorf("Stats() = %+v, want %+v", got, want)
			}
		})
	}
}

func TestTickFailureLeavesStats(t *testing.T) {
	t.Parallel()
	clk := &stepClock{t: statsT0}
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}
	s := statsSweeper(p, mock.FakeDecay{R: 0}, clk)
	s.tick(context.Background(), nil, nil)
	before := s.Stats()
	clk.set(statsT0.Add(time.Hour))
	p.PruneErr = errors.New("boom")
	s.tick(context.Background(), nil, nil)
	if got := s.Stats(); got != before || before.TotalPruned != 1 {
		t.Errorf("Stats() = %+v, want unchanged %+v (TotalPruned 1)", got, before)
	}
}

func TestTickPanicLeavesStats(t *testing.T) {
	t.Parallel()
	clk := &stepClock{t: statsT0}
	s := statsSweeper(&mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}, mock.FakeDecay{R: 0}, clk)
	s.tick(context.Background(), nil, nil)
	before := s.Stats()
	s.pruner = panicPruner{}
	clk.set(statsT0.Add(time.Hour))
	s.tick(context.Background(), nil, nil)
	if got := s.Stats(); got != before || before.TotalPruned != 1 {
		t.Errorf("Stats() = %+v, want unchanged %+v (TotalPruned 1)", got, before)
	}
}

func TestStatsConcurrentWithTick(t *testing.T) {
	t.Parallel()
	s := statsSweeper(&mock.FakeStore{}, mock.FakeDecay{R: 0}, &stepClock{t: statsT0})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 100 {
			s.tick(context.Background(), nil, nil)
		}
	}()
	go func() {
		defer wg.Done()
		for range 100 {
			_ = s.Stats()
		}
	}()
	wg.Wait()
	if s.Stats().LastRunAt.IsZero() {
		t.Error("LastRunAt zero after 100 ticks")
	}
}

// runSweeper builds a Sweeper whose every pass prunes one candidate at retrievability r, so
// Stats().TotalPruned counts completed passes and the test never touches the fake store from
// a second goroutine.
func runSweeper(c engram.Clock, r float64) *Sweeper {
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}
	return New(p, mock.FakeDecay{R: r}, c, time.Hour, 30*24*time.Hour, 0.02, 100,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// startRun runs s.Run inside the current synctest bubble. stop cancels it and waits for it to
// return, which the bubble requires before it can end.
func startRun(s *Sweeper, firstDelay time.Duration, claim Claim) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Run(ctx, firstDelay, claim, nil)
	}()
	return func() { cancel(); <-done }
}

func TestRunFirstPassAfterFirstDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := runSweeper(fixedClock{}, 0)
		stop := startRun(s, time.Minute, nil)
		defer stop()

		time.Sleep(time.Minute - time.Nanosecond)
		synctest.Wait()
		if got := s.Stats().TotalPruned; got != 0 {
			t.Fatalf("one nanosecond before the first delay: %d passes, want 0", got)
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		if got := s.Stats().TotalPruned; got != 1 {
			t.Fatalf("at the first delay: %d passes, want 1", got)
		}
		time.Sleep(time.Hour - time.Nanosecond)
		synctest.Wait()
		if got := s.Stats().TotalPruned; got != 1 {
			t.Fatalf("one nanosecond before the second pass is due: %d passes, want 1", got)
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		if got := s.Stats().TotalPruned; got != 2 {
			t.Fatalf("one interval after the first pass: %d passes, want 2", got)
		}
	})
}

func TestRunZeroFirstDelaySweepsAtStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := runSweeper(fixedClock{}, 0)
		stop := startRun(s, 0, nil)
		defer stop()
		synctest.Wait() // no time.Sleep: the pass must not need schedule time to elapse
		if got := s.Stats().TotalPruned; got != 1 {
			t.Fatalf("zero first delay: %d passes before any time elapsed, want 1", got)
		}
	})
}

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

func TestRunCancelledBetweenPasses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := runSweeper(fixedClock{}, 0)
		stop := startRun(s, time.Minute, nil)
		time.Sleep(time.Minute)
		synctest.Wait()
		time.Sleep(30 * time.Minute)
		stop()
		if got := s.Stats().TotalPruned; got != 1 {
			t.Fatalf("%d passes after cancelling between passes, want 1", got)
		}
	})
}

func TestRunPassTimeFromInjectedClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := runSweeper(&stepClock{t: statsT0}, 0)
		stop := startRun(s, time.Minute, nil)
		defer stop()
		time.Sleep(time.Minute)
		synctest.Wait()
		if got := s.Stats().LastRunAt; !got.Equal(statsT0) {
			t.Fatalf("LastRunAt = %v, want the injected clock's %v", got, statsT0)
		}
	})
}

func TestRunFirstPassFloorBoundary(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    float64
		want int
	}{{"at floor", 0.02, 0}, {"just below", 0.0199, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := runSweeper(&stepClock{t: statsT0}, tc.r)
				stop := startRun(s, time.Minute, nil)
				defer stop()
				time.Sleep(time.Minute)
				synctest.Wait()
				want := engram.SweepStats{LastRunAt: statsT0, LastPruned: tc.want, TotalPruned: tc.want}
				if got := s.Stats(); got != want {
					t.Fatalf("Stats() = %+v, want %+v", got, want)
				}
			})
		})
	}
}

func TestSweepOnceAlreadyDeletedIsNotAnError(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	// DeleteIfStale reports (false, nil) for a row that is already gone, as for one it kept.
	p := &mock.FakeStore{
		PruneCands: []engram.Memory{{ID: "a"}, {ID: "b"}},
		KeptIDs:    map[engram.MemoryID]bool{"a": true, "b": true},
	}
	s := New(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0}, time.Hour, 30*24*time.Hour, 0.02, 100,
		slog.New(slog.NewTextHandler(&logs, nil)))

	n, err := s.SweepOnce(context.Background(), statsT0)
	if n != 0 || err != nil {
		t.Fatalf("SweepOnce = (%d, %v), want (0, nil)", n, err)
	}
	if len(p.Deleted) != 2 {
		t.Errorf("attempted %d deletes, want 2: the pass must continue past a missing row", len(p.Deleted))
	}
	if logs.Len() != 0 {
		t.Errorf("logged %q, want nothing for rows that were already gone", logs.String())
	}

	s.tick(context.Background(), nil, nil)
	want := engram.SweepStats{LastRunAt: statsT0, LastPruned: 0, TotalPruned: 0}
	if got := s.Stats(); got != want {
		t.Errorf("Stats() = %+v, want %+v", got, want)
	}
}

func TestSweepOnceOtherDeleteErrorStillLogged(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}, DeleteErr: errors.New("boom")}
	s := New(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0}, time.Hour, 30*24*time.Hour, 0.02, 100,
		slog.New(slog.NewTextHandler(&logs, nil)))

	n, err := s.SweepOnce(context.Background(), statsT0)
	if n != 0 || err != nil {
		t.Fatalf("SweepOnce = (%d, %v), want (0, nil)", n, err)
	}
	if got := strings.Count(logs.String(), "level=ERROR"); got != 1 {
		t.Errorf("%d error-level records, want 1; log: %q", got, logs.String())
	}
}

func TestSweepOnceKeptRowIsNotCounted(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	// b was pinned or reinforced after the candidate read, so the store keeps it.
	p := &mock.FakeStore{
		PruneCands: []engram.Memory{{ID: "a"}, {ID: "b"}},
		KeptIDs:    map[engram.MemoryID]bool{"b": true},
	}
	s := New(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0}, time.Hour, 30*24*time.Hour, 0.02, 100,
		slog.New(slog.NewTextHandler(&logs, nil)))

	n, err := s.SweepOnce(context.Background(), statsT0)
	if n != 1 || err != nil {
		t.Fatalf("SweepOnce = (%d, %v), want (1, nil): a kept row is not counted", n, err)
	}
	if len(p.Deleted) != 2 {
		t.Errorf("attempted %d deletes, want 2", len(p.Deleted))
	}
	if got := strings.Count(logs.String(), "level=ERROR"); got != 0 {
		t.Errorf("%d error-level records, want 0 for a kept row; log: %q", got, logs.String())
	}
}

func TestSweepOnceUsesOneCutoff(t *testing.T) {
	t.Parallel()
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}, {ID: "b"}}}
	s := statsSweeper(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0}) // grace 30 days
	if _, err := s.SweepOnce(context.Background(), statsT0); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	want := statsT0.Add(-30 * 24 * time.Hour)
	if !p.PruneBefore.Equal(want) {
		t.Errorf("PruneCandidates cutoff = %v, want %v", p.PruneBefore, want)
	}
	if len(p.StaleBefore) != 2 {
		t.Fatalf("DeleteIfStale called %d times, want 2", len(p.StaleBefore))
	}
	for i, b := range p.StaleBefore {
		if !b.Equal(want) {
			t.Errorf("DeleteIfStale %d cutoff = %v, want %v", i, b, want)
		}
	}
}

// claimRec is a Claim that answers granted and err, counts its calls and keeps the last now it
// was asked with. The mutex keeps it race-clean when Run calls it from its own goroutine.
type claimRec struct {
	mu      sync.Mutex
	calls   int
	lastNow time.Time
	granted bool
	err     error
	panics  bool

	cursor  engram.MemoryID   // what the shared store holds; claim returns it, save replaces it
	saved   []engram.MemoryID // every save that succeeded, oldest first
	saves   int               // every save asked for, failed or not
	saveErr error
}

func (c *claimRec) claim(_ context.Context, now time.Time) (bool, engram.MemoryID, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	c.lastNow = now
	if c.panics {
		panic("claim boom")
	}
	return c.granted, c.cursor, c.err
}

// save is a SaveCursor over the same fake store as claim, so two Sweepers sharing one claimRec
// behave as two processes sharing one OpsState node.
func (c *claimRec) save(_ context.Context, _ time.Time, cursor engram.MemoryID) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saves++
	if c.saveErr != nil {
		return c.saveErr
	}
	c.cursor = cursor
	c.saved = append(c.saved, cursor)
	return nil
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
	s.tick(context.Background(), c.claim, nil)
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
	s.tick(context.Background(), c.claim, nil)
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
	s.tick(context.Background(), (&claimRec{err: errors.New("neo4j down")}).claim, nil)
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
	s.tick(context.Background(), (&claimRec{panics: true}).claim, nil)
	if !p.PruneBefore.IsZero() || s.Stats() != (engram.SweepStats{}) {
		t.Fatalf("a panicking claim ran a pass or recorded: cutoff %v, stats %+v", p.PruneBefore, s.Stats())
	}
	s.tick(context.Background(), (&claimRec{granted: true}).claim, nil)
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

// countingPruner counts candidate reads and, from read failFrom on when it is set, fails them.
type countingPruner struct {
	*mock.FakeStore
	reads     int
	failFrom  int
	lastAfter engram.MemoryID // the cursor of the latest read, failed or not
}

func (c *countingPruner) PruneCandidates(ctx context.Context, before time.Time, after engram.MemoryID, limit int) ([]engram.Memory, error) {
	c.reads++
	c.lastAfter = after
	if c.failFrom > 0 && c.reads >= c.failFrom {
		return nil, errors.New("pass boom")
	}
	return c.FakeStore.PruneCandidates(ctx, before, after, limit)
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
		wantAfter  engram.MemoryID // the cursor of the last read
		wantSaved  engram.MemoryID // the cursor the attempt stored
	}{
		// FakeStore returns the same rows on every read, so full batches run to the bound.
		{"full batches stop at the bound", two, 0.0199, 0, maxPassesPerRun, 2 * maxPassesPerRun, 0, "b", "b"},
		{"a short read ends the attempt", two[:1], 0, 0, 1, 1, 0, "", ""},
		// A page of survivors prunes nothing and does not end the walk; the cursor ends it at the bound.
		{"survivor pages walk to the bound", two, 0.02, 0, maxPassesPerRun, 0, 0, "b", "b"},
		{"a later pass fails", two, 0, 2, 2, 2, 1, "b", "b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			p := &countingPruner{FakeStore: &mock.FakeStore{PruneCands: tc.cands}, failFrom: tc.failFrom}
			s := debugSweeper(p, mock.FakeDecay{R: tc.r}, &stepClock{t: statsT0}, 2, &logs)
			c := &claimRec{granted: true}
			s.tick(context.Background(), c.claim, c.save)
			if c.cursor != tc.wantSaved {
				t.Errorf("saved cursor = %q, want %q", c.cursor, tc.wantSaved)
			}
			if p.reads != tc.wantReads {
				t.Errorf("passes = %d, want %d", p.reads, tc.wantReads)
			}
			if p.lastAfter != tc.wantAfter {
				t.Errorf("last read cursor = %q, want %q (the last id of the page before)", p.lastAfter, tc.wantAfter)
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

// cancelPruner cancels its context right after delete number cancelAt, and, like the real store,
// fails any delete or read it is handed a cancelled context for.
type cancelPruner struct {
	*mock.FakeStore
	cancel   context.CancelFunc
	cancelAt int
	deletes  int
	reads    int
}

func (c *cancelPruner) PruneCandidates(ctx context.Context, before time.Time, after engram.MemoryID, limit int) ([]engram.Memory, error) {
	c.reads++
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.FakeStore.PruneCandidates(ctx, before, after, limit)
}

func (c *cancelPruner) DeleteIfStale(ctx context.Context, id engram.MemoryID, before time.Time) (bool, error) {
	if err := ctx.Err(); err != nil {
		c.deletes++
		return false, err
	}
	c.deletes++
	if c.deletes == c.cancelAt {
		c.cancel()
	}
	return c.FakeStore.DeleteIfStale(ctx, id, before)
}

func TestTickDrainCancelled(t *testing.T) {
	t.Parallel()
	// Batch of 5, so pass 1 deletes 5 and pass 2 is cut after its 3rd delete (the 8th overall).
	// Cancelling at delete 5 puts the cancel between the passes.
	for _, tc := range []struct {
		name       string
		cancelAt   int
		wantDelete int
		wantReads  int
	}{
		{"mid pass 2", 8, 8, 2},
		{"between passes", 5, 5, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var logs bytes.Buffer
			cands := []engram.Memory{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}}
			p := &cancelPruner{FakeStore: &mock.FakeStore{PruneCands: cands}, cancel: cancel, cancelAt: tc.cancelAt}
			s := debugSweeper(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0}, 5, &logs)
			s.tick(ctx, (&claimRec{granted: true}).claim, nil)
			if p.deletes != tc.wantDelete || p.reads != tc.wantReads {
				t.Errorf("deletes = %d, reads = %d; want %d and %d", p.deletes, p.reads, tc.wantDelete, tc.wantReads)
			}
			want := engram.SweepStats{LastRunAt: statsT0, LastPruned: tc.wantDelete, TotalPruned: tc.wantDelete}
			if got := s.Stats(); got != want {
				t.Errorf("Stats() = %+v, want %+v", got, want)
			}
			if n := strings.Count(logs.String(), "level=ERROR"); n != 0 {
				t.Errorf("%d error records for a cancellation, want 0:\n%s", n, logs.String())
			}
		})
	}
}

// A store call that is cancelled while in flight returns the context's error, wrapped as the real
// store wraps it. The attempt ends quietly and records what it pruned.
type inflightPruner struct {
	*mock.FakeStore
	cancel context.CancelFunc
}

func (p *inflightPruner) DeleteIfStale(ctx context.Context, _ engram.MemoryID, _ time.Time) (bool, error) {
	p.cancel()
	return false, fmt.Errorf("neo4j delete: %w", ctx.Err())
}

func TestTickDeleteCancelledInFlight(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var logs bytes.Buffer
	p := &inflightPruner{FakeStore: &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}, {ID: "b"}}}, cancel: cancel}
	s := debugSweeper(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0}, 5, &logs)
	s.tick(ctx, (&claimRec{granted: true}).claim, nil)
	if got, want := s.Stats(), (engram.SweepStats{LastRunAt: statsT0}); got != want {
		t.Errorf("Stats() = %+v, want %+v", got, want)
	}
	if n := strings.Count(logs.String(), "level=ERROR"); n != 0 {
		t.Errorf("%d error records for a cancelled delete, want 0:\n%s", n, logs.String())
	}
}

func TestTickClaimCancelledInFlight(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var logs bytes.Buffer
	p := &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}
	s := debugSweeper(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0}, 5, &logs)
	s.tick(ctx, func(ctx context.Context, _ time.Time) (bool, engram.MemoryID, error) {
		cancel()
		return false, "", fmt.Errorf("neo4j claim: %w", ctx.Err())
	}, nil)
	if !p.PruneBefore.IsZero() || len(p.Deleted) != 0 {
		t.Errorf("a cancelled claim ran a pass: cutoff %v, deletes %v", p.PruneBefore, p.Deleted)
	}
	if got := s.Stats(); got != (engram.SweepStats{}) {
		t.Errorf("Stats() = %+v, want zero", got)
	}
	if n := strings.Count(logs.String(), "level=ERROR"); n != 0 {
		t.Errorf("%d error records for a cancelled claim, want 0:\n%s", n, logs.String())
	}
}

// pagingPruner is an ordered in-memory store that honours the cursor and the limit, as the real
// ones do. A row with Importance 1 is a survivor (retrievability above the floor); any other row
// is decayed. It counts candidate reads.
type pagingPruner struct {
	mu    sync.Mutex
	rows  []engram.Memory // sorted by ID
	reads int
}

// newPagingPruner holds n rows named m0000, m0001, ...; survivor(i) says which are survivors.
func newPagingPruner(n int, survivor func(i int) bool) *pagingPruner {
	p := &pagingPruner{}
	for i := range n {
		m := engram.Memory{ID: engram.MemoryID(fmt.Sprintf("m%04d", i))}
		if survivor(i) {
			m.Importance = 1
		}
		p.rows = append(p.rows, m)
	}
	return p
}

func (p *pagingPruner) PruneCandidates(_ context.Context, _ time.Time, after engram.MemoryID, limit int) ([]engram.Memory, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reads++
	var out []engram.Memory
	for _, m := range p.rows {
		if m.ID > after && len(out) < limit {
			out = append(out, m)
		}
	}
	return out, nil
}

func (p *pagingPruner) DeleteIfStale(_ context.Context, id engram.MemoryID, _ time.Time) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, m := range p.rows {
		if m.ID == id {
			p.rows = append(p.rows[:i], p.rows[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func (p *pagingPruner) left() int { p.mu.Lock(); defer p.mu.Unlock(); return len(p.rows) }

// importanceDecay makes a row with Importance 1 a survivor and every other row decayed.
type importanceDecay struct{ mock.FakeDecay }

func (importanceDecay) Retrievability(m engram.Memory, _ time.Time) float64 { return m.Importance }

func TestTickPagesPastSurvivors(t *testing.T) {
	t.Parallel()
	const batch = 10
	for _, tc := range []struct {
		name       string
		n          int
		survivor   func(i int) bool
		wantReads  int
		wantPruned int
		wantLeft   int
	}{
		// The two cases measured in issue #48. Before paging: 1 read, 0 pruned, 110 left; and
		// 24 reads, 24 pruned, 85 left.
		{"a full page of survivors ahead of the backlog", 110, func(i int) bool { return i < 10 }, 12, 100, 10},
		{"one survivor short of a full page ahead", 109, func(i int) bool { return i < 9 }, 11, 100, 9},
		{"survivors spread across every page", 200, func(i int) bool { return i%2 == 0 }, 21, 100, 100},
		{"an exact multiple of the page size ends on an empty page", 20, func(i int) bool { return i < 10 }, 3, 10, 10},
		{"nothing past grace", 0, func(int) bool { return false }, 1, 0, 0},
		{"only survivors", 30, func(int) bool { return true }, 4, 0, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newPagingPruner(tc.n, tc.survivor)
			s := debugSweeper(p, importanceDecay{}, &stepClock{t: statsT0}, batch, &bytes.Buffer{})
			s.tick(context.Background(), (&claimRec{granted: true}).claim, nil)
			if p.reads != tc.wantReads || s.Stats().LastPruned != tc.wantPruned || p.left() != tc.wantLeft {
				t.Errorf("reads = %d, pruned = %d, left = %d; want %d, %d, %d",
					p.reads, s.Stats().LastPruned, p.left(), tc.wantReads, tc.wantPruned, tc.wantLeft)
			}
		})
	}
}

// A backlog deeper than the bound is finished by the next granted attempt, which resumes where the
// last one stopped; an attempt that reaches the end clears the cursor, so the next starts at the front.
func TestTickCursorResumesAfterBound(t *testing.T) {
	t.Parallel()
	p := newPagingPruner(300, func(int) bool { return false })
	s := debugSweeper(p, importanceDecay{}, &stepClock{t: statsT0}, 10, &bytes.Buffer{})
	c := &claimRec{granted: true}
	s.tick(context.Background(), c.claim, c.save)
	if got, want := s.Stats().LastPruned, 10*maxPassesPerRun; got != want || p.left() != 300-want {
		t.Fatalf("first attempt pruned %d, left %d; want %d pruned", got, p.left(), want)
	}
	if c.cursor == "" {
		t.Fatal("the attempt that stopped at the bound saved no cursor")
	}
	p.reads = 0
	s.tick(context.Background(), c.claim, c.save)
	if s.Stats().LastPruned != 60 || p.left() != 0 || p.reads != 7 {
		t.Errorf("second attempt pruned %d in %d reads, left %d; want 60, 7, 0", s.Stats().LastPruned, p.reads, p.left())
	}
	if c.cursor != "" || len(c.saved) != 2 {
		t.Errorf("cursor = %q after %d saves, want it cleared by the second", c.cursor, len(c.saved))
	}
}

// More than 24 pages of survivors ahead of the decayed rows: a fresh Sweeper, as a new process is,
// resumes from the stored cursor and reaches them. With the cursor in process memory it started
// from the front every time.
func TestTickFreshSweeperResumesFromStoredCursor(t *testing.T) {
	t.Parallel()
	const survivors = 10 * (maxPassesPerRun + 6) // 30 pages
	p := newPagingPruner(survivors+100, func(i int) bool { return i < survivors })
	c := &claimRec{granted: true}
	first := debugSweeper(p, importanceDecay{}, &stepClock{t: statsT0}, 10, &bytes.Buffer{})
	first.tick(context.Background(), c.claim, c.save)
	if first.Stats().LastPruned != 0 || p.reads != maxPassesPerRun {
		t.Fatalf("first attempt pruned %d in %d reads; want 0 in %d", first.Stats().LastPruned, p.reads, maxPassesPerRun)
	}
	second := debugSweeper(p, importanceDecay{}, &stepClock{t: statsT0}, 10, &bytes.Buffer{})
	second.tick(context.Background(), c.claim, c.save)
	if second.Stats().LastPruned != 100 || p.left() != survivors {
		t.Errorf("fresh sweeper pruned %d, left %d; want 100 and %d", second.Stats().LastPruned, p.left(), survivors)
	}
}

// Without a claim there is no shared state: every attempt starts from the front, so survivors
// past the bound stay out of reach.
func TestTickNilClaimStartsFromFront(t *testing.T) {
	t.Parallel()
	const survivors = 10 * (maxPassesPerRun + 6)
	p := newPagingPruner(survivors+100, func(i int) bool { return i < survivors })
	s := debugSweeper(p, importanceDecay{}, &stepClock{t: statsT0}, 10, &bytes.Buffer{})
	for range 2 {
		p.reads = 0
		s.tick(context.Background(), nil, nil)
		if p.reads != maxPassesPerRun || p.left() != survivors+100 {
			t.Fatalf("attempt made %d reads, left %d; want %d reads from the front and nothing pruned", p.reads, p.left(), maxPassesPerRun)
		}
	}
}

// A save that fails is logged once and does not fail the attempt: its prunes are recorded, and the
// next attempt resumes from the older stored cursor.
func TestTickSaveFailureIsLoggedOnceAndRunRecords(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	p := newPagingPruner(300, func(int) bool { return false })
	s := debugSweeper(p, importanceDecay{}, &stepClock{t: statsT0}, 10, &logs)
	c := &claimRec{granted: true, cursor: "m0005", saveErr: errors.New("neo4j down")}
	s.tick(context.Background(), c.claim, c.save)
	if got := s.Stats().LastPruned; got != 10*maxPassesPerRun {
		t.Errorf("LastPruned = %d, want the run's prunes recorded despite the failed save", got)
	}
	if n := strings.Count(logs.String(), "level=ERROR"); n != 1 || c.saves != 1 {
		t.Errorf("%d error records, %d saves; want 1 and 1:\n%s", n, c.saves, logs.String())
	}
	if c.cursor != "m0005" {
		t.Errorf("stored cursor = %q, want the older one kept", c.cursor)
	}
}

// Cancellation after a granted claim is quiet and saves nothing: the stored cursor stays.
func TestTickCancelledSaveIsQuiet(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	p := newPagingPruner(300, func(int) bool { return false })
	s := debugSweeper(p, importanceDecay{}, &stepClock{t: statsT0}, 10, &logs)
	c := &claimRec{granted: true, cursor: "m0005"}
	cancel()
	s.tick(ctx, c.claim, c.save)
	if c.saves != 0 || strings.Contains(logs.String(), "level=ERROR") {
		t.Errorf("cancelled attempt saved %d times, logs:\n%s", c.saves, logs.String())
	}
}

// A denied claim and a failed first pass leave the stored cursor alone.
func TestTickDeniedOrFailedLeavesCursor(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		granted  bool
		claimErr error
		failFrom int // countingPruner: the pass whose read fails
	}{
		{"a denied claim", false, nil, 0},
		{"a failed claim", false, errors.New("neo4j down"), 0},
		{"an error on the first pass", true, nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := &countingPruner{FakeStore: &mock.FakeStore{PruneCands: []engram.Memory{{ID: "a"}}}, failFrom: tc.failFrom}
			s := debugSweeper(p, mock.FakeDecay{R: 0}, &stepClock{t: statsT0}, 10, &bytes.Buffer{})
			c := &claimRec{granted: tc.granted, err: tc.claimErr, cursor: "m0005"}
			s.tick(context.Background(), c.claim, c.save)
			if c.saves != 0 || c.cursor != "m0005" {
				t.Errorf("%s: %d saves, cursor %q; want 0 and m0005", tc.name, c.saves, c.cursor)
			}
		})
	}
}
