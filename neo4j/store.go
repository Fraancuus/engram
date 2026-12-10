package neo4j

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Fraancuus/engram"
	neo4jdriver "github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

var _ engram.MemoryStore = (*Store)(nil)

// Store is a Neo4j-backed engram.MemoryStore. Construct it with New; the zero value is
// not usable. It is safe for concurrent use — the driver manages its own pool.
type Store struct {
	driver neo4jdriver.DriverWithContext
}

// New connects to Neo4j at uri (e.g. "neo4j://localhost:7687") and verifies
// connectivity. If password is empty it connects with no authentication — the local dev
// stack runs NEO4J_AUTH=none (auth is out of v1 scope) — otherwise it uses basic auth.
func New(ctx context.Context, uri, user, password string) (*Store, error) {
	auth := neo4jdriver.NoAuth()
	if password != "" {
		auth = neo4jdriver.BasicAuth(user, password, "")
	}
	driver, err := neo4jdriver.NewDriverWithContext(uri, auth)
	if err != nil {
		return nil, fmt.Errorf("neo4j driver %q: %w", uri, err)
	}
	if err := driver.VerifyConnectivity(ctx); err != nil {
		_ = driver.Close(ctx)
		return nil, fmt.Errorf("neo4j connect %q: %w", uri, err)
	}
	return &Store{driver: driver}, nil
}

// Close releases the driver's connection pool.
func (s *Store) Close(ctx context.Context) error {
	if err := s.driver.Close(ctx); err != nil {
		return fmt.Errorf("neo4j close: %w", err)
	}
	return nil
}

// Put upserts m as a :Memory node. It MERGEs on id so re-running is idempotent, and
// writes the embedding through db.create.setNodeVectorProperty so it lands in the native
// vector index. Every value is passed as a query parameter — no Cypher is built from
// input.
func (s *Store) Put(ctx context.Context, m engram.Memory) error {
	const q = `
MERGE (m:Memory {id: $id})
SET m.namespace = $namespace,
    m.type = $type,
    m.content = $content,
    m.importance = $importance,
    m.stability = $stability,
    m.access_count = $access_count,
    m.created_at = $created_at,
    m.last_accessed = $last_accessed,
    m.source = $source,
    m.superseded = $superseded,
    m.pinned = $pinned,
    m.forgotten = $forgotten
WITH m
CALL db.create.setNodeVectorProperty(m, 'embedding', $embedding)`
	params := map[string]any{
		"id":           string(m.ID),
		"namespace":    string(m.Namespace),
		"type":         string(m.Type),
		"content":      m.Content,
		"importance":   m.Importance,
		"stability":    m.Stability,
		"access_count": m.AccessCount,
		// Normalize to UTC: Neo4j rejects Go's Local zone (its name "Local" is not a
		// valid IANA zone id). We persist instants, so UTC is the canonical form.
		"created_at":    m.CreatedAt.UTC(),
		"last_accessed": m.LastAccessed.UTC(),
		"source":        m.Source,
		"superseded":    m.Superseded,
		"pinned":        m.Pinned,
		"forgotten":     m.Forgotten,
		"embedding":     toFloat64(m.Embedding),
	}
	if _, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q, params, neo4jdriver.EagerResultTransformer); err != nil {
		return fmt.Errorf("put memory %q: %w", m.ID, err)
	}
	return nil
}

// Get returns the memory with the given id, or engram.ErrNotFound if none exists.
func (s *Store) Get(ctx context.Context, id engram.MemoryID) (engram.Memory, error) {
	const q = `MATCH (m:Memory {id: $id}) RETURN m`
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q,
		map[string]any{"id": string(id)}, neo4jdriver.EagerResultTransformer)
	if err != nil {
		return engram.Memory{}, fmt.Errorf("get memory %q: %w", id, err)
	}
	if len(res.Records) == 0 {
		return engram.Memory{}, fmt.Errorf("get memory %q: %w", id, engram.ErrNotFound)
	}
	raw, ok := res.Records[0].Get("m")
	if !ok {
		return engram.Memory{}, fmt.Errorf("get memory %q: result missing node", id)
	}
	node, ok := raw.(neo4jdriver.Node)
	if !ok {
		return engram.Memory{}, fmt.Errorf("get memory %q: result is %T, want node", id, raw)
	}
	m, err := mapToMemory(node.Props)
	if err != nil {
		return engram.Memory{}, fmt.Errorf("get memory %q: %w", id, err)
	}
	return m, nil
}

// maxFetch caps how many nearest rows one vector-index query may ask for. Neo4j 5.26 has no
// filtered vector search, so Search widens the candidate set until the namespace filter yields k
// rows; this bound keeps a store that never yields them from being scanned without limit.
const maxFetch = 10_000

// firstFetch is the first candidate count for a request of k rows: five times k, at least 50.
func firstFetch(k int) int {
	if k > maxFetch/5 {
		return maxFetch
	}
	return max(k*5, 50)
}

// nextFetch is the candidate count after cur: four times larger, clamped to maxFetch. It
// reports false once cur has reached the cap.
func nextFetch(cur int) (int, bool) {
	if cur >= maxFetch {
		return 0, false
	}
	return min(cur*4, maxFetch), true
}

