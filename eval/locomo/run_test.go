package locomo

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"math"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval"
	"github.com/Fraancuus/engram/mock"
)

// TestExportedMetricsKnownValues checks the eval-harness known values through the wrappers
// eval/export.go adds, so both tables score with one definition of each metric.
func TestExportedMetricsKnownValues(t *testing.T) {
	t.Parallel()
	ret := []string{"a", "x", "b", "y", "z"}
	rel := map[string]bool{"a": true, "b": true, "c": true}
	if got := eval.PrecisionAt(ret, rel, 5); math.Abs(got-0.4) > 1e-9 {
		t.Errorf("PrecisionAt = %v, want 0.4", got)
	}
	if got := eval.RecallAt(ret, rel, 5); math.Abs(got-0.6667) > 1e-4 {
		t.Errorf("RecallAt = %v, want 0.6667", got)
	}
	if got := eval.ReciprocalRank(ret, rel, 5); got != 1 {
		t.Errorf("ReciprocalRank = %v, want 1", got)
	}
	want := (1 + 1/math.Log2(4)) / (1 + 1/math.Log2(3) + 1/math.Log2(4))
	if got := eval.NDCGAt(ret, rel, 5); math.Abs(got-want) > 1e-9 {
		t.Errorf("NDCGAt = %v, want %v", got, want)
	}
	if s := eval.Aggregate([]float64{1, 2, 3}); s.Mean != 2 || math.Abs(s.Std-1) > 1e-9 {
		t.Errorf("Aggregate([1 2 3]) = %+v, want mean 2, std 1", s)
	}
	if eval.SweepGrace != 720*time.Hour || eval.SweepHardFloor != 0.02 {
		t.Errorf("SweepGrace %v, SweepHardFloor %v, want 720h0m0s and 0.02", eval.SweepGrace, eval.SweepHardFloor)
	}
}

// unit is the unit vector (c, sign·√(1−c²), 0): its raw cosine to (1, 0, 0) is c.
func unit(c, sign float64) engram.Vector {
	return engram.Vector{float32(c), float32(sign * math.Sqrt(1-c*c)), 0}
}

// tr is a turn whose content is "turn <id>".
func tr(id string) Turn { return Turn{ID: id, Content: "turn " + id} }

// question is a scored question of category 1.
func question(text string, evidence ...string) Question {
	return Question{Text: text, Category: 1, Evidence: evidence}
}

// apart fails the test unless every pair of distinct turn contents of conv has raw cosine
// below 0.85, the auto-link point, except the pairs "id|id" a test sets on purpose.
func apart(t *testing.T, conv Conversation, byText map[string]engram.Vector, onPurpose ...string) {
	t.Helper()
	var turns []Turn
	for _, s := range conv.Sessions {
		turns = append(turns, s.Turns...)
	}
	for i, a := range turns {
		for _, b := range turns[i+1:] {
			if a.Content == b.Content || slices.Contains(onPurpose, a.ID+"|"+b.ID) {
				continue
			}
			if c := mock.Cosine(byText[a.Content], byText[b.Content]); c >= 0.85 {
				t.Fatalf("turns %s and %s: raw cosine %.4f, want below 0.85", a.ID, b.ID, c)
			}
		}
	}
}

// cacheOf keys byText by sha256, as -embed would.
func cacheOf(byText map[string]engram.Vector) *Cache {
	c := &Cache{Header: Header{DataSHA256: "test-data", Model: Model, Dim: 3}, SHA256: "test-cache",
		Vectors: map[string]engram.Vector{}}
	for text, v := range byText {
		c.Vectors[key(text)] = v
	}
	return c
}

// fixtureVectors gives each text of tiny.json a 3-dim unit vector on a golden-angle spiral, in
// sorted text order. apart checks that distinct turns stay below raw cosine 0.85; the two
// turns of conv-a that share a content share a vector on purpose.
func fixtureVectors(t *testing.T, convs []Conversation) map[string]engram.Vector {
	t.Helper()
	texts := Texts(convs)
	m := make(map[string]engram.Vector, len(texts))
	for i, text := range texts {
		z := 1 - (2*float64(i)+1)/float64(len(texts))
		r, phi := math.Sqrt(1-z*z), float64(i)*math.Pi*(3-math.Sqrt(5))
		m[text] = engram.Vector{float32(r * math.Cos(phi)), float32(r * math.Sin(phi)), float32(z)}
	}
	for _, c := range convs {
		apart(t, c, m)
	}
	return m
}

// replayed is one arm's replay of a test conversation.
type replayed struct {
	a   *arm
	ids [][]string
}

// replayArms replays conv under each of the three arms.
func replayArms(t *testing.T, conv Conversation, byText map[string]engram.Vector) map[string]replayed {
	t.Helper()
	out := map[string]replayed{}
	for _, am := range arms {
		a, ids, err := replay(context.Background(), conv, am.decay, byText)
		if err != nil {
			t.Fatalf("arm %s: %v", am.name, err)
		}
		if len(ids) != len(conv.Questions) {
			t.Fatalf("arm %s: %d id lists, want one per question (%d)", am.name, len(ids), len(conv.Questions))
		}
		out[am.name] = replayed{a, ids}
	}
	return out
}

// runOne runs Run over one conversation and returns each arm's result on it.
func runOne(t *testing.T, conv Conversation, byText map[string]engram.Vector) map[string]ConvResult {
	t.Helper()
	r, err := Run(context.Background(), []Conversation{conv}, Stats{}, cacheOf(byText))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]ConvResult{}
	for _, am := range arms {
		if len(r.Arms[am.name]) != 1 {
			t.Fatalf("arm %s: %d results, want 1", am.name, len(r.Arms[am.name]))
		}
		out[am.name] = r.Arms[am.name][0]
	}
	return out
}

