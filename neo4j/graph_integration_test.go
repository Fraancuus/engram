//go:build integration

package neo4j_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Fraancuus/engram"
	eneo4j "github.com/Fraancuus/engram/neo4j"
)

// putBare stores a minimal memory (384-dim embedding) for graph tests.
func putBare(t *testing.T, s *eneo4j.Store, id engram.MemoryID, ns engram.Namespace) {
	t.Helper()
	now := time.Now().UTC()
	if err := s.Put(context.Background(), engram.Memory{
		ID: id, Namespace: ns, Type: engram.Semantic, Content: string(id),
		Embedding: embedding(384), CreatedAt: now, LastAccessed: now,
	}); err != nil {
		t.Fatalf("Put %s: %v", id, err)
	}
}

func TestStoreLink(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	ns := engram.Namespace(string(uniqueID("itest-link")))
	a, b, c := uniqueID("A"), uniqueID("B"), uniqueID("C")
	for _, id := range []engram.MemoryID{a, b, c} {
		putBare(t, s, id, ns)
	}

	if err := s.Link(ctx, a, []engram.Link{{To: b, Weight: 0.9}, {To: c, Weight: 0.7}}); err != nil {
		t.Fatalf("Link: %v", err)
	}
	const cnt = `MATCH (:Memory {id:$id})-[r:LINKS]->() RETURN count(r) AS c`
	if n := rawCount(t, cnt, map[string]any{"id": string(a)}); n != 2 {
		t.Errorf("LINKS from A = %d, want 2", n)
	}
	const wcnt = `MATCH (:Memory {id:$id})-[r:LINKS {weight:0.9}]->() RETURN count(r) AS c`
	if n := rawCount(t, wcnt, map[string]any{"id": string(a)}); n != 1 {
		t.Errorf("LINKS from A with weight 0.9 = %d, want 1", n)
	}

	// Idempotent: re-linking the same edge must not duplicate it.
	if err := s.Link(ctx, a, []engram.Link{{To: b, Weight: 0.9}}); err != nil {
		t.Fatalf("Link (re-run): %v", err)
	}
	if n := rawCount(t, cnt, map[string]any{"id": string(a)}); n != 2 {
		t.Errorf("LINKS from A after re-link = %d, want 2 (idempotent)", n)
	}

	// A missing target is skipped silently, not an error.
	if err := s.Link(ctx, a, []engram.Link{{To: uniqueID("nonexistent"), Weight: 1}}); err != nil {
		t.Fatalf("Link (missing target): %v", err)
	}
	if n := rawCount(t, cnt, map[string]any{"id": string(a)}); n != 2 {
		t.Errorf("LINKS from A after missing-target link = %d, want 2", n)
	}
}

func TestStoreNeighbors(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	nsX := engram.Namespace(string(uniqueID("itest-nb-x")))
	nsY := engram.Namespace(string(uniqueID("itest-nb-y")))
	a, b, c := uniqueID("A"), uniqueID("B"), uniqueID("C")
	redis := string(uniqueID("Redis")) // unique per run so the entity-bridge cap can't drop C
	putBare(t, s, a, nsX)
	putBare(t, s, b, nsX)
	putBare(t, s, c, nsY)
	if err := s.Link(ctx, a, []engram.Link{{To: b, Weight: 0.9}}); err != nil {
		t.Fatalf("Link: %v", err)
	}
	if err := s.LinkEntities(ctx, a, []string{redis}); err != nil {
		t.Fatalf("LinkEntities A: %v", err)
	}
	if err := s.LinkEntities(ctx, c, []string{redis}); err != nil {
		t.Fatalf("LinkEntities C: %v", err)
	}

	// Unscoped: link neighbor B and entity-bridge neighbor C (shared "Redis").
	all, err := s.Neighbors(ctx, []engram.MemoryID{a}, nil)
	if err != nil {
		t.Fatalf("Neighbors: %v", err)
	}
	byID := map[engram.MemoryID]engram.Neighbor{}
	for _, n := range all {
		byID[n.Memory.ID] = n
	}
	if nb, ok := byID[b]; !ok || nb.Via != "link" || nb.SourceID != a || nb.Weight != 0.9 {
		t.Errorf("link neighbor B = %+v (ok=%v), want via=link src=A weight=0.9", nb, ok)
	}
	if nc, ok := byID[c]; !ok || nc.Via != "entity:"+redis || nc.SourceID != a {
		t.Errorf("bridge neighbor C = %+v (ok=%v), want via=entity:%s src=A", nc, ok, redis)
	}

	// Scoped to nsX: link B stays; entity bridge C (nsY) is excluded.
	scoped, err := s.Neighbors(ctx, []engram.MemoryID{a}, []engram.Namespace{nsX})
	if err != nil {
		t.Fatalf("Neighbors scoped: %v", err)
	}
	got := map[engram.MemoryID]bool{}
	for _, n := range scoped {
		got[n.Memory.ID] = true
	}
	if !got[b] {
		t.Error("scoped Neighbors dropped link neighbor B")
	}
	if got[c] {
		t.Error("scoped Neighbors leaked cross-namespace bridge C")
	}
}

