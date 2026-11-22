package locomo

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"time"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval"
	"github.com/Fraancuus/engram/mcp"
	"github.com/Fraancuus/engram/mock"
	"github.com/Fraancuus/engram/sweep"
)

// K is the result count per question: the synthetic run's default, fixed so it is not a knob.
const K = 5

const day = 24 * time.Hour

// Age bucket edges, the whole days just above recall's two horizons for an unaccessed
// episodic turn: 3 × ln 20 = 8.99 days under type-aware, 21 × ln 20 = 62.9 under uniform.
const (
	ageEdge1 = 9 * day
	ageEdge2 = 63 * day
)

// within82 is 21 × ln 50 = 82.15 days: past it, uniform's sweep deletes an unaccessed turn.
var within82 = time.Duration(21 * math.Log(50) * float64(day))

// arms are the three decay models, in report order. They differ only in the decay model.
var arms = []struct {
	name  string
	decay engram.DecayModel
}{
	{engram.DecayNone, engram.NullDecay{}},
	{engram.DecayUniform, engram.UniformDecay{}},
	{engram.DecayTypeAware, engram.TypeAwareDecay{}},
}

// Results is every arm's result on every conversation of one run.
type Results struct {
	Header        Header // data sha256, model, dim, from the cache
	CacheSHA256   string
	Stats         Stats
	Conversations []ConvInfo              // file order
	Arms          map[string][]ConvResult // arm name -> one result per conversation, file order
}

// ConvInfo is what the per-conversation table prints beside the arms.
type ConvInfo struct {
	ID                        string
	Turns, Within30, Within82 int // Within82: at most 21 × ln 50 = 82.15 days before the last sweep
}

// ConvResult is one arm's result on one conversation.
type ConvResult struct {
	Precision, Recall, NDCG, MRR  float64    // means over the scored questions
	Written, Merged, Present      int        // own memories created, turns merged at write, store size after the last sweep
	EvidenceTurns, EvidenceMerged int        // distinct evidence turns, and those merged
	AgeHit, AgeWeight             [3]float64 // by age bucket: summed 1/n weights of the pairs in the top 5, and of all pairs
	AgePairs                      [3]int     // by age bucket: the raw number of pairs
}

// arm is one decay model's live pipeline over one conversation.
type arm struct {
	decay  engram.DecayModel
	store  *mock.MemStore
	tools  *mcp.Tools
	clock  *eval.Clock
	own    map[string]string // turn id -> store id of the turn's own memory
	merged map[string]string // turn id -> store id the turn was merged into
}

// newArm builds one arm. byText maps each text of the conversation to its vector, built by Run
// from the cache.
func newArm(decay engram.DecayModel, byText map[string]engram.Vector) *arm {
	emb := mock.NewLookupEmbedder()
	for text, v := range byText { // registration order does not matter: a map lookup
		emb.Register(text, v)
	}
	store := mock.NewMemStore()
	clock := &eval.Clock{}
	// No log line of the pipeline can print benchmark text. Every content and question string is
	// registered in the lookup embedder before the replay, Remember and Recall get the same
	// strings unmodified, and rerank is off, so the embedder's "text not registered" error,
	// which quotes its input, cannot be reached.
	tools := mcp.NewTools(emb, mock.CosineReranker{Embedder: emb}, decay, store, clock,
		mcp.WithIDGenerator(sequentialIDs()), mcp.WithoutRerank())
	return &arm{decay: decay, store: store, tools: tools, clock: clock,
		own: map[string]string{}, merged: map[string]string{}}
}

// sequentialIDs yields m000001, m000002 and so on, as the eval's arms do.
func sequentialIDs() func() (engram.MemoryID, error) {
	n := 0
	return func() (engram.MemoryID, error) {
		n++
		return engram.MemoryID(fmt.Sprintf("m%06d", n)), nil
	}
}

