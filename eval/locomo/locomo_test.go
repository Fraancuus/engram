package locomo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fraancuus/engram"
)

const fixturePath = "testdata/tiny.json"

// fixtureStats is tiny.json counted by hand. conv-a: sessions 1 to 3 with 2 turns each; 5 qa
// items: q1 category 1 (split only), q2 category 2 (D:2:1 and D2:01, 2 repaired, numeric
// answer), q3 category 4 (D and D9:9 dropped, D3:2 kept), q4 category 5 (skipped before its
// evidence is read), q5 category 3 with empty evidence. conv-b: sessions 1 and 2 with 2 turns
// each, one captioned; 2 qa items, both scored.
var fixtureStats = Stats{
	Conversations: 2, Sessions: 5, Turns: 10, Captioned: 1, Questions: 7,
	Category5: 1, Category1To4: 6, NoEvidence: 1, Scored: 5, Repaired: 2, Dropped: 2,
}

// fixture returns tiny.json's path, sha256 and size, computed from its bytes so a checkout
// that converts line endings still passes.
func fixture(t *testing.T) (path, sha string, size int64) {
	t.Helper()
	data, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return fixturePath, hex.EncodeToString(sum[:]), int64(len(data))
}

// writeData writes body to a file in a new temporary directory and returns its path,
// sha256 and size.
func writeData(t *testing.T, body []byte) (path, sha string, size int64) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "locomo10.json")
	if err := os.WriteFile(path, body, 0o600); err != nil { // #nosec G703 -- test temp path
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	return path, hex.EncodeToString(sum[:]), int64(len(body))
}

// loadFixture loads tiny.json and stops the test on any error.
func loadFixture(t *testing.T) ([]Conversation, Stats) {
	t.Helper()
	path, sha, size := fixture(t)
	convs, st, err := Load(path, sha, size)
	if err != nil {
		t.Fatalf("Load(tiny.json): %v", err)
	}
	if len(convs) != 2 {
		t.Fatalf("Load(tiny.json) returned %d conversations, want 2", len(convs))
	}
	return convs, st
}

func TestLoadRefusesWrongSHA(t *testing.T) {
	t.Parallel()
	_, sha, size := fixture(t)
	data, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	changed := slices.Clone(data)
	changed[len(changed)/2] ^= 1
	changedPath, _, _ := writeData(t, changed)
	// The longer file's own sha256 is pinned, so only the size check can refuse it.
	longerPath, longerSHA, _ := writeData(t, append(slices.Clone(data), '\n'))
	for _, tc := range []struct {
		name, path, want, only string // only: a part of the error that only this refusal produces
	}{
		{"all-zero hash", fixturePath, strings.Repeat("0", 64), "has sha256"},
		{"one byte changed", changedPath, sha, "has sha256"},
		{"one byte over the size", longerPath, longerSHA, fmt.Sprintf("is over %d bytes", size)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			convs, _, err := Load(tc.path, tc.want, size)
			if err == nil {
				t.Fatalf("Load accepted %s", tc.path)
			}
			for _, part := range []string{tc.path, tc.want, tc.only, "go run ./cmd/eval-locomo -fetch"} {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not name %q", err, part)
				}
			}
			if convs != nil {
				t.Errorf("Load returned %d conversations with its error", len(convs))
			}
		})
	}
}

func TestLoadContent(t *testing.T) {
	t.Parallel()
	convs, _ := loadFixture(t)
	for _, tc := range []struct {
		conv, id, want string
	}{
		{"conv-a", "D1:1", `Ana said, "Hi Ben!"`},
		// img_url, query and re-download sit on the same turn and change nothing.
		{"conv-b", "D1:1", `Ana said, "Hi Ben!" and shared a photo of a red kite`},
		{"conv-b", "D2:1", `Ben said, "I flew it at the beach."`},
	} {
		got, ok := turnContent(convs, tc.conv, tc.id)
		if !ok || got != tc.want {
			t.Errorf("%s %s content = %q (found %v), want %q", tc.conv, tc.id, got, ok, tc.want)
		}
	}
}

// turnContent finds one turn's content by conversation and dia id.
func turnContent(convs []Conversation, conv, id string) (string, bool) {
	for _, c := range convs {
		if c.ID != conv {
			continue
		}
		for _, s := range c.Sessions {
			for _, tr := range s.Turns {
				if tr.ID == id {
					return tr.Content, true
				}
			}
		}
	}
	return "", false
}