func first(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

func TestRunRefusesMissingVector(t *testing.T) {
	t.Parallel()
	convs, st := loadFixture(t)
	for _, tc := range []struct {
		name, text string
		parts      []string
	}{
		{"question", "Where did Ben fly the kite?", []string{"conv-b", "scored question 1", "go run ./cmd/eval-locomo -embed"}},
		{"turn", `Ben said, "I bought new boots yesterday."`, []string{"conv-a", "turn D2:2", "go run ./cmd/eval-locomo -embed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := cacheOf(fixtureVectors(t, convs))
			delete(c.Vectors, key(tc.text))
			r, err := Run(context.Background(), convs, st, c)
			if err == nil || r != nil {
				t.Fatalf("Run = (%v, %v), want no results and an error", r, err)
			}
			for _, part := range tc.parts {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not name %q", err, part)
				}
			}
			for _, s := range fixtureStrings {
				if strings.Contains(err.Error(), s) {
					t.Errorf("error %q quotes fixture text %q", err, s)
				}
			}
		})
	}
}

func TestRunRefusesConversationWithoutSession(t *testing.T) {
	t.Parallel()
	convs, st := loadFixture(t)
	vecs := fixtureVectors(t, convs)
	convs = append(convs, Conversation{ID: "conv-empty"})
	r, err := Run(context.Background(), convs, st, cacheOf(vecs))
	if err == nil || r != nil || !strings.Contains(err.Error(), "conv-empty") {
		t.Fatalf("Run = (%v, %v), want no results and an error naming conv-empty", r, err)
	}
}

func TestRunWriteBranches(t *testing.T) {
	t.Parallel()
	at := time.Date(2023, 1, 1, 0, 29, 0, 0, time.UTC)
	// Raw cosines to A = (1, 0, 0): B 0.9001, index score (1 + 0.9001)/2 = 0.95005 >= 0.95, a
	// merge; C 0.8999, index score 0.94995 < 0.95, a memory of its own. B and C sit on either
	// side of the x axis: cos(B, C) = 0.9001×0.8999 − 0.4357×0.4361 = 0.6200.
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D1:2": unit(0.9001, 1), "turn D1:3": unit(0.8999, -1),
	}
	conv := Conversation{
		ID:       "conv-a",
		Sessions: []Session{{N: 1, At: at, Turns: []Turn{tr("D1:1"), tr("D1:2"), tr("D1:3")}}},
		// Each question's text is a turn's content, so it embeds to that turn's vector.
		Questions: []Question{question("turn D1:1", "D1:1"), question("turn D1:3", "D1:3"), question("turn D1:2", "D1:2")},
	}
	apart(t, conv, byText, "D1:1|D1:2", "D1:1|D1:3")
	for name, rp := range replayArms(t, conv, byText) {
		checkWriteBranches(t, name, rp, at)
	}
}

// checkWriteBranches checks one arm's replay of TestRunWriteBranches' conversation: which
// turns got a memory of their own, what those memories hold, and what the questions return.
func checkWriteBranches(t *testing.T, name string, rp replayed, at time.Time) {
	t.Helper()
	a := rp.a
	if len(a.own) != 2 || a.own["D1:1"] == "" || a.own["D1:3"] == "" || a.merged["D1:2"] != a.own["D1:1"] {
		t.Fatalf("%s: own %v, merged %v; want D1:1 and D1:3 own, D1:2 merged into D1:1", name, a.own, a.merged)
	}
	checkOwnMemories(t, name, a, at)
	if m, _ := a.store.Snapshot(engram.MemoryID(a.own["D1:1"])); m.Content != "turn D1:1" {
		t.Errorf("%s: merge target content = %q, want it unchanged", name, m.Content)
	}
	if first(rp.ids[0]) != a.own["D1:1"] || first(rp.ids[1]) != a.own["D1:3"] || first(rp.ids[2]) != a.own["D1:1"] {
		t.Errorf("%s: first results %v, want D1:1's, D1:3's, then D1:1's memory for the merged text", name, rp.ids)
	}
}

// checkOwnMemories checks each memory a turn got of its own: created and last accessed at at,
// episodic in conv-a, and not holding the merged turn's content.
func checkOwnMemories(t *testing.T, name string, a *arm, at time.Time) {
	t.Helper()
	for _, id := range a.own {
		m, ok := a.store.Snapshot(engram.MemoryID(id))
		if !ok {
			t.Fatalf("%s: memory %s missing", name, id)
		}
		if !m.CreatedAt.Equal(at) || !m.LastAccessed.Equal(at) || m.Type != engram.Episodic || m.Namespace != "conv-a" {
			t.Errorf("%s: memory %s created %v, accessed %v, type %s, namespace %s; want %v, %v, episodic, conv-a",
				name, id, m.CreatedAt, m.LastAccessed, m.Type, m.Namespace, at, at)
		}
		if m.Content == "turn D1:2" {
			t.Errorf("%s: memory %s holds the merged turn's content", name, id)
		}
	}
}

func TestSweepGraceBoundary(t *testing.T) {
	t.Parallel()
	at := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	// Two turns on one day, so one sweep must delete both: a batch of 1 would leave one.
	byText := map[string]engram.Vector{"turn D1:1": {1, 0, 0}, "turn D1:2": {0, 1, 0}}
	// After 30 days and 1 s idle, type-aware R = e^(-30/3) = 0.000045 < 0.02 and uniform
	// R = e^(-30/21) = 0.24 >= 0.02; at exactly 30 days no row is a candidate.
	want := map[string]int{engram.DecayNone: 2, engram.DecayUniform: 2, engram.DecayTypeAware: 0}
	ctx := context.Background()
	for _, am := range arms {
		a := newArm(am.decay, byText)
		a.clock.Set(at)
		for _, id := range []string{"D1:1", "D1:2"} {
			if err := a.write(ctx, "conv-a", tr(id)); err != nil {
				t.Fatal(err)
			}
		}
		if err := a.sweepAt(ctx, at.Add(30*day)); err != nil {
			t.Fatal(err)
		}
		if n := a.store.Len(); n != 2 {
			t.Errorf("%s: %d memories after the sweep at exactly 30 days idle, want 2", am.name, n)
		}
		if err := a.sweepAt(ctx, at.Add(30*day+time.Second)); err != nil {
			t.Fatal(err)
		}
		if n := a.store.Len(); n != want[am.name] {
			t.Errorf("%s: %d memories after the sweep at 30 days and 1 s idle, want %d", am.name, n, want[am.name])
		}
	}
}

