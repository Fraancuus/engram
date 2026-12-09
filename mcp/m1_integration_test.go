//go:build integration

package mcp

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	neo4jdriver "github.com/neo4j/neo4j-go-driver/v5/neo4j"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/inference"
	eneo4j "github.com/Fraancuus/engram/neo4j"
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

var (
	nsSeq   atomic.Uint64
	madeMu  sync.Mutex
	madeNSs []string // every uniqueNS of this run, in creation order
)

// uniqueNS gives each test run an isolated universe in the shared dev DB. The counter keeps
// names distinct where the clock is too coarse to (Windows); liveHandlers deletes what they hold.
func uniqueNS(base string) engram.Namespace {
	ns := fmt.Sprintf("%s-%d-%d", base, time.Now().UnixNano(), nsSeq.Add(1))
	madeMu.Lock()
	madeNSs = append(madeNSs, ns)
	madeMu.Unlock()
	return engram.Namespace(ns)
}

// removeWritten deletes, when t ends, the memories in the namespaces uniqueNS made during the
// test, then the entities they mentioned that no remaining memory mentions. The tests are
// sequential, so every namespace made since this call belongs to t. Exact namespaces only.
func removeWritten(t *testing.T) {
	t.Helper()
	madeMu.Lock()
	start := len(madeNSs)
	madeMu.Unlock()
	d, err := neo4jdriver.NewDriverWithContext(
		envOr("NEO4J_TEST_URI", "neo4j://localhost:7687"), neo4jdriver.NoAuth())
	if err != nil {
		t.Fatalf("neo4j driver: %v", err)
	}
	t.Cleanup(func() { _ = d.Close(context.Background()) })
	t.Cleanup(func() {
		madeMu.Lock()
		nss := append([]string(nil), madeNSs[start:]...)
		madeMu.Unlock()
		run := func(q string) {
			if _, err := neo4jdriver.ExecuteQuery(context.Background(), d, q,
				map[string]any{"ns": nss}, neo4jdriver.EagerResultTransformer); err != nil {
				t.Errorf("remove rows written by the test: %v", err)
			}
		}
		// One statement: the entities are found through the memories before they go.
		run(`MATCH (m:Memory) WHERE m.namespace IN $ns
OPTIONAL MATCH (m)-[:MENTIONS]->(e:Entity)
WITH collect(DISTINCT m) AS ms, collect(DISTINCT e) AS es
FOREACH (m IN ms | DETACH DELETE m)
WITH es UNWIND es AS e
WITH e WHERE NOT EXISTS { (e)<-[:MENTIONS]-(:Memory) }
DETACH DELETE e`)
	})
}

// liveHandlers wires the real TEI embedder and Neo4j store into Tools, or skips.
func liveHandlers(t *testing.T) *Tools {
	t.Helper()
	store, err := eneo4j.New(context.Background(),
		envOr("NEO4J_TEST_URI", "neo4j://localhost:7687"),
		envOr("NEO4J_TEST_USER", "neo4j"),
		os.Getenv("NEO4J_TEST_PASSWORD"))
	if err != nil {
		t.Skipf("neo4j unavailable (%v); run: docker compose up -d --wait", err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	removeWritten(t)
	return &Tools{
		embedder:         inference.New(envOr("TEI_TEST_URL", "http://localhost:8080")),
		reranker:         inference.NewReranker(envOr("TEI_RERANK_TEST_URL", "http://localhost:8081")),
		decay:            engram.TypeAwareDecay{},
		store:            store,
		forget:           store,
		stats:            store,
		statsRowCap:      defaultStatsRowCap,
		clock:            clockAt(time.Now().UTC()), // real "now": a 2023 clock makes rows sweep-eligible
		dedupThreshold:   defaultDedupThreshold,
		seedN:            defaultSeedN,
		rerankCandidates: defaultRerankCandidates,
		maxTokens:        defaultMaxTokens,
		wSim:             defaultWSim,
		wImp:             defaultWImp,
		wRet:             defaultWRet,
		softThreshold:    defaultSoftThresh,
		log:              slog.New(slog.NewTextHandler(io.Discard, nil)),
		newID:            newMemoryID,
	}
}

func mustRemember(t *testing.T, h *Tools, in RememberInput) RememberOutput {
	t.Helper()
	out, err := h.doRemember(context.Background(), in)
	if err != nil {
		t.Fatalf("remember %q: %v", in.Content, err)
	}
	return out
}

// TestM1RecallRanks is the M1 store->search demo: distinct memories go in, and a semantic
// query ranks the relevant one first. It also exercises the entity-write path.
func TestM1RecallRanks(t *testing.T) {
	h := liveHandlers(t)
	ns := string(uniqueNS("m1-rank"))
	paris := mustRemember(t, h, RememberInput{
		Content: "The capital of France is Paris.", Type: "semantic", Namespace: ns,
		Entities: []string{"France", "Paris"},
	})
	mustRemember(t, h, RememberInput{
		Content: "Goroutines are Go's lightweight concurrency primitive.", Type: "semantic", Namespace: ns,
	})

	out, err := h.doRecall(context.Background(),
		RecallInput{Query: "What is the capital of France?", Namespaces: []string{ns}})
	if err != nil {
		t.Fatalf("recall: %v", err)
	}
	if len(out.Results) == 0 {
		t.Fatal("recall returned no results")
	}
	if out.Results[0].ID != paris.MemoryID {
		t.Errorf("top result = %q, want the Paris memory %q", out.Results[0].ID, paris.MemoryID)
	}
}

// TestM1Dedup verifies remembering identical content reinforces rather than duplicates.
func TestM1Dedup(t *testing.T) {
	h := liveHandlers(t)
	ns := string(uniqueNS("m1-dedup"))
	in := RememberInput{Content: "Engram deduplicates near-identical memories.", Type: "episodic", Namespace: ns}
	first := mustRemember(t, h, in)
	if first.Deduped {
		t.Fatal("first remember must not be deduped")
	}
	second := mustRemember(t, h, in)
	if !second.Deduped {
		t.Error("second remember of identical content should be deduped")
	}
	if second.MemoryID != first.MemoryID {
		t.Errorf("dedup id = %q, want %q", second.MemoryID, first.MemoryID)
	}
}

// TestM1NamespaceScoping verifies recall restricted to a namespace excludes others.
func TestM1NamespaceScoping(t *testing.T) {
	h := liveHandlers(t)
	nsA := string(uniqueNS("m1-scope-a"))
	nsB := string(uniqueNS("m1-scope-b"))
	a := mustRemember(t, h, RememberInput{Content: "Project Orca ships next quarter.", Type: "semantic", Namespace: nsA})

	outB, err := h.doRecall(context.Background(),
		RecallInput{Query: "When does Orca ship?", Namespaces: []string{nsB}})
	if err != nil {
		t.Fatalf("recall nsB: %v", err)
	}
	for _, r := range outB.Results {
		if r.ID == a.MemoryID {
			t.Errorf("nsB-scoped recall leaked the nsA memory %q", a.MemoryID)
		}
	}

	outA, err := h.doRecall(context.Background(),
		RecallInput{Query: "When does Orca ship?", Namespaces: []string{nsA}})
	if err != nil {
		t.Fatalf("recall nsA: %v", err)
	}
	found := false
	for _, r := range outA.Results {
		if r.ID == a.MemoryID {
			found = true
		}
	}
	if !found {
		t.Errorf("nsA-scoped recall did not find the memory %q", a.MemoryID)
	}
}