func TestLoadSessionsAndDates(t *testing.T) {
	t.Parallel()
	convs, _ := loadFixture(t)
	type sess struct {
		n  int
		at time.Time
	}
	var got []sess
	for _, s := range convs[0].Sessions {
		if s.At.Location() != time.UTC {
			t.Errorf("session %d at %v is not UTC", s.N, s.At)
		}
		got = append(got, sess{s.N, s.At})
	}
	// Sessions 1 and 2 share a day; session 2 is earlier, so it comes first.
	want := []sess{
		{2, time.Date(2023, 3, 3, 8, 0, 0, 0, time.UTC)},
		{1, time.Date(2023, 3, 3, 20, 0, 0, 0, time.UTC)},
		{3, time.Date(2023, 4, 20, 9, 15, 0, 0, time.UTC)},
	}
	if !slices.Equal(got, want) {
		t.Errorf("conv-a sessions = %v, want %v", got, want)
	}

	turn := `[{"speaker": "Ana", "dia_id": "D1:1", "text": "x"}]`
	for _, tc := range []struct {
		name, conversation, key, other string
	}{
		{"session without a date", `"session_1": ` + turn, "session_1", ""},
		{"unparseable date", `"session_1": ` + turn + `, "session_1_date_time": "noon, 3 March 2023"`, "session_1_date_time", ""},
		{"repeated dia_id", `"session_1": ` + turn + `, "session_1_date_time": "8:00 pm on 3 March, 2023", "session_2": ` + turn + `, "session_2_date_time": "8:00 pm on 4 March, 2023"`, "session_2", ""},
		{"duplicate session number", `"session_01": ` + turn + `, "session_1": ` + turn + `, "session_1_date_time": "8:00 pm on 3 March, 2023"`, "session_01", "session_1"},
		{"duplicate date number", `"session_1": ` + turn + `, "session_01_date_time": "8:00 pm on 3 March, 2023", "session_1_date_time": "8:00 pm on 3 March, 2023"`, "session_01_date_time", "session_1_date_time"},
		{"two bad keys name the first sorted", `"session_99999999999999999999": ` + turn + `, "session_88888888888888888888": ` + turn, "session_88888888888888888888", "session_99999999999999999999"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := `[{"qa": [], "conversation": {` + tc.conversation + `}, "sample_id": "conv-x"}]`
			path, sha, size := writeData(t, []byte(body))
			_, _, err := Load(path, sha, size)
			if err == nil {
				t.Fatal("Load accepted the conversation")
			}
			for _, part := range []string{"conv-x", tc.key} {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not name %q", err, part)
				}
			}
			// A duplicate names both keys; the bad-key pair names only the first sorted.
			if tc.other != "" && strings.Contains(tc.name, "duplicate") != strings.Contains(err.Error(), tc.other) {
				t.Errorf("error %q: mention of %q is wrong for case %q", err, tc.other, tc.name)
			}
		})
	}
}

// A date key with no session describes no turns: it is skipped and counted, and its value is
// never read, so even an unparseable one is no error.
func TestLoadSkipsDanglingDates(t *testing.T) {
	t.Parallel()
	turn := `[{"speaker": "Ana", "dia_id": "D1:1", "text": "x"}]`
	body := `[{"qa": [], "sample_id": "conv-x", "conversation": {"session_1": ` + turn +
		`, "session_1_date_time": "8:00 pm on 3 March, 2023", "session_2_date_time": "8:00 pm on 4 March, 2023", "session_3_date_time": "not a date"}}]`
	path, sha, size := writeData(t, []byte(body))
	convs, st, err := Load(path, sha, size)
	if err != nil {
		t.Fatal(err)
	}
	if st.DanglingDates != 2 || st.Sessions != 1 || len(convs[0].Sessions) != 1 {
		t.Errorf("DanglingDates %d, Sessions %d, kept %d; want 2, 1, 1", st.DanglingDates, st.Sessions, len(convs[0].Sessions))
	}
}