func TestRunSweepsOnGapDays(t *testing.T) {
	t.Parallel()
	a0 := time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC) // day 0
	// B is at raw cosine 0.95 to A: index score 0.975, a merge whenever A is still stored.
	byText := map[string]engram.Vector{"turn D1:1": {1, 0, 0}, "turn D2:1": unit(0.95, 1)}
	// Type-aware deletes A at the first sweep more than 30 days after 10:00 on day 0: the end
	// of day 30, 2023-02-01T00:00:00Z. The end of day 29 is 29 days 14 hours after A.
	for _, tc := range []struct {
		name  string
		b     time.Time
		owned map[string]bool // arm -> B gets its own memory
	}{
		{"day 40", time.Date(2023, 2, 10, 10, 0, 0, 0, time.UTC),
			map[string]bool{engram.DecayNone: false, engram.DecayUniform: false, engram.DecayTypeAware: true}},
		{"23:59:59 on day 30, before that day's sweep", time.Date(2023, 1, 31, 23, 59, 59, 0, time.UTC),
			map[string]bool{engram.DecayNone: false, engram.DecayUniform: false, engram.DecayTypeAware: false}},
		{"00:00:00 on day 31, the instant of day 30's sweep", time.Date(2023, 2, 1, 0, 0, 0, 0, time.UTC),
			map[string]bool{engram.DecayNone: false, engram.DecayUniform: false, engram.DecayTypeAware: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			conv := Conversation{
				ID:        "conv-a",
				Sessions:  []Session{{N: 1, At: a0, Turns: []Turn{tr("D1:1")}}, {N: 2, At: tc.b, Turns: []Turn{tr("D2:1")}}},
				Questions: []Question{question("turn D2:1", "D2:1")},
			}
			apart(t, conv, byText, "D1:1|D2:1")
			lastSweep := time.Date(tc.b.Year(), tc.b.Month(), tc.b.Day()+1, 0, 0, 0, 0, time.UTC)
			for name, rp := range replayArms(t, conv, byText) {
				a := rp.a
				if tc.owned[name] {
					if a.own["D2:1"] == "" || first(rp.ids[0]) != a.own["D2:1"] {
						t.Errorf("%s: own %v, merged %v, first result %q; want D2:1 its own memory, returned first",
							name, a.own, a.merged, first(rp.ids[0]))
					}
					if m, ok := a.store.Snapshot(engram.MemoryID(a.own["D2:1"])); !ok || !m.CreatedAt.Equal(tc.b) {
						t.Errorf("%s: D2:1 created %v, want %v", name, m.CreatedAt, tc.b)
					}
				} else if a.merged["D2:1"] == "" || a.merged["D2:1"] != a.own["D1:1"] {
					t.Errorf("%s: own %v, merged %v; want D2:1 merged into D1:1", name, a.own, a.merged)
				}
				if got := a.clock.Now(); !got.Equal(lastSweep) {
					t.Errorf("%s: clock after the replay %v, want the end of the last day %v", name, got, lastSweep)
				}
			}
		})
	}
}

func TestRunSoftThresholdBoundary(t *testing.T) {
	t.Parallel()
	// Type-aware hides an unaccessed episodic turn once R = e^(-dt/3 days) < 0.05: A is 9 days
	// old at the questions (R = e^-3 = 0.0498), B 8 days 23 h 31 min (R = 0.0501).
	aAt := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	bAt := time.Date(2023, 1, 1, 0, 29, 0, 0, time.UTC)
	last := time.Date(2023, 1, 10, 0, 0, 0, 0, time.UTC)
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D2:1": {0, 1, 0}, "turn D3:1": {0, 0, 1},
		"question A": {1, 0, 0}, "question B": {0, 1, 0},
	}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{
			{N: 1, At: aAt, Turns: []Turn{tr("D1:1")}},
			{N: 2, At: bAt, Turns: []Turn{tr("D2:1")}},
			{N: 3, At: last, Turns: []Turn{tr("D3:1")}},
		},
		Questions: []Question{question("question A", "D1:1"), question("question B", "D2:1")},
	}
	apart(t, conv, byText)
	rps := replayArms(t, conv, byText)
	ta := rps[engram.DecayTypeAware]
	aID, bID := ta.a.own["D1:1"], ta.a.own["D2:1"]
	if slices.Contains(ta.ids[0], aID) || slices.Contains(ta.ids[1], aID) {
		t.Errorf("type-aware returned A, 9 days old: %v", ta.ids)
	}
	if !slices.Contains(ta.ids[1], bID) {
		t.Errorf("type-aware did not return B, 8 days 23 h 31 min old, for its question: %v", ta.ids[1])
	}
	if _, ok := ta.a.store.Snapshot(engram.MemoryID(aID)); !ok {
		t.Error("type-aware: A is no longer in the store; the soft threshold must hide it, not delete it")
	}
	none := rps[engram.DecayNone]
	if !slices.Contains(none.ids[0], none.a.own["D1:1"]) || !slices.Contains(none.ids[1], none.a.own["D2:1"]) {
		t.Errorf("none: results %v, want A and B returned for their questions", none.ids)
	}
}

