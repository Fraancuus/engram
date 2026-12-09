//go:build integration

package neo4j_test

import (
	"context"
	"math"
	"math/rand"
	"testing"
	"time"

	"github.com/Fraancuus/engram"
)

// TestStoreSearchSmallNamespaceNextToLarge reproduces namespace crowding: namespace big holds
// 200 rows closer to the query than the 3 rows of namespace small, so the first 50 candidates
// the index returns are all big's. Search over small must still return small's 3 rows.
func TestStoreSearchSmallNamespaceNextToLarge(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	rng := rand.New(rand.NewSource(7))
	const dim = 384
	d := make(engram.Vector, dim)
	var norm float64
	for i := range d {
		d[i] = float32(rng.NormFloat64())
		norm += float64(d[i] * d[i])
	}
	for i := range d {
		d[i] /= float32(math.Sqrt(norm))
	}
	near := func(noise float64) engram.Vector { // d plus noise: less noise ranks closer
		v := make(engram.Vector, dim)
		for i := range v {
			v[i] = d[i] + float32(rng.NormFloat64()*noise)
		}
		return v
	}
	big := engram.Namespace(string(uniqueID("itest-crowd-big")))
	small := engram.Namespace(string(uniqueID("itest-crowd-small")))
	put := func(ns engram.Namespace, base string, v engram.Vector) {
		id := uniqueID(base)
		m := engram.Memory{ID: id, Namespace: ns, Type: engram.Semantic, Content: string(id), Embedding: v, CreatedAt: now, LastAccessed: now}
		if err := s.Put(ctx, m); err != nil {
			t.Fatalf("Put %s: %v", id, err)
		}
	}
	for range 200 {
		put(big, "big", near(0.0003))
	}
	for range 3 {
		put(small, "small", near(0.001))
	}
	got, err := s.Search(ctx, []engram.Namespace{small}, d, 5)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 3 {
		t.Errorf("Search over the small namespace returned %d rows, want its 3", len(got))
	}
	for _, r := range got {
		if r.Namespace != small {
			t.Errorf("result %q in namespace %q, want %q", r.ID, r.Namespace, small)
		}
	}
}