// shouldWiden reports whether a query that kept fewer than k rows out of total candidates
// should be repeated with more: only when the index returned all fetch it was asked for (so
// more rows may exist) and the cap is not reached. Cost case: a namespace that truly holds
// fewer than k rows, in a store larger than the cap, runs all 5 queries (up to a 10,000-row
// index search) on every remember and recall in that namespace. That is bounded, and a filtered
// vector search, which this Neo4j lacks, would remove it.
func shouldWiden(kept, k, total, fetch int) bool {
	return kept < k && total >= fetch && fetch < maxFetch
}

// Search returns up to k memories most similar to vec, ranked by cosine similarity
// (descending). If namespaces is non-empty, results are restricted to those universes.
// The vector index cannot filter, so Search asks it for a candidate set, filters by namespace,
// and, while the filtered set is short of k and the index returned a full candidate set, asks
// again with four times as many candidates, up to maxFetch.
func (s *Store) Search(ctx context.Context, namespaces []engram.Namespace, vec engram.Vector, k int) ([]engram.RecallResult, error) {
	if k < 1 {
		k = 1
	}
	ns := make([]string, len(namespaces))
	for i, n := range namespaces {
		ns[i] = string(n)
	}
	// The index yields candidates best first, so the first k that pass the filter are the
	// answer. One row comes back: the candidate count and the kept rows as parallel lists.
	const q = `
CALL db.index.vector.queryNodes('memory_embedding', $fetch, $vec)
YIELD node, score
WITH node, score ORDER BY score DESC
WITH collect({node: node, score: score}) AS cand
WITH size(cand) AS total, [c IN cand WHERE size($namespaces) = 0 OR c.node.namespace IN $namespaces][..$k] AS kept
RETURN total,
  [n IN [c IN kept | c.node] | n {.id, .namespace, .type, .content, .source, .importance, .stability, .superseded, .pinned, .forgotten, .access_count, .created_at, .last_accessed}] AS ms,
  [c IN kept | c.score] AS scores`
	fetch := firstFetch(k)
	for {
		params := map[string]any{
			"fetch":      fetch,
			"vec":        toFloat64(vec),
			"namespaces": ns,
			"k":          k,
		}
		res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q, params, neo4jdriver.EagerResultTransformer)
		if err != nil {
			return nil, fmt.Errorf("search: %w", err)
		}
		out, total, err := searchResults(res.Records)
		if err != nil {
			return nil, err
		}
		if !shouldWiden(len(out), k, total, fetch) {
			return out, nil
		}
		fetch, _ = nextFetch(fetch)
	}
}

// searchResults maps the single row of the Search query to results and the candidate count.
func searchResults(records []*neo4jdriver.Record) ([]engram.RecallResult, int, error) {
	if len(records) != 1 {
		return nil, 0, fmt.Errorf("search: got %d rows, want 1", len(records))
	}
	rec := records[0]
	total, ok := rec.Values[0].(int64)
	if !ok {
		return nil, 0, fmt.Errorf("search: candidate count is %T, want int64", rec.Values[0])
	}
	ms, ok1 := rec.Values[1].([]any)
	scores, ok2 := rec.Values[2].([]any)
	if !ok1 || !ok2 || len(ms) != len(scores) {
		return nil, 0, fmt.Errorf("search: malformed result lists")
	}
	out := make([]engram.RecallResult, 0, len(ms))
	for i, raw := range ms {
		p, ok := raw.(map[string]any)
		if !ok {
			return nil, 0, fmt.Errorf("search: memory is %T, want map", raw)
		}
		m, err := mapToMemory(p)
		if err != nil {
			return nil, 0, fmt.Errorf("search: %w", err)
		}
		score, ok := scores[i].(float64)
		if !ok {
			return nil, 0, fmt.Errorf("search: score is %T, want float64", scores[i])
		}
		out = append(out, engram.RecallResult{Memory: m, Score: score})
	}
	return out, int(total), nil
}

// Reinforce records an access: it increments access_count and sets last_accessed to now.
// It returns engram.ErrNotFound if no memory has the given id, including one deleted while
// this call waited for its lock.
func (s *Store) Reinforce(ctx context.Context, id engram.MemoryID, now time.Time) error {
	// The statement writes before it reads. The SET of last_accessed takes the row's write
	// lock, so a row deleted while this call waited is gone at the second MATCH, the count is
	// 0, and the code below maps 0 to engram.ErrNotFound. The increment is on the re-matched
	// row, not in the first SET, because a statement that reads a property before it writes
	// deadlocks against the lock-first DeleteIfStale. The driver retries the deadlock, so the
	// call still succeeds, but it takes about 2 s instead of a few milliseconds. A writer that
	// reports on one row must write before it reads. PropagateReinforce reads its neighbours
	// first: it claims nothing about one row and relies on the driver's retry.
	const q = `
MATCH (m:Memory {id: $id})
SET m.last_accessed = $now
WITH m
MATCH (x:Memory {id: $id})
SET x.access_count = x.access_count + 1
RETURN count(x) AS c`
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q,
		map[string]any{"id": string(id), "now": now.UTC()}, neo4jdriver.EagerResultTransformer)
	if err != nil {
		return fmt.Errorf("reinforce %q: %w", id, err)
	}
	if len(res.Records) == 0 {
		return fmt.Errorf("reinforce %q: %w", id, engram.ErrNotFound)
	}
	n, err := recordValue[int64](res.Records[0], "c")
	if err != nil {
		return fmt.Errorf("reinforce %q: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("reinforce %q: %w", id, engram.ErrNotFound)
	}
	return nil
}