func TestRunQuestionsAfterLastSession(t *testing.T) {
	t.Parallel()
	// Unit vectors with every turn pair below raw cosine 0.85 and every query's similarities
	// at least 0.112 apart (index score 0.056), so the blend's 0.01×R cannot reorder them.
	// cos: T1·T2 0.6, T1·T3 0.28, T1·T4 0, T2·T3 0.168, T2·T4 0.48, T3·T4 0.768.
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D1:2": {0.6, 0.8, 0}, "turn D2:1": {0.28, 0, 0.96}, "turn D2:2": {0, 0.6, 0.8},
		"question 1": {0.28, 0, 0.96}, "question 2": {1, 0, 0}, "question 3": {0.6, 0.8, 0},
	}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{ // six days apart: under 8, so type-aware still returns day 0's turns
			{N: 1, At: time.Date(2023, 1, 1, 9, 0, 0, 0, time.UTC), Turns: []Turn{tr("D1:1"), tr("D1:2")}},
			{N: 2, At: time.Date(2023, 1, 7, 9, 0, 0, 0, time.UTC), Turns: []Turn{tr("D2:1"), tr("D2:2")}},
		},
		Questions: []Question{question("question 1", "D2:1"), question("question 2", "D1:1"), question("question 3", "D1:2")},
	}
	apart(t, conv, byText)
	rps := replayArms(t, conv, byText)
	for name, rp := range rps {
		want := []string{rp.a.own["D2:1"], rp.a.own["D1:1"], rp.a.own["D1:2"]}
		// Non-empty ids, so that two empty results cannot compare equal.
		if slices.Contains(want, "") || slices.ContainsFunc(rp.ids, func(ids []string) bool { return len(ids) == 0 }) {
			t.Fatalf("%s: own %v, ids %v; want every evidence turn stored and every question answered", name, rp.a.own, rp.ids)
		}
		got := []string{first(rp.ids[0]), first(rp.ids[1]), first(rp.ids[2])}
		if !slices.Equal(got, want) {
			t.Errorf("%s: first results %v, want %v (the latest session's evidence first, questions in file order)", name, got, want)
		}
		if !slices.EqualFunc(rp.ids, rps[engram.DecayNone].ids, slices.Equal) {
			t.Errorf("%s: ids %v differ from none's %v", name, rp.ids, rps[engram.DecayNone].ids)
		}
	}
}

func TestRunQuestionsBeforeLastSweep(t *testing.T) {
	t.Parallel()
	// A is at raw cosine 0.87 to B: index score (1 + 0.87)/2 = 0.935, at or above the auto-link
	// and propagation point 0.925 and below the dedup point 0.95, so writing B links A to it. A
	// is 29 days 18 hours idle at the questions and 30 days 6 hours at the last sweep,
	// 2023-02-11T00:00:00Z: type-aware hides it from recall, and only that sweep can delete it.
	byText := map[string]engram.Vector{"turn D1:1": unit(0.87, 1), "turn D2:1": {1, 0, 0}, "question B": {1, 0, 0}}
	sessions := []Session{
		{N: 1, At: time.Date(2023, 1, 11, 18, 0, 0, 0, time.UTC), Turns: []Turn{tr("D1:1")}},
		{N: 2, At: time.Date(2023, 2, 10, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D2:1")}},
	}
	for _, tc := range []struct {
		name      string
		questions []Question
		present   int
	}{
		// Recall returns B and refreshes the last access of its strong neighbour A, so the
		// sweep that follows the questions keeps A.
		{"a question before the last sweep", []Question{question("question B", "D2:1")}, 2},
		{"no question", nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			conv := Conversation{ID: "conv-a", Sessions: sessions, Questions: tc.questions}
			apart(t, conv, byText, "D1:1|D2:1")
			a, _, err := replay(context.Background(), conv, engram.TypeAwareDecay{}, byText)
			if err != nil {
				t.Fatal(err)
			}
			if n := a.store.Len(); n != tc.present {
				t.Errorf("type-aware: %d memories after the last sweep, want %d", n, tc.present)
			}
		})
	}
}

func TestRunMergedEvidence(t *testing.T) {
	t.Parallel()
	at := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	// B is at raw cosine 0.95 to A, index score 0.975: B merges into A.
	byText := map[string]engram.Vector{"turn D1:1": {1, 0, 0}, "turn D1:2": unit(0.95, 1)}
	conv := Conversation{
		ID:        "conv-a",
		Sessions:  []Session{{N: 1, At: at, Turns: []Turn{tr("D1:1"), tr("D1:2")}}},
		Questions: []Question{question("turn D1:2", "D1:2")},
	}
	apart(t, conv, byText, "D1:1|D1:2")
	for name, rp := range replayArms(t, conv, byText) {
		if got := relevant(rp.a, conv.Questions[0]); !maps.Equal(got, map[string]bool{"merged:D1:2": true}) {
			t.Errorf("%s: relevant set %v, want only the placeholder merged:D1:2", name, got)
		}
		if first(rp.ids[0]) != rp.a.own["D1:1"] {
			t.Errorf("%s: first result %q, want A's memory %q", name, first(rp.ids[0]), rp.a.own["D1:1"])
		}
	}
	for name, res := range runOne(t, conv, byText) {
		if res.Recall != 0 || res.EvidenceTurns != 1 || res.EvidenceMerged != 1 {
			t.Errorf("%s: recall@5 %v, evidence turns %d, merged %d; want 0, 1, 1", name, res.Recall, res.EvidenceTurns, res.EvidenceMerged)
		}
	}
}

func TestRunPrunedEvidence(t *testing.T) {
	t.Parallel()
	byText := map[string]engram.Vector{"turn D1:1": {1, 0, 0}, "turn D2:1": {0, 1, 0}, "question A": {1, 0, 0}}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{ // the evidence is written 40 days before the latest session
			{N: 1, At: time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D1:1")}},
			{N: 2, At: time.Date(2023, 2, 10, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D2:1")}},
		},
		Questions: []Question{question("question A", "D1:1")},
	}
	apart(t, conv, byText)
	rps := replayArms(t, conv, byText)
	ta := rps[engram.DecayTypeAware]
	aID := ta.a.own["D1:1"]
	if got := relevant(ta.a, conv.Questions[0]); !maps.Equal(got, map[string]bool{aID: true}) || aID == "" {
		t.Errorf("type-aware relevant set %v, want only A's store id %q", got, aID)
	}
	if _, ok := ta.a.store.Snapshot(engram.MemoryID(aID)); ok {
		t.Error("type-aware kept A, 40 days old")
	}
	if none := rps[engram.DecayNone]; first(none.ids[0]) != none.a.own["D1:1"] {
		t.Errorf("none: first result %q, want A's memory", first(none.ids[0]))
	}
	res := runOne(t, conv, byText)
	if res[engram.DecayTypeAware].Recall != 0 || res[engram.DecayNone].Recall != 1 {
		t.Errorf("recall@5 type-aware %v, none %v; want 0 and 1", res[engram.DecayTypeAware].Recall, res[engram.DecayNone].Recall)
	}
}

func TestRunAgeBuckets(t *testing.T) {
	t.Parallel()
	last := time.Date(2023, 6, 1, 12, 0, 0, 0, time.UTC)
	// cos: D4 to D2 0.8, D5 to D3 0.8, D5 to D4 0.48, D4 to D1 0.6; every other pair 0.
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D2:1": {0, 1, 0}, "turn D3:1": {0, 0, 1}, "turn D4:1": {0.6, 0.8, 0},
		"turn D5:1": {0, 0.6, 0.8}, "question": {0.28, 0, 0.96},
	}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{
			{N: 4, At: last.Add(-63*day - time.Second), Turns: []Turn{tr("D4:1")}},
			{N: 3, At: last.Add(-63 * day), Turns: []Turn{tr("D3:1")}},
			{N: 2, At: last.Add(-9*day - time.Second), Turns: []Turn{tr("D2:1")}},
			{N: 1, At: last.Add(-9 * day), Turns: []Turn{tr("D1:1")}},
			{N: 5, At: last, Turns: []Turn{tr("D5:1")}},
		},
		Questions: []Question{question("question", "D1:1", "D2:1", "D3:1", "D4:1")},
	}
	apart(t, conv, byText)
	res := runOne(t, conv, byText)[engram.DecayNone]
	// Exactly 9 days: age<=9d. 9 days and 1 s, and exactly 63 days: 9d<age<=63d. 63 days and 1 s: age>63d.
	if want := [3]int{1, 2, 1}; res.AgePairs != want {
		t.Errorf("pairs by bucket %v, want %v", res.AgePairs, want)
	}
	if want := [3]float64{0.25, 0.5, 0.25}; res.AgeWeight != want {
		t.Errorf("weights by bucket %v, want %v", res.AgeWeight, want)
	}
}

func TestRunAgeWeighting(t *testing.T) {
	t.Parallel()
	at := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	// X = (1,0,0) and Y = (0,1,0) are stored. X' and X'' are at raw cosine 0.95 to X, and Y' at
	// 0.95 to Y, so the three merge and can never be returned. cos(X', X'') = 0.95² − 0.3122² =
	// 0.805; every other pair is at most 0.312.
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D1:2": {0, 1, 0}, "turn D1:3": unit(0.95, 1), "turn D1:4": unit(0.95, -1),
		"turn D1:5": {0, 0.95, float32(math.Sqrt(1 - 0.95*0.95))}, "question 1": {0, 1, 0}, "question 2": {1, 0, 0},
	}
	conv := Conversation{
		ID:       "conv-a",
		Sessions: []Session{{N: 1, At: at, Turns: []Turn{tr("D1:1"), tr("D1:2"), tr("D1:3"), tr("D1:4"), tr("D1:5")}}},
		Questions: []Question{
			question("question 1", "D1:2"),                         // its one evidence turn, Y, returned: weight 1
			question("question 2", "D1:1", "D1:3", "D1:4", "D1:5"), // X returned, three merged: 1/4 of 4
		},
	}
	apart(t, conv, byText, "D1:1|D1:3", "D1:1|D1:4", "D1:2|D1:5")
	res := runOne(t, conv, byText)[engram.DecayNone]
	if got := res.AgeHit[0] / res.AgeWeight[0]; got != 0.625 || res.AgePairs[0] != 5 {
		t.Errorf("age<=9d figure %v over %d pairs, want (1 + 1/4) / (1 + 1) = 0.625 over 5", got, res.AgePairs[0])
	}
}