// A conversation whose only keys are date keys has no session once they are skipped.
func TestLoadOnlyDanglingDatesHasNoSession(t *testing.T) {
	t.Parallel()
	body := `[{"qa": [], "sample_id": "conv-x", "conversation": {"session_1_date_time": "8:00 pm on 3 March, 2023"}}]`
	path, sha, size := writeData(t, []byte(body))
	_, _, err := Load(path, sha, size)
	if err == nil || !strings.Contains(err.Error(), "has no session") {
		t.Fatalf("Load error = %v, want one containing %q", err, "has no session")
	}
}

func TestNormaliseEvidence(t *testing.T) {
	t.Parallel()
	turns := map[string]bool{"D1:1": true, "D1:2": true, "D2:1": true, "D2:2": true, "D3:2": true}
	for _, tc := range []struct {
		name              string
		entries, want     []string
		repaired, dropped int
	}{
		{"split on ; and on spaces", []string{"D1:1; D2:2", "D1:2 D2:1"}, []string{"D1:1", "D2:2", "D1:2", "D2:1"}, 0, 0},
		{"colon after the D", []string{"D:2:1"}, []string{"D2:1"}, 1, 0},
		{"leading zeros of the turn", []string{"D2:01"}, []string{"D2:1"}, 1, 0},
		{"both repairs kept once", []string{"D:2:1", "D2:01"}, []string{"D2:1"}, 2, 0},
		{"a repeated id kept once, not repaired", []string{"D1:1", "D1:1"}, []string{"D1:1"}, 0, 0},
		{"bare D and an unknown id dropped", []string{"D", "D9:9", "D3:2"}, []string{"D3:2"}, 0, 2},
		{"nothing left", []string{"D", "D9:9"}, nil, 0, 2},
		{"empty", nil, nil, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var st Stats
			got := evidence(tc.entries, turns, &st)
			if !slices.Equal(got, tc.want) || st.Repaired != tc.repaired || st.Dropped != tc.dropped {
				t.Errorf("evidence(%q) = %q, repaired %d, dropped %d; want %q, %d, %d",
					tc.entries, got, st.Repaired, st.Dropped, tc.want, tc.repaired, tc.dropped)
			}
		})
	}
}

func TestLoadSkipsAndCounts(t *testing.T) {
	t.Parallel()
	convs, st := loadFixture(t)
	if st != fixtureStats {
		t.Errorf("Stats = %+v, want %+v", st, fixtureStats)
	}
	type q struct {
		text     string
		category int
		evidence []string
	}
	want := map[string][]q{
		"conv-a": {
			{"What did Ana and Ben talk about first?", 1, []string{"D1:1", "D2:2", "D1:2", "D2:1"}},
			{"In which year did Ana hike?", 2, []string{"D2:1"}},
			{"Where did Ben's sister move?", 4, []string{"D3:2"}},
		},
		"conv-b": {
			{"What did Ana share with Ben?", 4, []string{"D1:1"}},
			{"Where did Ben fly the kite?", 1, []string{"D2:1", "D1:2"}},
		},
	}
	for _, c := range convs {
		var got []q
		for _, qq := range c.Questions {
			got = append(got, q{qq.Text, qq.Category, qq.Evidence})
		}
		if !slices.EqualFunc(got, want[c.ID], func(a, b q) bool {
			return a.text == b.text && a.category == b.category && slices.Equal(a.evidence, b.evidence)
		}) {
			t.Errorf("%s questions = %v, want %v", c.ID, got, want[c.ID])
		}
	}
}

// fixtureStrings are the turn, question, answer and caption strings of tiny.json that no
// cache, error or report may print.
var fixtureStrings = []string{
	"Hi Ben!", "Hello Ana, how was the hike?", "The trail was muddy but fun.",
	"I bought new boots yesterday.", "My sister moved to Lisbon.", "What a bright kite.",
	"I flew it at the beach.", "Next time I will come too.", "a photo of a red kite",
	"What did Ana and Ben talk about first?", "In which year did Ana hike?",
	"Where did Ben's sister move?", "Where did Ana's sister move?", "Why does Ben like his boots?",
	"What did Ana share with Ben?", "Where did Ben fly the kite?", "the hike", "Lisbon", "Porto",
	"comfort", "at the beach",
}

// countingEmbedder records every text it is asked for. vec gives the vector of the i-th call;
// err, when set, fails every call.
type countingEmbedder struct {
	calls []string
	vec   func(i int, text string) engram.Vector
	err   error
}