// LinkEntities attaches the memory to the named entities, creating :Entity nodes and
// [:MENTIONS] edges as needed. It is idempotent (MERGE) and a no-op for an empty list.
// The entity id is the name itself at M1 (no normalization/aliasing yet).
func (s *Store) LinkEntities(ctx context.Context, id engram.MemoryID, names []string) error {
	if len(names) == 0 {
		return nil
	}
	const q = `
MATCH (m:Memory {id: $id})
UNWIND $names AS name
MERGE (e:Entity {id: name})
SET e.name = name
MERGE (m)-[:MENTIONS]->(e)
RETURN count(m) AS c`
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q,
		map[string]any{"id": string(id), "names": names}, neo4jdriver.EagerResultTransformer)
	if err != nil {
		return fmt.Errorf("link entities %q: %w", id, err)
	}
	if len(res.Records) == 0 {
		return fmt.Errorf("link entities %q: %w", id, engram.ErrNotFound)
	}
	n, err := recordValue[int64](res.Records[0], "c")
	if err != nil {
		return fmt.Errorf("link entities %q: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("link entities %q: %w", id, engram.ErrNotFound)
	}
	return nil
}

// Link creates weighted [:LINKS] edges from `from` to each target, idempotently (MERGE).
// A target that does not exist, including one deleted while the statement runs, or that lives
// in another namespace than `from`, is silently skipped, and self-links are refused; an empty
// list is a no-op. A deleted source returns engram.ErrNotFound. The statement runs at most
// len(links)+2 times: it reruns only on EntityNotFound.
func (s *Store) Link(ctx context.Context, from engram.MemoryID, links []engram.Link) error {
	if len(links) == 0 {
		return nil
	}
	// The write happens in a unit CALL subquery so the outer `a` row survives even when no
	// targets match, letting count(a) distinguish a missing source from zero valid targets.
	const q = `
MATCH (a:Memory {id: $from})
CALL {
  WITH a
  UNWIND $links AS lk
  MATCH (b:Memory {id: lk.to})
  WHERE b.id <> a.id AND b.namespace = a.namespace
  MERGE (a)-[r:LINKS]->(b)
  SET r.weight = lk.weight
}
RETURN count(a) AS c`
	rows := make([]map[string]any, len(links))
	for i, l := range links {
		rows[i] = map[string]any{"to": string(l.To), "weight": l.Weight}
	}
	params := map[string]any{"from": string(from), "links": rows}
	// A target deleted after MATCH found it fails the MERGE with EntityNotFound. The failed
	// attempt rolled back, and on the rerun the target no longer matches, so it is skipped like
	// one that was already gone. A deleted source reruns into the count(a) = 0 branch below.
	var res *neo4jdriver.EagerResult
	var err error
	// Each EntityNotFound means one matched node, the source or a target, was deleted and
	// committed, and a deleted node cannot match again. So the loop ends within the source plus
	// every target, plus one final clean attempt.
	attempts := len(links) + 2
	for range attempts {
		res, err = neo4jdriver.ExecuteQuery(ctx, s.driver, q, params, neo4jdriver.EagerResultTransformer)
		if !entityNotFound(err) {
			break
		}
	}
	if entityNotFound(err) {
		return fmt.Errorf("link %q: gave up after %d attempts: %w", from, attempts, err)
	}
	if err != nil {
		return fmt.Errorf("link %q: %w", from, err)
	}
	if len(res.Records) == 0 {
		return fmt.Errorf("link %q: %w", from, engram.ErrNotFound)
	}
	n, err := recordValue[int64](res.Records[0], "c")
	if err != nil {
		return fmt.Errorf("link %q: %w", from, err)
	}
	if n == 0 {
		return fmt.Errorf("link %q: %w", from, engram.ErrNotFound)
	}
	return nil
}

// neighborCapPerSeed bounds how many neighbors each seed contributes per kind, so a hub
// entity cannot explode recall expansion.
const neighborCapPerSeed = 20