func TestRunStoreColumns(t *testing.T) {
	t.Parallel()
	// The last sweep is at 2023-02-11T00:00:00Z, the end of the latest session's day.
	// F: 82.5 days before it. A, B: 40.5 days. E: exactly 30 days. C, D: half a day; D is at
	// raw cosine 0.95 to C and merges. Other pairs: E·B 0.8, F·C 0.8, F·D 0.76, at most 0.6 else.
	byText := map[string]engram.Vector{
		"turn D1:1": {0.6, 0, 0.8}, "turn D2:1": {1, 0, 0}, "turn D2:2": {0, 1, 0}, "turn D3:1": {0.6, 0.8, 0},
		"turn D4:1": {0, 0, 1}, "turn D4:2": {0, float32(math.Sqrt(1 - 0.95*0.95)), 0.95},
	}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{
			{N: 1, At: time.Date(2022, 11, 20, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D1:1")}},
			{N: 2, At: time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D2:1"), tr("D2:2")}},
			{N: 3, At: time.Date(2023, 1, 12, 0, 0, 0, 0, time.UTC), Turns: []Turn{tr("D3:1")}},
			{N: 4, At: time.Date(2023, 2, 10, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D4:1"), tr("D4:2")}},
		},
	}
	apart(t, conv, byText, "D4:1|D4:2")
	r, err := Run(context.Background(), []Conversation{conv}, Stats{}, cacheOf(byText))
	if err != nil {
		t.Fatal(err)
	}
	if want := (ConvInfo{ID: "conv-a", Turns: 6, Within30: 3, Within82: 5}); len(r.Conversations) != 1 || r.Conversations[0] != want {
		t.Errorf("conversations %+v, want [%+v]", r.Conversations, want)
	}
	for _, am := range arms {
		if len(r.Arms[am.name]) != 1 {
			t.Fatalf("arm %s: %d results, want 1", am.name, len(r.Arms[am.name]))
		}
		res := r.Arms[am.name][0]
		if res.Written+res.Merged != 6 || res.Merged != 1 {
			t.Errorf("%s: written %d + merged %d, want 5 + 1 = 6 turns", am.name, res.Written, res.Merged)
		}
	}
	if res := r.Arms[engram.DecayNone][0]; res.Present != res.Written {
		t.Errorf("none: present %d, written %d; want all it wrote kept", res.Present, res.Written)
	}
	// Type-aware deletes what sat idle strictly more than 30 days: F, A and B.
	if res := r.Arms[engram.DecayTypeAware][0]; res.Present != 2 || res.Written-res.Present != 3 {
		t.Errorf("type-aware: present %d, pruned %d; want 2 and 3", res.Present, res.Written-res.Present)
	}
	ta := replayArms(t, conv, byText)[engram.DecayTypeAware].a
	for id, kept := range map[string]bool{"D1:1": false, "D2:1": false, "D2:2": false, "D3:1": true, "D4:1": true} {
		if _, ok := ta.store.Snapshot(engram.MemoryID(ta.own[id])); ok != kept {
			t.Errorf("type-aware: turn %s in the store %v, want %v", id, ok, kept)
		}
	}
}

func TestRunUniformHorizon(t *testing.T) {
	t.Parallel()
	// Uniform gives an unaccessed episodic turn S = 21 days: at 40 days R = e^(-40/21) =
	// 0.149, returned; at 70 days R = e^(-70/21) = 0.036 < 0.05, hidden, and still kept, since
	// the sweep needs R < 0.02. Type-aware deletes both once they are idle over 30 days.
	last := time.Date(2023, 6, 1, 12, 0, 0, 0, time.UTC)
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D2:1": {0, 1, 0}, "turn D3:1": {0, 0, 1},
		"question 40": {0, 1, 0}, "question 70": {1, 0, 0},
	}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{
			{N: 1, At: last.Add(-70 * day), Turns: []Turn{tr("D1:1")}},
			{N: 2, At: last.Add(-40 * day), Turns: []Turn{tr("D2:1")}},
			{N: 3, At: last, Turns: []Turn{tr("D3:1")}},
		},
		Questions: []Question{question("question 40", "D2:1"), question("question 70", "D1:1")},
	}
	apart(t, conv, byText)
	rps := replayArms(t, conv, byText)
	for _, tc := range []struct {
		arm      string
		q        int    // the question's index
		turn     string // its evidence turn
		returned bool
	}{
		{engram.DecayNone, 0, "D2:1", true}, {engram.DecayNone, 1, "D1:1", true},
		{engram.DecayUniform, 0, "D2:1", true}, {engram.DecayUniform, 1, "D1:1", false},
		{engram.DecayTypeAware, 0, "D2:1", false},
	} {
		rp := rps[tc.arm]
		id := rp.a.own[tc.turn]
		if got := id != "" && slices.Contains(rp.ids[tc.q], id); got != tc.returned {
			t.Errorf("%s: evidence %s (memory %q) returned %v, want %v; results %v", tc.arm, tc.turn, id, got, tc.returned, rp.ids[tc.q])
		}
	}
}

func TestRunSameInstantByNumber(t *testing.T) {
	t.Parallel()
	// Sessions 1 and 2 share one instant, so only the session number orders them.
	body := `[{"qa": [], "conversation": {` +
		`"session_2": [{"speaker": "Ben", "dia_id": "D2:1", "text": "y"}], "session_2_date_time": "8:00 pm on 3 March, 2023", ` +
		`"session_1": [{"speaker": "Ana", "dia_id": "D1:1", "text": "x"}], "session_1_date_time": "8:00 pm on 3 March, 2023"` +
		`}, "sample_id": "conv-x"}]`
	path, sha, size := writeData(t, []byte(body))
	convs, _, err := Load(path, sha, size)
	if err != nil {
		t.Fatal(err)
	}
	byText := map[string]engram.Vector{`Ana said, "x"`: {1, 0, 0}, `Ben said, "y"`: {0, 1, 0}}
	a, _, err := replay(context.Background(), convs[0], engram.NullDecay{}, byText)
	if err != nil {
		t.Fatal(err)
	}
	if a.own["D1:1"] != "m000001" || a.own["D2:1"] != "m000002" {
		t.Errorf("own %v, want session 1's turn written first (m000001), then session 2's (m000002)", a.own)
	}
}

func TestRunTopFiveScored(t *testing.T) {
	t.Parallel()
	// Six turns on the six axis directions, all stored and retrievable, and one question whose
	// evidence is all six: recall returns five, and the metrics count five, so precision@5 is
	// 1 and recall@5 is 5/6.
	at := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D1:2": {0, 1, 0}, "turn D1:3": {0, 0, 1},
		"turn D1:4": {-1, 0, 0}, "turn D1:5": {0, -1, 0}, "turn D1:6": {0, 0, -1}, "question": {1, 1, 1},
	}
	conv := Conversation{
		ID:        "conv-a",
		Sessions:  []Session{{N: 1, At: at, Turns: []Turn{tr("D1:1"), tr("D1:2"), tr("D1:3"), tr("D1:4"), tr("D1:5"), tr("D1:6")}}},
		Questions: []Question{question("question", "D1:1", "D1:2", "D1:3", "D1:4", "D1:5", "D1:6")},
	}
	apart(t, conv, byText)
	for name, rp := range replayArms(t, conv, byText) {
		if len(rp.a.own) != 6 || len(rp.ids[0]) != K {
			t.Errorf("%s: %d memories stored, %d returned; want 6 and %d", name, len(rp.a.own), len(rp.ids[0]), K)
		}
	}
	if res := runOne(t, conv, byText)[engram.DecayNone]; res.Precision != 1 || math.Abs(res.Recall-5.0/6) > 1e-9 {
		t.Errorf("none: precision@5 %v, recall@5 %v; want 1 and 5/6", res.Precision, res.Recall)
	}
}

func TestRunBlendOrderNoRerank(t *testing.T) {
	t.Parallel()
	// Under type-aware, A is 4 days old at the question (R = e^(-4/3) = 0.264) and B is new
	// (R = 1). Raw cosines to the query: A 0.80, B 0.79, index scores 0.900 and 0.895. The
	// blend adds 0.01×R, 0.0026 and 0.0100, so B ranks first; a cosine rerank would put A
	// first. Under none both R are 1 and A ranks first. cos(A, B) = 0.264.
	last := time.Date(2023, 1, 5, 12, 0, 0, 0, time.UTC)
	byText := map[string]engram.Vector{"turn D1:1": unit(0.80, 1), "turn D2:1": unit(0.79, -1), "question": {1, 0, 0}}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{
			{N: 1, At: last.Add(-4 * day), Turns: []Turn{tr("D1:1")}},
			{N: 2, At: last, Turns: []Turn{tr("D2:1")}},
		},
		Questions: []Question{question("question", "D2:1")},
	}
	apart(t, conv, byText)
	rps := replayArms(t, conv, byText)
	ta, none := rps[engram.DecayTypeAware], rps[engram.DecayNone]
	if want := []string{ta.a.own["D2:1"], ta.a.own["D1:1"]}; ta.a.own["D1:1"] == "" || !slices.Equal(ta.ids[0], want) {
		t.Errorf("type-aware: results %v, want %v, B then A: the blend's order, not a rerank's", ta.ids[0], want)
	}
	if want := []string{none.a.own["D1:1"], none.a.own["D2:1"]}; none.a.own["D1:1"] == "" || !slices.Equal(none.ids[0], want) {
		t.Errorf("none: results %v, want %v, A then B", none.ids[0], want)
	}
}

