//go:build integration

package neo4j_test

import (
	"context"
	"sync"
	"testing"
	"time"

	eneo4j "github.com/Fraancuus/engram/neo4j"
	neo4jdriver "github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

// opsCursor reads the cursor property of key's node; ok is false when the property is absent.
func opsCursor(t *testing.T, d neo4jdriver.DriverWithContext, key string) (cursor string, ok bool) {
	t.Helper()
	res, err := neo4jdriver.ExecuteQuery(context.Background(), d,
		`MATCH (o:OpsState {key: $key}) RETURN o.cursor AS c`,
		map[string]any{"key": key}, neo4jdriver.EagerResultTransformer)
	if err != nil || len(res.Records) != 1 {
		t.Fatalf("read cursor %q: %v", key, err)
	}
	v, _ := res.Records[0].Get("c")
	if v == nil {
		return "", false
	}
	return v.(string), true
}

func TestStoreRunCursorRoundTrip(t *testing.T) {
	s := testStore(t)
	d := testDriver(t)
	ctx := context.Background()
	key := claimKeys(t, d, "cursor", 1)[0]

	if ok, cur, err := s.ClaimRun(ctx, key, claimT0, claimWindow); !ok || cur != "" || err != nil {
		t.Fatalf("first claim = (%v, %q, %v), want (true, empty, nil)", ok, cur, err)
	}
	if err := s.SetRunCursor(ctx, key, claimT0, "m-0042"); err != nil {
		t.Fatalf("SetRunCursor: %v", err)
	}
	// A denied claim returns no cursor and leaves the stored one.
	if ok, cur, err := s.ClaimRun(ctx, key, claimT0.Add(time.Hour), claimWindow); ok || cur != "" || err != nil {
		t.Fatalf("denied claim = (%v, %q, %v), want (false, empty, nil)", ok, cur, err)
	}
	t1 := claimT0.Add(claimWindow)
	if ok, cur, err := s.ClaimRun(ctx, key, t1, claimWindow); !ok || cur != "m-0042" || err != nil {
		t.Fatalf("second claim = (%v, %q, %v), want (true, m-0042, nil)", ok, cur, err)
	}
	// A short page clears it: the property is removed, not left empty.
	if err := s.SetRunCursor(ctx, key, t1, ""); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if _, has := opsCursor(t, d, key); has {
		t.Error("cursor property still present after clearing")
	}
	if ok, cur, err := s.ClaimRun(ctx, key, t1.Add(claimWindow), claimWindow); !ok || cur != "" || err != nil {
		t.Fatalf("third claim = (%v, %q, %v), want (true, empty, nil)", ok, cur, err)
	}
}

// Production passes a wall-clock now: sub-second precision, in the Local zone. The guard compares
// the stored last_run_at with claimedAt, so the round trip must still match.
func TestStoreRunCursorWallClockRoundTrip(t *testing.T) {
	s := testStore(t)
	d := testDriver(t)
	ctx := context.Background()
	key := claimKeys(t, d, "wall", 1)[0]

	now := claimT0.Add(123456789 * time.Nanosecond).In(time.Local)
	if ok, _, err := s.ClaimRun(ctx, key, now, claimWindow); !ok || err != nil {
		t.Fatalf("claim = (%v, %v)", ok, err)
	}
	if err := s.SetRunCursor(ctx, key, now, "m-0042"); err != nil {
		t.Fatalf("SetRunCursor: %v", err)
	}
	next := now.Add(claimWindow).In(time.Local)
	if ok, cur, err := s.ClaimRun(ctx, key, next, claimWindow); !ok || cur != "m-0042" || err != nil {
		t.Fatalf("next claim = (%v, %q, %v), want (true, m-0042, nil): the save did not match its claim", ok, cur, err)
	}
}

// A holder whose run has been superseded cannot overwrite the newer run's cursor.
func TestStoreSetRunCursorIgnoresSupersededHolder(t *testing.T) {
	s := testStore(t)
	d := testDriver(t)
	ctx := context.Background()
	key := claimKeys(t, d, "stale", 1)[0]

	if ok, _, err := s.ClaimRun(ctx, key, claimT0, claimWindow); !ok || err != nil {
		t.Fatalf("claim A = (%v, %v)", ok, err)
	}
	t1 := claimT0.Add(claimWindow)
	if ok, _, err := s.ClaimRun(ctx, key, t1, claimWindow); !ok || err != nil {
		t.Fatalf("claim B = (%v, %v)", ok, err)
	}
	if err := s.SetRunCursor(ctx, key, t1, "from-B"); err != nil {
		t.Fatalf("B save: %v", err)
	}
	if err := s.SetRunCursor(ctx, key, claimT0, "from-A"); err != nil {
		t.Fatalf("stale A save returned an error: %v", err)
	}
	if got, _ := opsCursor(t, d, key); got != "from-B" {
		t.Errorf("cursor = %q after a superseded holder wrote, want from-B", got)
	}
	// A save for a job that was never claimed creates nothing.
	missing := key + "-missing"
	t.Cleanup(func() {
		_, _ = neo4jdriver.ExecuteQuery(context.Background(), d, `MATCH (o:OpsState {key: $key}) DETACH DELETE o`,
			map[string]any{"key": missing}, neo4jdriver.EagerResultTransformer)
	})
	if err := s.SetRunCursor(ctx, missing, claimT0, "x"); err != nil {
		t.Fatalf("save on a missing node: %v", err)
	}
	if n, _, _ := opsState(t, d, missing); n != 0 {
		t.Errorf("SetRunCursor created %d nodes for an unclaimed job", n)
	}
}

// A superseded holder's late save racing the newer holder's claim and save never wins: after each
// round the stored cursor is the newest holder's.
func TestStoreSetRunCursorRace(t *testing.T) {
	stores := []*eneo4j.Store{testStore(t), testStore(t)}
	d := testDriver(t)
	ctx := context.Background()
	const rounds = 30
	for r, key := range claimKeys(t, d, "race", rounds) {
		if ok, _, err := stores[0].ClaimRun(ctx, key, claimT0, claimWindow); !ok || err != nil {
			t.Fatalf("round %d: claim A = (%v, %v)", r, ok, err)
		}
		t1 := claimT0.Add(claimWindow)
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() { // B claims, then saves its own cursor
			defer wg.Done()
			<-start
			if ok, _, err := stores[1].ClaimRun(ctx, key, t1, claimWindow); !ok || err != nil {
				t.Errorf("round %d: claim B = (%v, %v)", r, ok, err)
				return
			}
			if err := stores[1].SetRunCursor(ctx, key, t1, "from-B"); err != nil {
				t.Errorf("round %d: B save: %v", r, err)
			}
		}()
		go func() { // A's window has passed to B; its late save races B's claim
			defer wg.Done()
			<-start
			if err := stores[0].SetRunCursor(ctx, key, claimT0, "from-A"); err != nil {
				t.Errorf("round %d: A save: %v", r, err)
			}
		}()
		close(start)
		wg.Wait()
		if got, _ := opsCursor(t, d, key); got != "from-B" {
			t.Errorf("round %d: cursor = %q, want from-B", r, got)
		}
	}
}