// Neighbors returns memories reachable from the seeds by a 1-hop [:LINKS] edge or via a
// shared [:MENTIONS] entity (an entity bridge). Both kinds are restricted to `scope` when
// it is non-empty — entity bridges cross namespaces, and so may LINKS edges written before
// Link refused cross-namespace targets, so a scoped recall filters both; the seeds themselves
// are excluded, and each kind is capped per seed.
func (s *Store) Neighbors(ctx context.Context, seedIDs []engram.MemoryID, scope []engram.Namespace) ([]engram.Neighbor, error) {
	if len(seedIDs) == 0 {
		return nil, nil
	}
	seeds := make([]string, len(seedIDs))
	for i, id := range seedIDs {
		seeds[i] = string(id)
	}
	ns := make([]string, len(scope))
	for i, n := range scope {
		ns[i] = string(n)
	}
	const q = `
MATCH (seed:Memory) WHERE seed.id IN $seeds
CALL {
  WITH seed
  MATCH (seed)-[r:LINKS]-(nb:Memory)
  WHERE NOT nb.id IN $seeds
    AND (size($scope) = 0 OR nb.namespace IN $scope)
  RETURN nb {.id, .namespace, .type, .content, .source, .importance, .stability, .superseded, .pinned, .forgotten, .access_count, .created_at, .last_accessed} AS m, seed.id AS src, 'link' AS via, r.weight AS weight
  ORDER BY r.weight DESC LIMIT $cap
  UNION ALL
  WITH seed
  MATCH (seed)-[:MENTIONS]->(e:Entity)<-[:MENTIONS]-(nb:Memory)
  WHERE nb.id <> seed.id AND NOT nb.id IN $seeds
    AND (size($scope) = 0 OR nb.namespace IN $scope)
  RETURN nb {.id, .namespace, .type, .content, .source, .importance, .stability, .superseded, .pinned, .forgotten, .access_count, .created_at, .last_accessed} AS m, seed.id AS src, 'entity:' + e.name AS via, 1.0 AS weight
  ORDER BY nb.id LIMIT $cap
}
RETURN m, src, via, weight`
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q, map[string]any{
		"seeds": seeds, "scope": ns, "cap": neighborCapPerSeed,
	}, neo4jdriver.EagerResultTransformer)
	if err != nil {
		return nil, fmt.Errorf("neighbors: %w", err)
	}
	out := make([]engram.Neighbor, 0, len(res.Records))
	for _, rec := range res.Records {
		props, ok := rec.Get("m")
		if !ok {
			return nil, fmt.Errorf("neighbors: record missing memory")
		}
		p, ok := props.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("neighbors: memory is %T, want map", props)
		}
		m, err := mapToMemory(p)
		if err != nil {
			return nil, fmt.Errorf("neighbors: %w", err)
		}
		srcStr, err := recordValue[string](rec, "src")
		if err != nil {
			return nil, fmt.Errorf("neighbors: %w", err)
		}
		viaStr, err := recordValue[string](rec, "via")
		if err != nil {
			return nil, fmt.Errorf("neighbors: %w", err)
		}
		weight, err := recordValue[float64](rec, "weight")
		if err != nil {
			return nil, fmt.Errorf("neighbors: %w", err)
		}
		out = append(out, engram.Neighbor{
			Memory:   m,
			SourceID: engram.MemoryID(srcStr),
			Via:      viaStr,
			Weight:   weight,
		})
	}
	return out, nil
}

// Supersede marks each of ids as superseded (begins its fast archival decay). Absent ids
// are silently skipped — superseding an already-gone memory is a no-op, not an error.
func (s *Store) Supersede(ctx context.Context, ids []engram.MemoryID) error {
	if len(ids) == 0 {
		return nil
	}
	strs := make([]string, len(ids))
	for i, id := range ids {
		strs[i] = string(id)
	}
	const q = `MATCH (m:Memory) WHERE m.id IN $ids SET m.superseded = true`
	if _, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q,
		map[string]any{"ids": strs}, neo4jdriver.EagerResultTransformer); err != nil {
		return fmt.Errorf("supersede: %w", err)
	}
	return nil
}

// SetForgotten soft-forgets the memory (excluded from default recall). Returns
// engram.ErrNotFound if no memory has the id, including one deleted while this call waited
// for its lock.
func (s *Store) SetForgotten(ctx context.Context, id engram.MemoryID) error {
	// The second MATCH runs once the SET holds the row's lock, so a row deleted while the SET
	// waited counts 0, which flagOne maps to engram.ErrNotFound.
	const q = `
MATCH (m:Memory {id: $id})
SET m.forgotten = true
WITH m
MATCH (x:Memory {id: $id})
RETURN count(x) AS c`
	return s.flagOne(ctx, "set forgotten", id, q)
}

// Pin protects the memory from decay. Returns engram.ErrNotFound if no memory has the id,
// including one deleted while this call waited for its lock.
func (s *Store) Pin(ctx context.Context, id engram.MemoryID) error {
	// The second MATCH runs once the SET holds the row's lock, so a row deleted while the SET
	// waited counts 0, which flagOne maps to engram.ErrNotFound.
	const q = `
MATCH (m:Memory {id: $id})
SET m.pinned = true
WITH m
MATCH (x:Memory {id: $id})
RETURN count(x) AS c`
	return s.flagOne(ctx, "pin", id, q)
}

// flagOne runs a single-memory flag-setting query (q is a compile-time constant, never
// input) and maps a zero match count to engram.ErrNotFound.
func (s *Store) flagOne(ctx context.Context, op string, id engram.MemoryID, q string) error {
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q,
		map[string]any{"id": string(id)}, neo4jdriver.EagerResultTransformer)
	if err != nil {
		return fmt.Errorf("%s %q: %w", op, id, err)
	}
	if len(res.Records) == 0 {
		return fmt.Errorf("%s %q: %w", op, id, engram.ErrNotFound)
	}
	n, err := recordValue[int64](res.Records[0], "c")
	if err != nil {
		return fmt.Errorf("%s %q: %w", op, id, err)
	}
	if n == 0 {
		return fmt.Errorf("%s %q: %w", op, id, engram.ErrNotFound)
	}
	return nil
}