// fixtureReport runs the check over tiny.json and returns the printed report.
func fixtureReport(t *testing.T) string {
	t.Helper()
	convs, st := loadFixture(t)
	r, err := Run(context.Background(), convs, st, cacheOf(fixtureVectors(t, convs)))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := WriteTable(&b, r); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// failAfter is a writer that fails once n bytes have gone through.
type failAfter struct{ n int }

func (f *failAfter) Write(b []byte) (int, error) {
	if f.n < len(b) {
		return 0, errors.New("disk full")
	}
	f.n -= len(b)
	return len(b), nil
}

func TestWriteTableReturnsWriteError(t *testing.T) {
	t.Parallel()
	convs, st := loadFixture(t)
	r, err := Run(context.Background(), convs, st, cacheOf(fixtureVectors(t, convs)))
	if err != nil {
		t.Fatal(err)
	}
	var full bytes.Buffer
	if err := WriteTable(&full, r); err != nil {
		t.Fatal(err)
	}
	out := full.String()
	arm := strings.Index(out, "\narm ")
	if arm < 0 {
		t.Fatalf("no arm table in:\n%s", out)
	}
	for _, n := range []int{0, arm + 20, len(out) - 5} { // header, the arm table, the last table
		if err := WriteTable(&failAfter{n: n}, r); err == nil || err.Error() != "disk full" {
			t.Fatalf("WriteTable with a writer failing after %d bytes returned %v, want disk full", n, err)
		}
	}
}

func TestWriteTable(t *testing.T) {
	t.Parallel()
	out := fixtureReport(t)
	lines := strings.Split(out, "\n")
	if len(lines) < 7 {
		t.Fatalf("report has %d lines:\n%s", len(lines), out)
	}
	headLen := checkReportHead(t, out, lines)

	// The four sections after the header lines, found by their first line and then checked in
	// order: the arm table, the merged-evidence line, the age table, the per-conversation table.
	// The fixture's merged-evidence counts are 0: none and uniform merge one turn (conv-a's
	// D3:1), which is not evidence, so a line that printed the merged turns would show 1.
	const mergedLine = "evidence turns with no memory of their own (merged at write): none 0, uniform 0, type-aware (episodic only) 0, of 8"
	find := func(name string, match func(string) bool) int {
		i := slices.IndexFunc(lines, match)
		if i < 0 || i+3 >= len(lines) {
			t.Fatalf("no %s:\n%s", name, out)
		}
		return i
	}
	at := find("arm table", func(l string) bool { return strings.HasPrefix(l, "arm ") && strings.Contains(l, "precision@5") })
	me := find("merged-evidence line", func(l string) bool { return l == mergedLine })
	ag := find("age table", func(l string) bool { return strings.HasPrefix(l, "arm ") && strings.Contains(l, "age<=9d") })
	pc := find("per-conversation table", func(l string) bool { return l == "per conversation" })
	if at < headLen || me <= at+3 || ag <= me || pc <= ag+3 {
		t.Errorf("sections at lines %d (arm table), %d (merged evidence), %d (age table), %d (per conversation); want them in that order after the %d header lines",
			at+1, me+1, ag+1, pc+1, headLen)
	}

	checkArmTable(t, lines, at)
	checkAgeTable(t, lines, ag)
	checkPerConversationTable(t, out, lines, pc)
	checkReportLabels(t, out, lines)
}

// checkReportHead checks the header lines and the caption of the fixture report, and returns
// the number of header lines.
func checkReportHead(t *testing.T, out string, lines []string) int {
	t.Helper()
	const caption = "With every turn typed episodic, the type-aware arm differs from the uniform arm only by its rate constant (2 days against 14). This table shows what forgetting changes on text this project did not generate. It does not test whether type-aware decay beats uniform decay."
	head := []string{
		"external check: LoCoMo (not gated, not part of the CI baseline)",
		caption,
		"data: locomo10.json sha256 test-data",
		"vectors: model BAAI/bge-small-en-v1.5, dim 3, cache sha256 test-cache",
		"k 5, rerank none; every turn typed episodic; questions asked after the last session; GOARCH " + runtime.GOARCH + ", GOAMD64 " + goamd64() + ", " + runtime.Version(),
		"conversations 2, sessions 5, turns 10 (1 with a caption); date keys with no session skipped 0",
		"questions 7: category 5 skipped 1, categories 1 to 4 6, no evidence 1, scored 5; evidence ids repaired 2, dropped 2",
	}
	for i, want := range head {
		if lines[i] != want {
			t.Errorf("line %d = %q\nwant %q", i+1, lines[i], want)
		}
	}
	if n := strings.Count(out, caption); n != 1 {
		t.Errorf("caption appears %d times, want once", n)
	}
	return len(head)
}

// checkArmTable checks the arm table of the fixture report, which starts at lines[at].
func checkArmTable(t *testing.T, lines []string, at int) {
	t.Helper()
	// The arm table: columns, then rows none, uniform, type-aware (episodic only), each with
	// four mean±std cells and the store columns written, merged, pruned and present. The
	// fixture's known recall@5 of type-aware, 0.667±0.471, is the mean and sample deviation of
	// conv-a's 1/3 (the mean of its three questions) and conv-b's 1 (of its two).
	if got, want := strings.Fields(lines[at]), []string{"arm", "precision@5", "recall@5", "ndcg@5", "mrr", "written", "merged", "pruned", "present"}; !slices.Equal(got, want) {
		t.Errorf("arm table columns %q, want %q", got, want)
	}
	meanStd := regexp.MustCompile(`^\d\.\d{3}±\d\.\d{3}$`)
	for i, row := range []struct {
		label, recall string
		store         []string
	}{
		{"none", "1.000±0.000", []string{"9", "1", "0", "9"}},
		{"uniform", "1.000±0.000", []string{"9", "1", "0", "9"}},
		{"type-aware (episodic only)", "0.667±0.471", []string{"10", "0", "4", "6"}},
	} {
		line := lines[at+1+i]
		cells := strings.Fields(strings.TrimPrefix(line, row.label))
		if !strings.HasPrefix(line, row.label+" ") || len(cells) != 8 || cells[1] != row.recall || !slices.Equal(cells[4:], row.store) {
			t.Errorf("arm table row %d = %q, want %s, recall@5 %s, written, merged, pruned and present %q", i+1, line, row.label, row.recall, row.store)
			continue
		}
		for _, c := range cells[:4] {
			if !meanStd.MatchString(c) {
				t.Errorf("arm table row %d: cell %q is not mean±std with three decimals", i+1, c)
			}
		}
	}
}

// checkAgeTable checks the age table of the fixture report, which starts at lines[ag].
func checkAgeTable(t *testing.T, lines []string, ag int) {
	t.Helper()
	// The age table: rows none, uniform, type-aware (episodic only), each cell a six-decimal
	// figure and the raw pair count. none's age<=9d cell pools both conversations: conv-a's
	// one pair and conv-b's three, all returned.
	if got, want := strings.Fields(lines[ag]), []string{"arm", "age<=9d", "9d<age<=63d", "age>63d"}; !slices.Equal(got, want) {
		t.Errorf("age table columns %q, want %q", got, want)
	}
	cell := regexp.MustCompile(`(\d\.\d{6}|n/a) \(\d+ pairs\)`)
	for i, label := range []string{"none", "uniform", "type-aware (episodic only)"} {
		line := lines[ag+1+i]
		if !strings.HasPrefix(line, label+" ") || len(cell.FindAllString(line, -1)) != 3 {
			t.Errorf("age table row %d = %q, want %s with three figure-and-count cells", i+1, line, label)
		}
	}
	if got := cell.FindString(lines[ag+1]); got != "1.000000 (4 pairs)" {
		t.Errorf("none's age<=9d cell %q, want 1.000000 (4 pairs)", got)
	}
}

// checkPerConversationTable checks the per-conversation table of the fixture report, which
// starts at lines[pc].
func checkPerConversationTable(t *testing.T, out string, lines []string, pc int) {
	t.Helper()
	// The per-conversation table names its arms in rows, two conversations by three arms.
	if pc+7 >= len(lines) {
		t.Fatalf("per-conversation table too short:\n%s", out)
	}
	if got, want := strings.Fields(lines[pc+1]), []string{"conversation", "arm", "turns", "turns<=30d", "turns<=82d", "present", "merged", "recall@5"}; !slices.Equal(got, want) {
		t.Errorf("per-conversation columns %q, want %q", got, want)
	}
	i := 0
	for _, conv := range []string{"conv-a", "conv-b"} {
		for _, label := range []string{"none", "uniform", "type-aware (episodic only)"} {
			row := regexp.MustCompile(`^` + conv + ` +` + regexp.QuoteMeta(label) + ` +\d`)
			if !row.MatchString(lines[pc+2+i]) {
				t.Errorf("per-conversation row %d = %q, want %s then %s", i+1, lines[pc+2+i], conv, label)
			}
			i++
		}
	}

	// One whole per-conversation row, every cell: conv-a under type-aware has 6 turns, 2 of them
	// within 30 days and 6 within 82, 2 present, 0 merged and recall@5 0.333. Swapping two
	// columns' sources in report.go changes a cell here.
	if got := strings.Fields(lines[pc+4]); !slices.Equal(got, []string{"conv-a", "type-aware", "(episodic", "only)", "6", "2", "6", "2", "0", "0.333"}) {
		t.Errorf("conv-a type-aware row = %q, want 6 turns, 2 within 30d, 6 within 82d, 2 present, 0 merged, recall 0.333", lines[pc+4])
	}
}

// checkReportLabels checks how the fixture report labels the third arm and that it prints no
// latency and no fixture text.
func checkReportLabels(t *testing.T, out string, lines []string) {
	t.Helper()
	// Outside the caption, the third arm is never labelled type-aware alone.
	for i, l := range lines {
		if i != 1 && strings.Count(l, "type-aware") != strings.Count(l, "type-aware (episodic only)") {
			t.Errorf("line %d labels the third arm without (episodic only): %q", i+1, l)
		}
	}
	if regexp.MustCompile(`\bms\b`).MatchString(out) {
		t.Error("report prints a latency")
	}
	for _, s := range fixtureStrings {
		if strings.Contains(out, s) {
			t.Errorf("report prints fixture text %q", s)
		}
	}
}

func TestRunTwiceSameBytes(t *testing.T) {
	t.Parallel()
	a, b := fixtureReport(t), fixtureReport(t)
	if a == "" {
		t.Fatal("the report is empty")
	}
	if a != b {
		t.Errorf("two runs printed different reports:\n%s\n----\n%s", a, b)
	}
}