// write stores one turn through Remember and records whether it got its own memory or merged.
func (a *arm) write(ctx context.Context, ns string, t Turn) error {
	out, err := a.tools.Remember(ctx, mcp.RememberInput{Content: t.Content, Type: string(engram.Episodic), Namespace: ns})
	if err != nil {
		return fmt.Errorf("turn %s: %w", t.ID, err)
	}
	if out.Deduped {
		a.merged[t.ID] = out.MemoryID
	} else {
		a.own[t.ID] = out.MemoryID
	}
	return nil
}

// sweepAt runs one sweep pass at now, built as the eval builds it (eval/arm.go:215-217).
func (a *arm) sweepAt(ctx context.Context, now time.Time) error {
	a.clock.Set(now)
	sw := sweep.New(a.store, a.decay, a.clock, time.Hour, eval.SweepGrace, eval.SweepHardFloor,
		max(a.store.Len(), 1), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := sw.SweepOnce(ctx, now); err != nil {
		return fmt.Errorf("sweep at %s: %w", now.Format(time.RFC3339), err)
	}
	return nil
}

// midnight is the UTC start of t's day.
func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// lastSweep is the end of the latest session's day, when the replay's last sweep runs.
func lastSweep(conv Conversation) time.Time {
	return midnight(conv.Sessions[len(conv.Sessions)-1].At).Add(day)
}

// replay runs one conversation under one decay model. It returns the arm after the last sweep
// and, for each scored question in file order, the ids recall returned in rank order. Run
// scores from it; the tests use it to inspect an arm's store and the returned ids.
func replay(ctx context.Context, conv Conversation, decay engram.DecayModel, byText map[string]engram.Vector) (*arm, [][]string, error) {
	a := newArm(decay, byText)
	first, end := midnight(conv.Sessions[0].At), lastSweep(conv)
	var ids [][]string
	next := 0 // the first session not yet written
	for start := first; start.Before(end); start = start.Add(day) {
		dayEnd := start.Add(day) // the end of day d is the start of day d+1: the clock never goes back
		for ; next < len(conv.Sessions) && conv.Sessions[next].At.Before(dayEnd); next++ {
			s := conv.Sessions[next]
			a.clock.Set(s.At)
			for _, t := range s.Turns {
				if err := a.write(ctx, conv.ID, t); err != nil {
					return nil, nil, err
				}
			}
		}
		if dayEnd.Equal(end) { // the last day: questions after its sessions, before its sweep
			k := K
			for i, q := range conv.Questions {
				out, err := a.tools.Recall(ctx, mcp.RecallInput{Query: q.Text, Namespaces: []string{conv.ID}, K: &k})
				if err != nil {
					return nil, nil, fmt.Errorf("scored question %d: %w", i, err)
				}
				ret := make([]string, len(out.Results))
				for j, h := range out.Results {
					ret[j] = h.ID
				}
				ids = append(ids, ret)
			}
		}
		if err := a.sweepAt(ctx, dayEnd); err != nil {
			return nil, nil, err
		}
	}
	return a, ids, nil
}

// relevant is q's relevant set in a: per distinct evidence turn, its own store id, or
// merged:<dia_id> when it was merged at write, which no recall can return.
func relevant(a *arm, q Question) map[string]bool {
	rel := make(map[string]bool, len(q.Evidence))
	for _, e := range q.Evidence {
		rel[relID(a, e)] = true
	}
	return rel
}

// relID is the id an evidence turn counts as in a's relevant sets. A pruned turn keeps its
// store id, which recall simply never returns.
func relID(a *arm, turn string) string {
	if id, ok := a.own[turn]; ok {
		return id
	}
	return "merged:" + turn
}

// bucket is the age bucket of evidence aged age when asked: age<=9d, 9d<age<=63d, age>63d.
func bucket(age time.Duration) int {
	switch {
	case age <= ageEdge1:
		return 0
	case age <= ageEdge2:
		return 1
	}
	return 2
}

// score scores one replayed arm over its conversation's scored questions.
func score(conv Conversation, a *arm, ids [][]string) ConvResult {
	latest := conv.Sessions[len(conv.Sessions)-1].At
	at := map[string]time.Time{} // turn id -> its session's time
	for _, s := range conv.Sessions {
		for _, t := range s.Turns {
			at[t.ID] = s.At
		}
	}
	res := ConvResult{Written: len(a.own), Merged: len(a.merged), Present: a.store.Len()}
	var prec, rec, ndcg, mrr []float64
	evidence := map[string]bool{}
	for i, q := range conv.Questions {
		ret, rel := ids[i], relevant(a, q)
		prec = append(prec, eval.PrecisionAt(ret, rel, K))
		rec = append(rec, eval.RecallAt(ret, rel, K))
		ndcg = append(ndcg, eval.NDCGAt(ret, rel, K))
		mrr = append(mrr, eval.ReciprocalRank(ret, rel, K))
		top := map[string]bool{}
		for _, id := range ret[:min(K, len(ret))] {
			top[id] = true
		}
		w := 1 / float64(len(q.Evidence))
		for _, e := range q.Evidence {
			b := bucket(latest.Sub(at[e]))
			res.AgePairs[b]++
			res.AgeWeight[b] += w
			if top[relID(a, e)] {
				res.AgeHit[b] += w
			}
			if !evidence[e] {
				evidence[e] = true
				if _, ok := a.merged[e]; ok {
					res.EvidenceMerged++
				}
			}
		}
	}
	res.EvidenceTurns = len(evidence)
	res.Precision, res.Recall = eval.Aggregate(prec).Mean, eval.Aggregate(rec).Mean
	res.NDCG, res.MRR = eval.Aggregate(ndcg).Mean, eval.Aggregate(mrr).Mean
	return res
}

// info counts a conversation's turns, and those whose session is at most 30 and at most
// 82.15 days before its last sweep.
func info(conv Conversation) ConvInfo {
	ci := ConvInfo{ID: conv.ID}
	end := lastSweep(conv)
	for _, s := range conv.Sessions {
		n := len(s.Turns)
		ci.Turns += n
		if end.Sub(s.At) <= 30*day {
			ci.Within30 += n
		}
		if end.Sub(s.At) <= within82 {
			ci.Within82 += n
		}
	}
	return ci
}

// vectors maps every text of conv to its vector in c. A missing vector names the turn's
// dia_id or the question's index, never the text.
func vectors(conv Conversation, c *Cache) (map[string]engram.Vector, error) {
	const hint = "run go run ./cmd/eval-locomo -embed"
	m := map[string]engram.Vector{}
	for _, s := range conv.Sessions {
		for _, t := range s.Turns {
			v, ok := c.Vectors[key(t.Content)]
			if !ok {
				return nil, fmt.Errorf("conversation %s: no vector for turn %s; %s", conv.ID, t.ID, hint)
			}
			m[t.Content] = v
		}
	}
	for i, q := range conv.Questions {
		v, ok := c.Vectors[key(q.Text)]
		if !ok {
			return nil, fmt.Errorf("conversation %s: no vector for scored question %d; %s", conv.ID, i, hint)
		}
		m[q.Text] = v
	}
	return m, nil
}

// Run replays every conversation under each arm on the cache's vectors and scores the questions.
func Run(ctx context.Context, convs []Conversation, st Stats, c *Cache) (*Results, error) {
	byText := make([]map[string]engram.Vector, len(convs))
	for i, conv := range convs { // every vector is checked before any replay starts
		if len(conv.Sessions) == 0 {
			return nil, fmt.Errorf("conversation %s has no session", conv.ID)
		}
		m, err := vectors(conv, c)
		if err != nil {
			return nil, err
		}
		byText[i] = m
	}
	r := &Results{Header: c.Header, CacheSHA256: c.SHA256, Stats: st, Arms: map[string][]ConvResult{}}
	for _, conv := range convs {
		r.Conversations = append(r.Conversations, info(conv))
	}
	for _, am := range arms {
		for i, conv := range convs {
			a, ids, err := replay(ctx, conv, am.decay, byText[i])
			if err != nil {
				return nil, fmt.Errorf("conversation %s, arm %s: %w", conv.ID, am.name, err)
			}
			r.Arms[am.name] = append(r.Arms[am.name], score(conv, a, ids))
		}
	}
	return r, nil
}