// Delete removes the memory and its relationships. Returns engram.ErrNotFound if no memory
// has the id.
func (s *Store) Delete(ctx context.Context, id engram.MemoryID) error {
	const q = `
MATCH (m:Memory {id: $id})
WITH m, count(m) AS c
DETACH DELETE m
RETURN c`
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q,
		map[string]any{"id": string(id)}, neo4jdriver.EagerResultTransformer)
	if err != nil {
		return fmt.Errorf("delete %q: %w", id, err)
	}
	if len(res.Records) == 0 {
		return fmt.Errorf("delete %q: %w", id, engram.ErrNotFound)
	}
	return nil
}

// DeleteIfStale deletes the memory and its relationships only if it is still stale: unpinned,
// with last_accessed before `before`, the predicate PruneCandidates(before) uses. It reports
// whether it deleted. A row that changed since the sweep read it, or that is already gone, is
// (false, nil). The re-check is complete only while every write that raises retrievability
// sets last_accessed or pinned.
func (s *Store) DeleteIfStale(ctx context.Context, id engram.MemoryID, before time.Time) (bool, error) {
	// The SET is there for its lock, and the REMOVE takes the property off again in the same
	// statement, so no row ever carries it. Neo4j takes a node's write lock when a statement
	// first writes to it, not when it matches it. Writing a dummy property first makes this
	// statement wait for any writer that got there earlier, and the WHERE after it then reads
	// committed values. Without the dummy write the WHERE reads the row before the lock, and
	// a row pinned or reinforced a moment ago is deleted anyway. The pair is not dead code: it
	// is the form the Neo4j Operations Manual gives in "Concurrent data access", "Lost
	// updates", example "Dummy property to acquire a write lock"
	// (https://neo4j.com/docs/operations-manual/current/database-internals/concurrent-data-access/).
	const q = `
MATCH (m:Memory {id: $id})
SET m.sweep_check = true
REMOVE m.sweep_check
WITH m
WHERE m.last_accessed < $before AND coalesce(m.pinned, false) = false
DETACH DELETE m
RETURN count(*) AS deleted`
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q,
		map[string]any{"id": string(id), "before": before.UTC()}, neo4jdriver.EagerResultTransformer)
	if err != nil {
		return false, fmt.Errorf("delete if stale %q: %w", id, err)
	}
	// count(*) always returns one row, so none is a malformed result, not a missing memory.
	if len(res.Records) == 0 {
		return false, fmt.Errorf("delete if stale %q: no result row", id)
	}
	n, err := recordValue[int64](res.Records[0], "deleted")
	if err != nil {
		return false, fmt.Errorf("delete if stale %q: %w", id, err)
	}
	return n > 0, nil
}

// PruneCandidates returns up to limit non-pinned memories whose last_accessed predates
// before and whose id sorts after the id `after` (empty: from the start), ordered by id — the
// cheap pre-filter for the decay sweep, which then computes retrievability in Go and pages
// with the last id it saw. Embeddings are projected away.
func (s *Store) PruneCandidates(ctx context.Context, before time.Time, after engram.MemoryID, limit int) ([]engram.Memory, error) {
	const q = `
MATCH (m:Memory)
WHERE m.last_accessed < $before AND coalesce(m.pinned, false) = false AND m.id > $after
WITH m ORDER BY m.id LIMIT $limit
RETURN m {.id, .namespace, .type, .content, .source, .importance, .stability, .superseded, .pinned, .forgotten, .access_count, .created_at, .last_accessed} AS m
ORDER BY m.id`
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q,
		map[string]any{"before": before.UTC(), "after": string(after), "limit": limit}, neo4jdriver.EagerResultTransformer)
	if err != nil {
		return nil, fmt.Errorf("prune candidates: %w", err)
	}
	out := make([]engram.Memory, 0, len(res.Records))
	for _, rec := range res.Records {
		raw, ok := rec.Get("m")
		if !ok {
			return nil, fmt.Errorf("prune candidates: record missing memory")
		}
		p, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("prune candidates: memory is %T, want map", raw)
		}
		m, err := mapToMemory(p)
		if err != nil {
			return nil, fmt.Errorf("prune candidates: %w", err)
		}
		out = append(out, m)
	}
	return out, nil
}

