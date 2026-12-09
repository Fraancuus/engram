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
// satisfied by *neo4j.Store and the fakes in mock. PruneCandidates returns up to limit
// candidates last accessed before `before`, ordered by id ascending, starting after the id
// `after` (empty means from the start): paging is keyed on id, so deleting rows never shifts
// a page. DeleteIfStale deletes a candidate only while it is still unpinned and last accessed
// before `before`, and reports whether it did. A row that is already gone is (false, nil), not
// an error.
type Pruner interface {
	PruneCandidates(ctx context.Context, before time.Time, after engram.MemoryID, limit int) ([]engram.Memory, error)
	DeleteIfStale(ctx context.Context, id engram.MemoryID, before time.Time) (deleted bool, err error)
}

// Claim asks whether this process may sweep at now. Run consumes it; engramd implements it with a
// closure over (*neo4j.Store).ClaimRun, so processes that share a store take turns. A false result
// means another process has swept within the window. A granted claim also returns the cursor the
// last granted run stored, where this run resumes; empty means the front.
type Claim func(ctx context.Context, now time.Time) (granted bool, cursor engram.MemoryID, err error)

// SaveCursor stores where the run claimed at claimedAt stopped, for the next granted run, whichever
// process it is. Empty clears it. engramd implements it with a closure over
// (*neo4j.Store).SetRunCursor, which writes only while claimedAt is still the stored run time.
type SaveCursor func(ctx context.Context, claimedAt time.Time, cursor engram.MemoryID) error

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
	pruned, _, _, err = s.pass(ctx, now, "")
	return pruned, err
}

// pass is SweepOnce for the page of candidates after the id `after`. It also reports how many
// candidates it read, so an attempt can tell a full page from the end of the backlog, and the
// id of the last one, the cursor for the next page.
func (s *Sweeper) pass(ctx context.Context, now time.Time, after engram.MemoryID) (pruned, read int, last engram.MemoryID, err error) {
	before := now.Add(-s.grace)
	cands, err := s.pruner.PruneCandidates(ctx, before, after, s.batch)
	if err != nil {
		return 0, 0, after, fmt.Errorf("sweep candidates: %w", err)
	}
	if len(cands) > 0 {
		last = cands[len(cands)-1].ID
	}
	for _, m := range cands {
		if err := ctx.Err(); err != nil {
			return pruned, len(cands), last, fmt.Errorf("sweep delete: %w", err)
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
	return pruned, len(cands), last, nil
}

// Run makes attempts until ctx is cancelled: one once firstDelay has elapsed, then one per
// interval. A firstDelay of zero makes the first attempt immediately. Each attempt asks claim and
// sweeps only when it is granted; a nil claim is always granted and starts from the front, and a
// nil save keeps no cursor. Each attempt recovers from a panic so one bad sweep cannot take the
// process down.
func (s *Sweeper) Run(ctx context.Context, firstDelay time.Duration, claim Claim, save SaveCursor) {
	first := time.NewTimer(firstDelay)
	defer first.Stop()
	select {
	case <-ctx.Done():
		return
	case <-first.C:
		s.tick(ctx, claim, save)
	}
	t := time.NewTicker(s.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.tick(ctx, claim, save)
		}
	}
}

// tick is one attempt. It reads now once, so the claim and every pass use the same time. A
// granted attempt walks the candidates a page per pass, each page starting after the last id of
// the one before, until a page comes back short (the end of the backlog) or maxPassesPerRun
// passes have run. A page of survivors prunes nothing but does not end the walk. A granted attempt
// starts at the cursor its claim returned. One that stops at the bound saves the id it stopped at,
// so the next granted attempt, in any process, resumes there; one that reaches a short page saves
// empty, so the next starts from the front. A failed save is logged once and does not fail the
// attempt: the next one starts from the older stored cursor. An id is never read twice in one attempt.
func (s *Sweeper) tick(ctx context.Context, claim Claim, save SaveCursor) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Error("sweep: recovered panic", "panic", r)
		}
	}()
	now := s.clock.Now()
	var after engram.MemoryID
	if claim != nil {
		granted, cursor, err := claim(ctx, now)
		if err != nil {
			if ctx.Err() == nil { // a claim cut short by cancellation is not a failure
				s.log.Error("sweep claim failed", "err", err)
			}
			return
		}
		if !granted {
			return // another process swept within the window
		}
		after = cursor
	}
	total, after, ok := s.walk(ctx, now, after)
	if !ok {
		return
	}
	if claim != nil {
		s.saveCursor(ctx, now, save, after)
	}
	s.record(now, total)
	if total > 0 {
		s.log.Info("sweep pruned decayed memories", "count", total)
	}
}

// walk is the drain of one granted attempt: it reads pages from the cursor after, up to
// maxPassesPerRun, and returns how many rows it pruned and the cursor to store (the last id read
// when the bound stopped it, empty at a short page). ok is false when the first pass failed with
// ctx still live: nothing advanced, so the attempt records and saves nothing.
func (s *Sweeper) walk(ctx context.Context, now time.Time, after engram.MemoryID) (total int, cursor engram.MemoryID, ok bool) {
	for i := range maxPassesPerRun {
		if ctx.Err() != nil {
			break // shutting down: keep what the earlier passes pruned
		}
		n, read, last, err := s.pass(ctx, now, after)
		total += n
		if err != nil {
			if ctx.Err() != nil {
				break // cancellation is not a failure; record what was pruned
			}
			s.log.Error("sweep failed", "err", err, "pass", i+1)
			if i == 0 {
				return total, after, false
			}
			break // keep what the earlier passes pruned
		}
		if read < s.batch {
			after = "" // the end of the backlog: the next attempt starts from the front
			break
		}
		after = last
	}
	return total, after, true
}

// saveCursor stores cursor through save. A cancelled attempt does not save, and a failed save is
// logged once and does not fail the attempt.
func (s *Sweeper) saveCursor(ctx context.Context, now time.Time, save SaveCursor, cursor engram.MemoryID) {
	if save == nil || ctx.Err() != nil {
		return
	}
	if err := save(ctx, now, cursor); err != nil && ctx.Err() == nil {
		s.log.Error("sweep cursor not saved", "err", err)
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
