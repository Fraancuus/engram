package locomo

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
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
	longerPath, _, _ := writeData(t, append(slices.Clone(data), '\n'))
	for _, tc := range []struct {
		name, path, want string
	}{
		{"all-zero hash", fixturePath, strings.Repeat("0", 64)},
		{"one byte changed", changedPath, sha},
		{"one byte over the size", longerPath, sha},
	} {
		t.Run(tc.name, func(t *testing.T) {
			convs, _, err := Load(tc.path, tc.want, size)
			if err == nil {
				t.Fatalf("Load accepted %s", tc.path)
			}
			for _, part := range []string{tc.path, tc.want, "go run ./cmd/eval-locomo -fetch"} {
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
		name, conversation, key string
	}{
		{"session without a date", `"session_1": ` + turn, "session_1"},
		{"date without a session", `"session_1": ` + turn + `, "session_1_date_time": "8:00 pm on 3 March, 2023", "session_2_date_time": "8:00 pm on 4 March, 2023"`, "session_2_date_time"},
		{"unparseable date", `"session_1": ` + turn + `, "session_1_date_time": "noon, 3 March 2023"`, "session_1_date_time"},
		{"repeated dia_id", `"session_1": ` + turn + `, "session_1_date_time": "8:00 pm on 3 March, 2023", "session_2": ` + turn + `, "session_2_date_time": "8:00 pm on 4 March, 2023"`, "session_2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
		})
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