// ClaimRun records now as the last run of job and reports true when no run of job is recorded or
// the recorded one is at or before now minus window. A granted claim also returns the cursor the
// last granted run stored with SetRunCursor, empty when there is none. Otherwise it reports false
// and records nothing. With the ops_state_key constraint of schema/001_init.cypher in place,
// exactly one of several callers that claim the same job at once is granted. now comes from the
// caller's clock; the statement never reads the database clock.
func (s *Store) ClaimRun(ctx context.Context, job string, now time.Time, window time.Duration) (granted bool, cursor engram.MemoryID, err error) {
	// The SET and REMOVE take the node's write lock before the WHERE reads last_run_at, as in
	// DeleteIfStale, and leave no property behind. Without them every concurrent caller reads the
	// old time and is granted. MERGE under the uniqueness constraint makes the first claim of a
	// job exclusive as well; without the constraint each concurrent first caller creates a node.
	// head(collect()) is null when no cursor is stored, and keeps the single row of count(o).
	const q = `
MERGE (o:OpsState {key: $key})
SET o.claim_lock = true
REMOVE o.claim_lock
WITH o
WHERE o.last_run_at IS NULL OR o.last_run_at <= $notBefore
SET o.last_run_at = $now
RETURN count(o) AS claimed, head(collect(o.cursor)) AS cursor`
	// The driver refuses a time in the Local zone, which is what a wall clock returns.
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q, map[string]any{
		"key": job, "now": now.UTC(), "notBefore": now.Add(-window).UTC(),
	}, neo4jdriver.EagerResultTransformer)
	if err != nil {
		return false, "", fmt.Errorf("claim run %q: %w", job, err)
	}
	// count(o) always returns one row, so none is a malformed result.
	if len(res.Records) == 0 {
		return false, "", fmt.Errorf("claim run %q: no result row", job)
	}
	n, err := recordValue[int64](res.Records[0], "claimed")
	if err != nil {
		return false, "", fmt.Errorf("claim run %q: %w", job, err)
	}
	if n == 0 {
		return false, "", nil
	}
	raw, _ := res.Records[0].Get("cursor")
	if raw == nil {
		return true, "", nil
	}
	c, ok := raw.(string)
	if !ok {
		return false, "", fmt.Errorf("claim run %q: cursor is %T, want string", job, raw)
	}
	return true, engram.MemoryID(c), nil
}

// SetRunCursor stores cursor on the :OpsState node of job for the next granted run; empty clears
// it. It writes only while the node's last_run_at is still claimedAt, the time the caller's claim
// was granted at, so a holder whose window has passed to another cannot overwrite a newer run's
// cursor. A write that finds a newer run is a no-op, not an error.
func (s *Store) SetRunCursor(ctx context.Context, job string, claimedAt time.Time, cursor engram.MemoryID) error {
	// The SET and REMOVE take the node's write lock before the WHERE reads last_run_at, as in
	// ClaimRun, so a claim committing at the same time cannot be read around. A null cursor
	// removes the property.
	const q = `
MATCH (o:OpsState {key: $key})
SET o.claim_lock = true
REMOVE o.claim_lock
WITH o
WHERE o.last_run_at = $claimedAt
SET o.cursor = CASE $cursor WHEN '' THEN null ELSE $cursor END`
	if _, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q, map[string]any{
		"key": job, "claimedAt": claimedAt.UTC(), "cursor": string(cursor),
	}, neo4jdriver.EagerResultTransformer); err != nil {
		return fmt.Errorf("set run cursor %q: %w", job, err)
	}
	return nil
}

// propagateReinforceCap bounds how many strong-edge neighbors a single reinforce touches,
// so a hub memory cannot turn one recall into an unbounded write fan-out.
const propagateReinforceCap = 20

// PropagateReinforce refreshes the last_accessed of the memory's strong-edge (weight >=
// weightThreshold) 1-hop LINKS neighbors to now — spreading activation from an accessed
// memory, without bumping their access_count. Superseded neighbors are skipped (before the
// cap, so they do not use up slots) so a stale version is not kept alive. The fan-out is
// capped at propagateReinforceCap.
func (s *Store) PropagateReinforce(ctx context.Context, id engram.MemoryID, weightThreshold float64, now time.Time) error {
	const q = `
MATCH (a:Memory {id: $id})-[r:LINKS]-(nb:Memory)
WHERE r.weight >= $thr AND coalesce(nb.superseded, false) = false
WITH nb, r ORDER BY r.weight DESC LIMIT $cap
SET nb.last_accessed = $now`
	if _, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q,
		map[string]any{"id": string(id), "thr": weightThreshold, "cap": propagateReinforceCap, "now": now.UTC()},
		neo4jdriver.EagerResultTransformer); err != nil {
		return fmt.Errorf("propagate reinforce %q: %w", id, err)
	}
	return nil
}

// toFloat64 widens an embedding for storage; Neo4j list/vector properties are float64.
func toFloat64(v engram.Vector) []float64 {
	out := make([]float64, len(v))
	for i, f := range v {
		out[i] = float64(f)
	}
	return out
}

