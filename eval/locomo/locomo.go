// Package locomo is the LoCoMo external check: it loads the pinned benchmark file, reads its
// vector cache, replays each conversation under the eval's three decay models on virtual time,
// and scores recall against the benchmark's evidence labels. It is not gated.
package locomo

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Turn is one dialog turn: one memory.
type Turn struct {
	ID      string // dia_id, e.g. "D3:12"
	Content string // the benchmark's own retrieval string
}

// Session is one dated session of a conversation.
type Session struct {
	N     int       // the n of session_<n>
	At    time.Time // session_<n>_date_time, read as UTC
	Turns []Turn    // in file order
}

// Question is one scored question.
type Question struct {
	Text     string
	Category int      // 1 to 4
	Evidence []string // distinct normalised dia ids, at least one, in first-seen order
}

// Conversation is one LoCoMo sample: one namespace, one independent replay.
type Conversation struct {
	ID        string     // sample_id, used as the namespace
	Sessions  []Session  // sorted by At, then N
	Questions []Question // scored questions, in file order
}

// Stats counts what Load read, skipped, repaired and dropped.
type Stats struct {
	Conversations, Sessions, Turns int
	Captioned                      int // turns with a blip_caption key
	Questions                      int // every qa item
	Category5                      int // skipped: adversarial
	Category1To4                   int
	NoEvidence                     int // categories 1 to 4, skipped: no evidence id left
	Scored                         int
	Repaired                       int // evidence ids changed by a rule below that then match a turn
	Dropped                        int // evidence ids that match no turn
	DanglingDates                  int // session_<n>_date_time keys with no session_<n>, skipped
}

// dateLayout reads a session date such as "1:56 pm on 8 May, 2023"; with no zone, as UTC.
const dateLayout = "3:04 pm on 2 January, 2006"

var (
	sessionKey = regexp.MustCompile(`^session_(\d+)$`)
	dateKey    = regexp.MustCompile(`^session_(\d+)_date_time$`)
)

// The JSON shapes Load reads. Every other key of the file is ignored, and so is answer,
// which can be a number.
type (
	rawSample struct {
		SampleID     string                     `json:"sample_id"`
		Conversation map[string]json.RawMessage `json:"conversation"`
		QA           []rawQA                    `json:"qa"`
	}
	rawTurn struct {
		Speaker     string  `json:"speaker"`
		DiaID       string  `json:"dia_id"`
		Text        string  `json:"text"`
		BlipCaption *string `json:"blip_caption"`
	}
	rawQA struct {
		Question string   `json:"question"`
		Evidence []string `json:"evidence"`
		Category int      `json:"category"`
	}
)

// Verify reports whether the file at path is at most size bytes and has sha256 wantSHA. It does
// not parse, so a loader defect cannot make a good file look bad.
func Verify(path, wantSHA string, size int64) error {
	_, err := readVerified(path, wantSHA, size)
	return err
}

// readVerified reads at most size+1 bytes of path and refuses them unless they are at most
// size bytes with sha256 wantSHA.
func readVerified(path, wantSHA string, size int64) ([]byte, error) {
	const fetch = "fetch it with go run ./cmd/eval-locomo -fetch"
	f, err := os.Open(path) // #nosec G304 -- operator-supplied path
	if err != nil {
		return nil, fmt.Errorf("data file: %w; want sha256 %s, %s", err, wantSHA, fetch) // the error names path
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, size+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if int64(len(data)) > size {
		return nil, fmt.Errorf("%s is over %d bytes; want sha256 %s, %s", path, size, wantSHA, fetch)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != wantSHA {
		return nil, fmt.Errorf("%s has sha256 %s; want %s, %s", path, got, wantSHA, fetch)
	}
	return data, nil
}

// Load reads the LoCoMo file at path, at most size+1 bytes. It refuses the file unless it is
// at most size bytes and its sha256 is wantSHA, then parses the same bytes and returns its
// conversations and the counts of what it read.
func Load(path, wantSHA string, size int64) ([]Conversation, Stats, error) {
	data, err := readVerified(path, wantSHA, size)
	if err != nil {
		return nil, Stats{}, err
	}
	var samples []rawSample
	if err := json.Unmarshal(data, &samples); err != nil {
		return nil, Stats{}, fmt.Errorf("parse %s: %w", path, err)
	}
	var st Stats
	convs := make([]Conversation, 0, len(samples))
	for _, s := range samples {
		c, err := parse(s, &st)
		if err != nil {
			return nil, Stats{}, fmt.Errorf("parse %s: %w", path, err)
		}
		convs = append(convs, c)
	}
	st.Conversations = len(convs)
	return convs, st, nil
}

// parse turns one sample into a conversation and adds its counts to st.
func parse(s rawSample, st *Stats) (Conversation, error) {
	c := Conversation{ID: s.SampleID}
	turnsByN, dateByN, err := sessionKeys(c.ID, s.Conversation)
	if err != nil {
		return Conversation{}, err
	}
	for n := range dateByN {
		if _, ok := turnsByN[n]; !ok {
			st.DanglingDates++ // describes no turns; its value is never read
		}
	}
	if len(turnsByN) == 0 {
		return Conversation{}, fmt.Errorf("conversation %s has no session", c.ID)
	}
	seen := map[string]bool{}
	for _, n := range slices.Sorted(maps.Keys(turnsByN)) {
		rawDate, ok := dateByN[n]
		if !ok {
			return Conversation{}, fmt.Errorf("conversation %s: key session_%d has no session_%d_date_time", c.ID, n, n)
		}
		sess, err := readSession(c.ID, n, rawDate, turnsByN[n], seen, st)
		if err != nil {
			return Conversation{}, err
		}
		c.Sessions = append(c.Sessions, sess)
	}
	slices.SortStableFunc(c.Sessions, func(a, b Session) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.N, b.N))
	})
	if err := readQuestions(&c, s.QA, seen, st); err != nil {
		return Conversation{}, err
	}
	return c, nil
}