func (e *countingEmbedder) Embed(_ context.Context, text string) (engram.Vector, error) {
	e.calls = append(e.calls, text)
	if e.err != nil {
		return nil, e.err
	}
	return e.vec(len(e.calls)-1, text), nil
}

func textKey(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func TestTexts(t *testing.T) {
	t.Parallel()
	convs, _ := loadFixture(t)
	want := []string{
		`Ana said, "Hi Ben!"`, // D1:1 and D3:1 of conv-a: once
		`Ben said, "Hello Ana, how was the hike?"`,
		`Ana said, "The trail was muddy but fun."`,
		`Ben said, "I bought new boots yesterday."`,
		`Ben said, "My sister moved to Lisbon."`,
		`Ana said, "Hi Ben!" and shared a photo of a red kite`,
		`Ben said, "What a bright kite."`,
		`Ben said, "I flew it at the beach."`,
		`Ana said, "Next time I will come too."`,
		"What did Ana and Ben talk about first?",
		"In which year did Ana hike?",
		"Where did Ben's sister move?",
		"What did Ana share with Ben?",
		"Where did Ben fly the kite?",
	} // not the category 5 question, not the question without evidence
	slices.Sort(want)
	if got := Texts(convs); !slices.Equal(got, want) {
		t.Errorf("Texts = %q\nwant %q", got, want)
	}
}

func TestEmbedOnePerCall(t *testing.T) {
	t.Parallel()
	h := Header{DataSHA256: "abc", Model: "m", Dim: 3}
	texts := []string{"alpha", "bravo", "charlie", "delta", "echo"}
	vec := func(i int, _ string) engram.Vector { return engram.Vector{float32(i), 1, 0} }

	t.Run("one call per text, in order", func(t *testing.T) {
		t.Parallel()
		checkEmbedInOrder(t, h, texts, vec)
	})
	t.Run("a progress line every 500 texts", func(t *testing.T) {
		t.Parallel()
		checkEmbedProgress(t, h, vec)
	})
	t.Run("wrong width refused by index", func(t *testing.T) {
		t.Parallel()
		checkEmbedWrongWidth(t, h, texts, vec)
	})
}

// checkEmbedInOrder checks that Embed makes one call per text, in order, and keys each vector
// by its text.
func checkEmbedInOrder(t *testing.T, h Header, texts []string, vec func(int, string) engram.Vector) {
	t.Helper()
	e := &countingEmbedder{vec: vec}
	var progress bytes.Buffer
	c, err := Embed(context.Background(), e, h, texts, &progress)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.calls, texts) {
		t.Errorf("calls = %q, want %q", e.calls, texts)
	}
	if c.Header != h || len(c.Vectors) != len(texts) {
		t.Fatalf("cache header %+v with %d vectors, want %+v with %d", c.Header, len(c.Vectors), h, len(texts))
	}
	for i, text := range texts {
		if got := c.Vectors[textKey(text)]; !slices.Equal(got, vec(i, text)) {
			t.Errorf("vector of text %d = %v, want %v", i, got, vec(i, text))
		}
	}
	if got := progress.String(); got != "embedded 5 of 5\n" {
		t.Errorf("progress = %q, want one line after the last text", got)
	}
}

// checkEmbedProgress checks that Embed writes a progress line every 500 texts and after the last.
func checkEmbedProgress(t *testing.T, h Header, vec func(int, string) engram.Vector) {
	t.Helper()
	many := make([]string, 1001)
	for i := range many {
		many[i] = fmt.Sprintf("t%04d", i)
	}
	var progress bytes.Buffer
	if _, err := Embed(context.Background(), &countingEmbedder{vec: vec}, h, many, &progress); err != nil {
		t.Fatal(err)
	}
	want := "embedded 500 of 1001\nembedded 1000 of 1001\nembedded 1001 of 1001\n"
	if got := progress.String(); got != want {
		t.Errorf("progress = %q, want %q", got, want)
	}
}