// mapToMemory maps a :Memory node's properties — from a full node's Props or a Cypher map
// projection — back into the domain type, failing if a required property is missing or has
// an unexpected type rather than returning a half-populated memory. The embedding is
// optional: recall paths project it away for performance, so it is populated only when the
// property is present.
func mapToMemory(p map[string]any) (engram.Memory, error) {
	var m engram.Memory
	var err error
	if m.ID, err = strProp[engram.MemoryID](p, "id"); err != nil {
		return engram.Memory{}, err
	}
	if m.Namespace, err = strProp[engram.Namespace](p, "namespace"); err != nil {
		return engram.Memory{}, err
	}
	if m.Type, err = strProp[engram.MemoryType](p, "type"); err != nil {
		return engram.Memory{}, err
	}
	if m.Content, err = strProp[string](p, "content"); err != nil {
		return engram.Memory{}, err
	}
	if m.Source, err = strProp[string](p, "source"); err != nil {
		return engram.Memory{}, err
	}
	if m.Importance, err = prop[float64](p, "importance"); err != nil {
		return engram.Memory{}, err
	}
	if m.Stability, err = prop[float64](p, "stability"); err != nil {
		return engram.Memory{}, err
	}
	if m.Superseded, err = boolProp(p, "superseded"); err != nil {
		return engram.Memory{}, err
	}
	if m.Pinned, err = boolProp(p, "pinned"); err != nil {
		return engram.Memory{}, err
	}
	if m.Forgotten, err = boolProp(p, "forgotten"); err != nil {
		return engram.Memory{}, err
	}
	accessCount, err := prop[int64](p, "access_count")
	if err != nil {
		return engram.Memory{}, err
	}
	m.AccessCount = int(accessCount)
	if m.CreatedAt, err = prop[time.Time](p, "created_at"); err != nil {
		return engram.Memory{}, err
	}
	if m.LastAccessed, err = prop[time.Time](p, "last_accessed"); err != nil {
		return engram.Memory{}, err
	}
	if _, ok := p["embedding"]; ok {
		if m.Embedding, err = vecProp(p, "embedding"); err != nil {
			return engram.Memory{}, err
		}
	}
	return m, nil
}

// prop extracts a property whose stored Go type is exactly T (float64, bool, int64,
// time.Time as the driver returns them).
func prop[T any](p map[string]any, key string) (T, error) {
	var zero T
	v, ok := p[key]
	if !ok {
		return zero, fmt.Errorf("missing property %q", key)
	}
	t, ok := v.(T)
	if !ok {
		return zero, fmt.Errorf("property %q: want %T, got %T", key, zero, v)
	}
	return t, nil
}

// boolProp reads an optional boolean property: absent (a pre-migration row) reads as false
// and a bool reads through, but a present non-bool value is a corruption we surface rather
// than silently treat as false (which could unpin a memory and get it pruned).
func boolProp(p map[string]any, key string) (bool, error) {
	v, ok := p[key]
	if !ok || v == nil { // a map projection returns an absent property as an explicit nil
		return false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("property %q: want bool, got %T", key, v)
	}
	return b, nil
}

// strProp extracts a string property and converts it to a string-kind type T
// (engram.MemoryID, Namespace, MemoryType, or plain string).
func strProp[T ~string](p map[string]any, key string) (T, error) {
	var zero T
	v, ok := p[key]
	if !ok {
		return zero, fmt.Errorf("missing property %q", key)
	}
	s, ok := v.(string)
	if !ok {
		return zero, fmt.Errorf("property %q: want string, got %T", key, v)
	}
	return T(s), nil
}

// vecProp narrows a stored embedding list back to engram.Vector.
func vecProp(p map[string]any, key string) (engram.Vector, error) {
	v, ok := p[key]
	if !ok {
		return nil, fmt.Errorf("missing property %q", key)
	}
	switch xs := v.(type) {
	case []any:
		out := make(engram.Vector, len(xs))
		for i, e := range xs {
			f, ok := e.(float64)
			if !ok {
				return nil, fmt.Errorf("property %q[%d]: want float64, got %T", key, i, e)
			}
			out[i] = float32(f)
		}
		return out, nil
	case []float64:
		out := make(engram.Vector, len(xs))
		for i, f := range xs {
			out[i] = float32(f)
		}
		return out, nil
	case []float32:
		out := make(engram.Vector, len(xs))
		copy(out, xs)
		return out, nil
	default:
		return nil, fmt.Errorf("property %q: want list, got %T", key, v)
	}
}

// recordValue extracts a query-result column of exact type T, failing if the column is
// missing or of an unexpected type — so a malformed result surfaces as an error rather
// than a zero value that could be mistaken for "not found".
func recordValue[T any](rec *neo4jdriver.Record, key string) (T, error) {
	var zero T
	v, ok := rec.Get(key)
	if !ok {
		return zero, fmt.Errorf("result missing %q", key)
	}
	t, ok := v.(T)
	if !ok {
		return zero, fmt.Errorf("result %q: want %T, got %T", key, zero, v)
	}
	return t, nil
}

