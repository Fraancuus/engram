//go:build integration

package sweep

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Fraancuus/engram"
	neo4jdriver "github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

// atClock is a Clock that reads t.
type atClock struct{ t time.Time }

func (c atClock) Now() time.Time { return c.t }

// TestTwoSweepersShareStoredCursorLive is the end-to-end case of issue #54: more survivor pages
// than one run's bound sit ahead of the decayed rows. A fresh Sweeper, as a new process is, takes
// the next daily claim and resumes from the cursor the first run stored on the :OpsState node.
func TestTwoSweepersShareStoredCursorLive(t *testing.T) {
	s := liveStore(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	ns := engram.Namespace("sweep-cursor-itest-" + suffix)
	job := "sweep-cursor-test-" + suffix
	const batch = 2
	const survivors = batch * (maxPassesPerRun + 6) // 30 pages of survivors
	const decayed = 4

	// Registered before the rows exist, so a failed put cannot leak them.
	var ids []engram.MemoryID
	t.Cleanup(func() {
		for _, id := range ids {
			_ = s.Delete(context.Background(), id)
		}
	})
	d, err := neo4jdriver.NewDriverWithContext(envOr("NEO4J_TEST_URI", "neo4j://localhost:7687"),
		neo4jdriver.BasicAuth(envOr("NEO4J_TEST_USER", "neo4j"), envOr("NEO4J_TEST_PASSWORD", ""), ""))
	if err != nil {
		t.Skipf("neo4j unavailable: %v", err)
	}
	t.Cleanup(func() { _ = d.Close(context.Background()) })
	t.Cleanup(func() { // the throwaway job key only, never the production one
		_, _ = neo4jdriver.ExecuteQuery(context.Background(), d, `MATCH (o:OpsState {key: $key}) DETACH DELETE o`,
			map[string]any{"key": job}, neo4jdriver.EagerResultTransformer)
	})

	// Anchored in 1999, and the sweeps run 300 days later, so the cutoff (about September 1999) is
	// older than any other row's last_accessed (the oldest in the store is 2000-01-01; other tests
	// anchor in 2000): only this test's rows can be candidates, and only they can be deleted.
	t0 := time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC)
	emb := make(engram.Vector, 384)
	emb[0] = 1
	put := func(id engram.MemoryID, typ engram.MemoryType) {
		ids = append(ids, id)
		m := engram.Memory{ID: id, Namespace: ns, Type: typ, Content: string(id), Embedding: emb, CreatedAt: t0, LastAccessed: t0}
		if err := s.Put(ctx, m); err != nil {
			t.Fatalf("put %s: %v", id, err)
		}
	}
	for i := range survivors { // procedural memories survive; ids sort before the decayed ones
		put(engram.MemoryID(fmt.Sprintf("swc-%s-a%03d", suffix, i)), engram.Procedural)
	}
	for i := range decayed {
		put(engram.MemoryID(fmt.Sprintf("swc-%s-z%03d", suffix, i)), engram.Episodic)
	}

	claimNow := t0.Add(300 * 24 * time.Hour)
	run := func(now time.Time) *Sweeper {
		sw := New(s, engram.TypeAwareDecay{}, atClock{now}, time.Hour, 30*24*time.Hour, 0.02, batch,
			slog.New(slog.NewTextHandler(io.Discard, nil)))
		sw.tick(ctx,
			func(ctx context.Context, now time.Time) (bool, engram.MemoryID, error) {
				return s.ClaimRun(ctx, job, now, 24*time.Hour)
			},
			func(ctx context.Context, claimedAt time.Time, cursor engram.MemoryID) error {
				return s.SetRunCursor(ctx, job, claimedAt, cursor)
			})
		return sw
	}
	alive := func() (n int) {
		for _, id := range ids[survivors:] {
			if _, err := s.Get(ctx, id); !errors.Is(err, engram.ErrNotFound) {
				n++
			}
		}
		return n
	}

	run(claimNow) // stops at the bound inside the survivors
	if n := alive(); n != decayed {
		t.Fatalf("first run left %d decayed rows, want all %d (it cannot reach them)", n, decayed)
	}
	fresh := run(claimNow.Add(25 * time.Hour)) // a new process, the next window
	if n := alive(); n != 0 {
		t.Errorf("fresh sweeper left %d decayed rows (pruned %d), want 0: it did not resume from the stored cursor", n, fresh.Stats().LastPruned)
	}
}