// sessionKeys collects the session_<n> and session_<n>_date_time values of a conversation by n.
// Keys are visited in sorted order so one file always gives the same error, and two keys that
// parse to the same n (session_01 and session_1) are refused rather than left to map order.
func sessionKeys(id string, conv map[string]json.RawMessage) (turnsByN, dateByN map[int]json.RawMessage, err error) {
	turnsByN = map[int]json.RawMessage{}
	dateByN = map[int]json.RawMessage{}
	keyOf := map[string]string{} // "<kind><n>" -> the first key that parsed to it
	for _, k := range slices.Sorted(maps.Keys(conv)) {
		m, dest, kind := sessionKey.FindStringSubmatch(k), turnsByN, "t"
		if m == nil {
			m, dest, kind = dateKey.FindStringSubmatch(k), dateByN, "d"
		}
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, nil, fmt.Errorf("conversation %s: key %s: %w", id, k, err)
		}
		if first, dup := keyOf[kind+strconv.Itoa(n)]; dup {
			return nil, nil, fmt.Errorf("conversation %s: keys %s and %s are the same session number", id, first, k)
		}
		keyOf[kind+strconv.Itoa(n)] = k
		dest[n] = conv[k]
	}
	return turnsByN, dateByN, nil
}

// readSession reads session n of conversation id: its date, then its turns, refusing a dia_id
// already in seen. It adds the session's counts to st.
func readSession(id string, n int, rawDate, rawTurns json.RawMessage, seen map[string]bool, st *Stats) (Session, error) {
	var date string
	if err := json.Unmarshal(rawDate, &date); err != nil {
		return Session{}, fmt.Errorf("conversation %s: key session_%d_date_time: %w", id, n, err)
	}
	at, err := time.Parse(dateLayout, date)
	if err != nil {
		return Session{}, fmt.Errorf("conversation %s: key session_%d_date_time: %w", id, n, err)
	}
	var raw []rawTurn
	if err := json.Unmarshal(rawTurns, &raw); err != nil {
		return Session{}, fmt.Errorf("conversation %s: key session_%d: %w", id, n, err)
	}
	sess := Session{N: n, At: at, Turns: make([]Turn, 0, len(raw))}
	for _, t := range raw {
		if seen[t.DiaID] {
			return Session{}, fmt.Errorf("conversation %s: key session_%d: dia_id %s seen twice", id, n, t.DiaID)
		}
		seen[t.DiaID] = true
		content := t.Speaker + " said, \"" + t.Text + "\""
		if t.BlipCaption != nil {
			content += " and shared " + *t.BlipCaption
			st.Captioned++
		}
		sess.Turns = append(sess.Turns, Turn{ID: t.DiaID, Content: content})
	}
	st.Sessions++
	st.Turns += len(sess.Turns)
	return sess, nil
}

// readQuestions appends the scored questions of qa to c and adds their counts to st.
func readQuestions(c *Conversation, qa []rawQA, seen map[string]bool, st *Stats) error {
	for i, q := range qa {
		st.Questions++
		if q.Category == 5 {
			st.Category5++ // adversarial: skipped before its evidence is read
			continue
		}
		if q.Category < 1 || q.Category > 4 {
			return fmt.Errorf("conversation %s: qa item %d has category %d, want 1 to 5", c.ID, i, q.Category)
		}
		st.Category1To4++
		ev := evidence(q.Evidence, seen, st)
		if len(ev) == 0 {
			st.NoEvidence++
			continue
		}
		st.Scored++
		c.Questions = append(c.Questions, Question{Text: q.Question, Category: q.Category, Evidence: ev})
	}
	return nil
}

// evidence normalises one question's evidence entries against the conversation's turn ids
// and counts repairs and drops in st: split on ';' and whitespace, drop a colon right after
// the leading D, drop leading zeros of the turn number, keep each matching id once.
func evidence(entries []string, turns map[string]bool, st *Stats) []string {
	var out []string
	for _, e := range entries {
		for _, id := range strings.FieldsFunc(e, func(r rune) bool { return r == ';' || unicode.IsSpace(r) }) {
			fixed := id
			if strings.HasPrefix(fixed, "D:") {
				fixed = "D" + fixed[2:]
			}
			if sess, num, ok := strings.Cut(fixed, ":"); ok {
				if trimmed := strings.TrimLeft(num, "0"); trimmed != num {
					fixed = sess + ":" + cmp.Or(trimmed, "0")
				}
			}
			if !turns[fixed] {
				st.Dropped++
				continue
			}
			if fixed != id {
				st.Repaired++
			}
			if !slices.Contains(out, fixed) {
				out = append(out, fixed)
			}
		}
	}
	return out
}