// Counts returns per-(namespace, type) memory counts plus the link-edge and entity-bridge
// pairs with an endpoint in ns; an empty ns means every namespace. All three queries run
// with readers routing, so the server rejects any write on this path.
func (s *Store) Counts(ctx context.Context, ns engram.Namespace) (engram.StoreCounts, error) {
	const groupsQ = `
MATCH (m:Memory) WHERE $ns = '' OR m.namespace = $ns
RETURN m.namespace AS namespace, m.type AS type, count(m) AS total,
  sum(CASE WHEN coalesce(m.superseded,false) OR coalesce(m.forgotten,false) THEN 0 ELSE 1 END) AS live,
  sum(CASE WHEN coalesce(m.superseded,false) THEN 1 ELSE 0 END) AS superseded,
  sum(CASE WHEN coalesce(m.forgotten,false) THEN 1 ELSE 0 END) AS forgotten,
  sum(CASE WHEN coalesce(m.pinned,false) THEN 1 ELSE 0 END) AS pinned
ORDER BY namespace, type`
	// Distinct undirected pairs: a->b and b->a can both exist.
	const edgesQ = `
MATCH (a:Memory)-[:LINKS]-(b:Memory)
WHERE a.id < b.id AND ($ns = '' OR a.namespace = $ns OR b.namespace = $ns)
RETURN count(DISTINCT [a.id, b.id]) AS n`
	// shortcut: quadratic in a hub entity's mentions. If stats get slow, the fallback is a
	// per-entity sum(n*(n-1)/2), but that overcounts pairs sharing 2+ entities and breaks
	// parity with MemStore.
	const bridgesQ = `
MATCH (a:Memory)
CALL (a) {
  MATCH (a)-[:MENTIONS]->(:Entity)<-[:MENTIONS]-(b:Memory)
  WHERE a.id < b.id AND ($ns = '' OR a.namespace = $ns OR b.namespace = $ns)
  RETURN count(DISTINCT b) AS c
}
RETURN sum(c) AS n`
	params := map[string]any{"ns": string(ns)}

	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, groupsQ, params,
		neo4jdriver.EagerResultTransformer, neo4jdriver.ExecuteQueryWithReadersRouting())
	if err != nil {
		return engram.StoreCounts{}, fmt.Errorf("count memory groups: %w", err)
	}
	var out engram.StoreCounts
	for _, rec := range res.Records {
		g, err := mapCountGroup(rec)
		if err != nil {
			return engram.StoreCounts{}, fmt.Errorf("count memory groups: %w", err)
		}
		out.Groups = append(out.Groups, g)
	}
	if out.LinkEdges, err = s.countN(ctx, "count link edges", edgesQ, params); err != nil {
		return engram.StoreCounts{}, err
	}
	if out.EntityBridges, err = s.countN(ctx, "count entity bridges", bridgesQ, params); err != nil {
		return engram.StoreCounts{}, err
	}
	return out, nil
}

// countN runs a read-only query returning one integer column n.
func (s *Store) countN(ctx context.Context, op, q string, params map[string]any) (int, error) {
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q, params,
		neo4jdriver.EagerResultTransformer, neo4jdriver.ExecuteQueryWithReadersRouting())
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	if len(res.Records) != 1 {
		return 0, fmt.Errorf("%s: got %d records, want 1", op, len(res.Records))
	}
	n, err := recordValue[int64](res.Records[0], "n")
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return int(n), nil
}

func mapCountGroup(rec *neo4jdriver.Record) (engram.CountGroup, error) {
	var g engram.CountGroup
	ns, err := recordValue[string](rec, "namespace")
	if err != nil {
		return g, err
	}
	typ, err := recordValue[string](rec, "type")
	if err != nil {
		return g, err
	}
	g.Namespace, g.Type = engram.Namespace(ns), engram.MemoryType(typ)
	for key, dst := range map[string]*int{"total": &g.Total, "live": &g.Live,
		"superseded": &g.Superseded, "forgotten": &g.Forgotten, "pinned": &g.Pinned} {
		n, err := recordValue[int64](rec, key)
		if err != nil {
			return g, err
		}
		*dst = int(n)
	}
	return g, nil
}

// LiveMemories returns up to limit memories in ns (all namespaces when empty) that are
// neither superseded nor forgotten, ordered by id ascending, without Embedding, Content or
// Source. It is read-only.
func (s *Store) LiveMemories(ctx context.Context, ns engram.Namespace, limit int) ([]engram.Memory, error) {
	// content and source are projected as '' on purpose: mapToMemory keeps requiring them
	// everywhere else, and stats never needs the text.
	const q = `
MATCH (m:Memory)
WHERE ($ns = '' OR m.namespace = $ns)
  AND coalesce(m.superseded,false) = false AND coalesce(m.forgotten,false) = false
RETURN m {.id, .namespace, .type, .importance, .stability, .superseded, .pinned, .forgotten,
          .access_count, .created_at, .last_accessed, content: '', source: ''} AS m
ORDER BY m.id LIMIT $limit`
	res, err := neo4jdriver.ExecuteQuery(ctx, s.driver, q,
		map[string]any{"ns": string(ns), "limit": limit},
		neo4jdriver.EagerResultTransformer, neo4jdriver.ExecuteQueryWithReadersRouting())
	if err != nil {
		return nil, fmt.Errorf("live memories: %w", err)
	}
	out := make([]engram.Memory, 0, len(res.Records))
	for _, rec := range res.Records {
		p, err := recordValue[map[string]any](rec, "m")
		if err != nil {
			return nil, fmt.Errorf("live memories: %w", err)
		}
		m, err := mapToMemory(p)
		if err != nil {
			return nil, fmt.Errorf("live memories: %w", err)
		}
		out = append(out, m)
	}
	return out, nil
}

// entityNotFound reports whether err is Neo4j's EntityNotFound: another transaction deleted a
// node after this statement matched it and before the statement wrote to it. The driver does
// not retry it, because it is a client error.
func entityNotFound(err error) bool {
	var ne *neo4jdriver.Neo4jError
	return errors.As(err, &ne) && ne.Code == "Neo.ClientError.Statement.EntityNotFound"
}