// checkEmbedWrongWidth checks that Embed refuses a vector of the wrong width, naming its index
// but not its text.
func checkEmbedWrongWidth(t *testing.T, h Header, texts []string, vec func(int, string) engram.Vector) {
	t.Helper()
	e := &countingEmbedder{vec: func(i int, text string) engram.Vector {
		if i == 3 {
			return engram.Vector{1, 0}
		}
		return vec(i, text)
	}}
	_, err := Embed(context.Background(), e, h, texts, io.Discard)
	if err == nil {
		t.Fatal("Embed accepted a 2-dim vector under dim 3")
	}
	for _, part := range []string{"text index 3", "2-dim", "want 3"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not name %q", err, part)
		}
	}
	if strings.Contains(err.Error(), "delta") {
		t.Errorf("error %q quotes the text", err)
	}
}

func TestCacheRoundTrip(t *testing.T) {
	t.Parallel()
	convs, _ := loadFixture(t)
	texts := Texts(convs)
	h := Header{DataSHA256: "abc", Model: Model, Dim: 3}
	// Thirds and a tiny value check that a float32 reads back exactly.
	vec := func(i int, _ string) engram.Vector { return engram.Vector{float32(i) / 3, 0.1, -1e-7} }
	c, err := Embed(context.Background(), &countingEmbedder{vec: vec}, h, texts, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "vectors.json")
	if err := WriteCache(path, c); err != nil {
		t.Fatal(err)
	}
	got, err := ReadCache(path, h)
	if err != nil {
		t.Fatal(err)
	}
	if got.Header != h || len(got.Vectors) != len(texts) || !maps.EqualFunc(got.Vectors, c.Vectors, slices.Equal) {
		t.Errorf("read back %+v with %d vectors, want %+v with %d", got.Header, len(got.Vectors), h, len(texts))
	}
	for i, text := range texts {
		if v, ok := got.Vectors[textKey(text)]; !ok || !slices.Equal(v, vec(i, text)) {
			t.Errorf("text %d: vector %v (found %v), want %v under its sha256", i, v, ok, vec(i, text))
		}
	}
	data, err := os.ReadFile(path) // #nosec G304 -- test temp path
	if err != nil {
		t.Fatal(err)
	}
	if want := textKey(string(data)); got.SHA256 != want {
		t.Errorf("Cache.SHA256 = %q, want the file's %q", got.SHA256, want)
	}
	for _, s := range fixtureStrings {
		if bytes.Contains(data, []byte(s)) {
			t.Errorf("cache file holds fixture text %q", s)
		}
	}
	if tmp, _ := filepath.Glob(filepath.Join(dir, "eval-locomo-*.tmp")); len(tmp) > 0 {
		t.Errorf("temporary files left: %v", tmp)
	}
}

func TestReadCacheRefusesStale(t *testing.T) {
	t.Parallel()
	h := Header{DataSHA256: "aaa", Model: "model-x", Dim: 3}
	path := filepath.Join(t.TempDir(), "vectors.json")
	if err := WriteCache(path, &Cache{Header: h, Vectors: map[string]engram.Vector{"k": {1, 2, 3}}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		want  Header
		parts []string
	}{
		{"data_sha256", Header{DataSHA256: "bbb", Model: "model-x", Dim: 3}, []string{"data_sha256", `"aaa"`, `"bbb"`, "-embed"}},
		{"model", Header{DataSHA256: "aaa", Model: "model-y", Dim: 3}, []string{"model", `"model-x"`, `"model-y"`, "-embed"}},
		{"dim", Header{DataSHA256: "aaa", Model: "model-x", Dim: 4}, []string{"dim", `"3"`, `"4"`, "-embed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ReadCache(path, tc.want)
			if err == nil {
				t.Fatal("ReadCache accepted a stale header")
			}
			for _, part := range tc.parts {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not name %s", err, part)
				}
			}
		})
	}

	t.Run("vector shorter than dim", func(t *testing.T) {
		t.Parallel()
		short := filepath.Join(t.TempDir(), "vectors.json")
		if err := WriteCache(short, &Cache{Header: h, Vectors: map[string]engram.Vector{"k": {1, 2}}}); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadCache(short, h); err == nil || !strings.Contains(err.Error(), "2-dim") {
			t.Fatalf("ReadCache error = %v, want one naming the 2-dim vector", err)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		t.Parallel()
		_, err := ReadCache(filepath.Join(t.TempDir(), "vectors.json"), h)
		if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), "go run ./cmd/eval-locomo -embed") {
			t.Fatalf("ReadCache error = %v, want fs.ErrNotExist naming go run ./cmd/eval-locomo -embed", err)
		}
	})
}
