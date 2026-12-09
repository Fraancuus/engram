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
		got, _, err := s.ClaimRun(ctx, keys[0], step.now, claimWindow)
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
		if ok, _, err := s.ClaimRun(ctx, keys[1], claimT0.Add(72*time.Hour), claimWindow); !ok || err != nil {
			t.Fatalf("seed claim = (%v, %v)", ok, err)
		}
		if ok, _, err := s.ClaimRun(ctx, keys[1], claimT0.Add(claimWindow), claimWindow); ok || err != nil {
			t.Fatalf("claim behind the record = (%v, %v), want (false, nil)", ok, err)
		}
		if _, last, _ := opsState(t, d, keys[1]); !last.Equal(claimT0.Add(72 * time.Hour)) {
			t.Errorf("last_run_at = %v, want the record unchanged", last)
		}
	})
	t.Run("a now in the local zone", func(t *testing.T) {
		ok, _, err := s.ClaimRun(ctx, keys[2], claimT0.In(time.Local), claimWindow)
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
		if ok, _, err := s.ClaimRun(cctx, keys[3], claimT0, claimWindow); ok || err == nil {
			t.Fatalf("ClaimRun = (%v, %v), want (false, an error)", ok, err)
		}
	})
}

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
					if ok, _, err := stores[0].ClaimRun(ctx, key, claimT0.Add(-25*time.Hour), claimWindow); !ok || err != nil {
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
						granted[i], _, errs[i] = stores[i%2].ClaimRun(ctx, key, now, claimWindow)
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