func TestStoreLinkNotFound(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	ns := engram.Namespace(string(uniqueID("itest-link-nf")))
	target := uniqueID("target")
	putBare(t, s, target, ns)
	err := s.Link(ctx, uniqueID("missing-source"), []engram.Link{{To: target, Weight: 1}})
	if !errors.Is(err, engram.ErrNotFound) {
		t.Fatalf("Link(missing source): want engram.ErrNotFound, got %v", err)
	}
}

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

// TestStoreLinkHealsASweepPass races Link against DeleteIfStale called back to back over
// every target, as the sweep does: Link must not give up while the targets vanish one by one.
func TestStoreLinkHealsASweepPass(t *testing.T) {
	s := testStore(t)
	d := testDriver(t)
	now := time.Now().UTC().Truncate(time.Millisecond)
	cutoff := now.Add(-time.Hour)
	const rounds, stale = 60, 5

	per := stale + 2 // source, stale targets, one kept target
	ids := staleRows(t, d, per*rounds, now.Add(-2*time.Hour))
	srcs, gones := make([]string, 0, rounds), make([]string, 0, rounds*stale)
	pairs := make([]map[string]any, rounds)
	linkErrs, delErrs := make([]error, rounds), make([]error, rounds)
	for i := range rounds {
		row := ids[per*i : per*(i+1)]
		src, kept := row[0], row[per-1]
		srcs = append(srcs, string(src))
		pairs[i] = map[string]any{"src": string(src), "kept": string(kept)}
		links := make([]engram.Link, 0, per-1)
		for _, id := range row[1:] {
			links = append(links, engram.Link{To: id, Weight: 0.9})
		}
		for _, id := range row[1 : per-1] {
			gones = append(gones, string(id))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		gate := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-gate
			linkErrs[i] = s.Link(ctx, src, links)
		}()
		go func() {
			defer wg.Done()
			<-gate
			for _, id := range row[1 : per-1] {
				deleted, err := s.DeleteIfStale(ctx, id, cutoff)
				if err == nil && !deleted {
					err = errors.New("DeleteIfStale kept a stale row")
				}
				if err != nil {
					delErrs[i] = err
					return
				}
			}
		}()
		close(gate)
		wg.Wait()
		cancel()
	}

	var failed int
	for i := range rounds {
		if linkErrs[i] != nil || delErrs[i] != nil {
			failed++
			t.Errorf("round %d: Link returned %v, DeleteIfStale returned %v; want nil and nil", i, linkErrs[i], delErrs[i])
		}
	}
	t.Logf("%d of %d rounds failed", failed, rounds)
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
}

// TestStoreLinkSourceDeletedMidStatement races Link against a delete of its source: every
// result is nil or engram.ErrNotFound, never a raw EntityNotFound.
func TestStoreLinkSourceDeletedMidStatement(t *testing.T) {
	s := testStore(t)
	d := testDriver(t)
	now := time.Now().UTC().Truncate(time.Millisecond)
	const rounds = 60

	ids := staleRows(t, d, 2*rounds, now.Add(-2*time.Hour))
	errs, delErrs := make([]error, rounds), make([]error, rounds)
	for i := range rounds {
		src, kept := ids[2*i], ids[2*i+1]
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
			errs[i] = s.Link(ctx, src, []engram.Link{{To: kept, Weight: 0.9}})
		}()
		go func() {
			defer wg.Done()
			<-gate
			if linkFirst {
				time.Sleep(lag)
			}
			delErrs[i] = s.Delete(ctx, src)
		}()
		close(gate)
		wg.Wait()
		cancel()
	}

	var notFound, ok int
	for i := range rounds {
		if delErrs[i] != nil {
			t.Errorf("round %d: Delete returned %v", i, delErrs[i])
		}
		switch {
		case errs[i] == nil:
			ok++
		case errors.Is(errs[i], engram.ErrNotFound):
			notFound++
		default:
			t.Errorf("round %d: Link returned %v, want nil or ErrNotFound", i, errs[i])
		}
	}
	t.Logf("%d nil, %d ErrNotFound of %d rounds", ok, notFound, rounds)
	if notFound == 0 {
		t.Log("the race never hit a deleted source in this run")
	}
}

// TestStoreLinkSkipsTargetInAnotherNamespace: a target in another namespace is skipped like a
// missing one, while a same-namespace target in the same call still gets its edge (issue #43).
func TestStoreLinkSkipsTargetInAnotherNamespace(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	nsA := engram.Namespace(string(uniqueID("itest-link-xa")))
	nsB := engram.Namespace(string(uniqueID("itest-link-xb")))
	a, same, other := uniqueID("A"), uniqueID("same"), uniqueID("other")
	putBare(t, s, a, nsA)
	putBare(t, s, same, nsA)
	putBare(t, s, other, nsB)

	if err := s.Link(ctx, a, []engram.Link{{To: other, Weight: 0.9}, {To: same, Weight: 0.8}}); err != nil {
		t.Fatalf("Link: %v", err)
	}
	const cnt = `MATCH (:Memory {id:$id})-[r:LINKS]->(:Memory {id:$to}) RETURN count(r) AS c`
	if n := rawCount(t, cnt, map[string]any{"id": string(a), "to": string(other)}); n != 0 {
		t.Errorf("LINKS A->other (other namespace) = %d, want 0", n)
	}
	if n := rawCount(t, cnt, map[string]any{"id": string(a), "to": string(same)}); n != 1 {
		t.Errorf("LINKS A->same = %d, want 1", n)
	}
}
