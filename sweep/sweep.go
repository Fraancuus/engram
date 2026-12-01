// Package sweep runs Engram's periodic decay sweep: it hard-prunes memories whose
// retrievability has fallen below a floor, first after a delay and then on a ticker, until
// context cancellation.
package sweep

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Fraancuus/engram"
)

// Pruner is the narrow store capability the sweep consumes, defined here at the consumer and
// satisfied by *neo4j.Store and the fakes in mock. DeleteIfStale deletes a candidate only while
// it is still unpinned and last accessed before `before`, and reports whether it did. A row
// that is already gone is (false, nil), not an error.
type Pruner interface {
	PruneCandidates(ctx context.Context, before time.Time, limit int) ([]engram.Memory, error)
	DeleteIfStale(ctx context.Context, id engram.MemoryID, before time.Time) (deleted bool, err error)
}

// Claim asks whether this process may sweep at now. Run consumes it; engramd implements it with a
// closure over (*neo4j.Store).ClaimRun, so processes that share a store take turns. A false result
// means another process has swept within the window.
type Claim func(ctx context.Context, now time.Time) (granted bool, err error)

// maxPassesPerRun bounds the passes of one granted attempt: a day of hourly passes, the most a
// process that ran all day made before attempts needed a claim.
const maxPassesPerRun = 24

// Sweeper periodically hard-prunes decayed memories. Construct it with New and drive it
// with Run; SweepOnce is the tested core.
type Sweeper struct {
	pruner    Pruner
	decay     engram.DecayModel
	clock     engram.Clock
	interval  time.Duration
	grace     time.Duration
	hardFloor float64
	batch     int
	log       *slog.Logger

	mu    sync.Mutex
	stats engram.SweepStats
}

// New constructs a Sweeper. interval is the tick period; grace is how long past its last
// access a memory must sit before it can be pruned; hardFloor is the retrievability below
// which a candidate is deleted; batch bounds candidates fetched per tick.
func New(p Pruner, d engram.DecayModel, c engram.Clock, interval, grace time.Duration, hardFloor float64, batch int, log *slog.Logger) *Sweeper {
	if log == nil {
		log = slog.Default()
	}
	if interval <= 0 {
		interval = time.Hour
	}
	if batch <= 0 {
		batch = 500
	}
	return &Sweeper{
		pruner:    p,
		decay:     d,
		clock:     c,
		interval:  interval,
		grace:     grace,
		hardFloor: hardFloor,
		batch:     batch,
		log:       log,
	}
}

// SweepOnce runs one prune pass as of now: it fetches candidates last accessed before now minus
// the grace period and deletes those whose retrievability is below the hard floor (pinned
// memories are skipped defensively). Each delete re-checks the same cutoff in the store, so a
// candidate pinned or reinforced since the read is kept, and one already deleted is skipped;
// neither is counted or logged.
// now is passed explicitly so the eval can virtualize time.
func (s *Sweeper) SweepOnce(ctx context.Context, now time.Time) (pruned int, err error) {
	pruned, _, err = s.pass(ctx, now)
	return pruned, err
}

// pass is SweepOnce that also reports how many candidates it read, so an attempt can tell a full
// batch from the end of the backlog.
func (s *Sweeper) pass(ctx context.Context, now time.Time) (pruned, read int, err error) {
	before := now.Add(-s.grace)
	cands, err := s.pruner.PruneCandidates(ctx, before, s.batch)
	if err != nil {
		return 0, 0, fmt.Errorf("sweep candidates: %w", err)
	}
	for _, m := range cands {
		if err := ctx.Err(); err != nil {
			return pruned, len(cands), fmt.Errorf("sweep delete: %w", err)
		}
		if m.Pinned {
			continue
		}
		if s.decay.Retrievability(m, now) < s.hardFloor {
			deleted, err := s.pruner.DeleteIfStale(ctx, m.ID, before)
			if err != nil {
				if ctx.Err() == nil { // a call cut short by cancellation is not a failure
					s.log.Error("sweep: delete failed", "id", m.ID, "err", err)
				}
				continue
			}
			if deleted {
				pruned++
			}
		}
	}
	return pruned, len(cands), nil
}

// Run makes attempts until ctx is cancelled: one once firstDelay has elapsed, then one per
// interval. A firstDelay of zero makes the first attempt immediately. Each attempt asks claim and
// sweeps only when it is granted; a nil claim is always granted. Each attempt recovers from a
// panic so one bad sweep cannot take the process down.
func (s *Sweeper) Run(ctx context.Context, firstDelay time.Duration, claim Claim) {
	first := time.NewTimer(firstDelay)
	defer first.Stop()
	select {
	case <-ctx.Done():
		return
	case <-first.C:
		s.tick(ctx, claim)
	}
	t := time.NewTicker(s.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.tick(ctx, claim)
		}
	}
}

// tick is one attempt. It reads now once, so the claim and every pass use the same time. A
// granted attempt repeats the pass while the last one read a full batch and pruned something, at
// most maxPassesPerRun times: a short read is the end of the backlog, and a pass that pruned
// nothing would read the same rows again.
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
			if ctx.Err() == nil { // a claim cut short by cancellation is not a failure
				s.log.Error("sweep claim failed", "err", err)
			}
			return
		}
		if !granted {
			return // another process swept within the window
		}
	}
	total := 0
	for i := range maxPassesPerRun {
		if ctx.Err() != nil {
			break // shutting down: keep what the earlier passes pruned
		}
		n, read, err := s.pass(ctx, now)
		total += n
		if err != nil {
			if ctx.Err() != nil {
				break // cancellation is not a failure; record what was pruned
			}
			s.log.Error("sweep failed", "err", err, "pass", i+1)
			if i == 0 {
				return
			}
			break // keep what the earlier passes pruned
		}
		if read < s.batch || n == 0 {
			break
		}
	}
	s.record(now, total)
	if total > 0 {
		s.log.Info("sweep pruned decayed memories", "count", total)
	}
}

// record stores a completed attempt. An attempt whose first pass fails with ctx still live never
// reaches it; one cancelled after its claim was granted, or whose deletes all failed, still records.
func (s *Sweeper) record(now time.Time, pruned int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stats = engram.SweepStats{LastRunAt: now, LastPruned: pruned, TotalPruned: s.stats.TotalPruned + pruned}
}

// Stats returns a copy of the stats for recorded attempts since process start.
func (s *Sweeper) Stats() engram.SweepStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stats
}
