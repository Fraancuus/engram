package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval/locomo"
)

const teiURL = "http://example.test:8080"

// fixtureStrings are the turn, question, answer and caption strings of tiny.json that no
// output may print.
var fixtureStrings = []string{
	"Hi Ben!", "Hello Ana, how was the hike?", "The trail was muddy but fun.",
	"I bought new boots yesterday.", "My sister moved to Lisbon.", "What a bright kite.",
	"I flew it at the beach.", "Next time I will come too.", "a photo of a red kite",
	"What did Ana and Ben talk about first?", "In which year did Ana hike?",
	"Where did Ben's sister move?", "Where did Ana's sister move?", "Why does Ben like his boots?",
	"What did Ana share with Ben?", "Where did Ben fly the kite?", "the hike", "Lisbon", "Porto",
	"comfort", "at the beach",
}

// fixture returns tiny.json's bytes and a pin for them with no URL: its sha256 and size,
// computed from the bytes, and the counts Load finds in it, so the self-check passes.
func fixture(t *testing.T) ([]byte, pin) {
	t.Helper()
	path := filepath.Join("..", "..", "eval", "locomo", "testdata", "tiny.json")
	data, err := os.ReadFile(path) // #nosec G304 -- test fixture path
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	p := pin{sha256: hex.EncodeToString(sum[:]), size: int64(len(data))}
	if _, p.want, err = locomo.Load(path, p.sha256, p.size); err != nil {
		t.Fatal(err)
	}
	return data, p
}

// dataDir returns a new temporary data directory holding data as locomo10.json.
func dataDir(t *testing.T, data []byte) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "locomo10.json"), data, 0o600); err != nil { // #nosec G703 -- test temp path
		t.Fatal(err)
	}
	return dir
}

// noEmbedder fails the test if the command constructs an embedder.
func noEmbedder(t *testing.T) func(string) engram.Embedder {
	return func(string) engram.Embedder {
		t.Error("the command constructed an embedder")
		return nil
	}
}

// server serves body with status and counts the requests it receives.
func server(t *testing.T, status int, body []byte) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

// spiralEmbedder returns, for the i-th of n sorted texts, the 3-dim golden-angle point that
// eval/locomo's fixtureVectors checks apart, padded with zeros to 384: padding changes no
// cosine. err, when set, fails every call.
type spiralEmbedder struct {
	index map[string]int
	err   error
}

func newSpiralEmbedder(t *testing.T, p pin, dir string) *spiralEmbedder {
	t.Helper()
	convs, _, err := locomo.Load(filepath.Join(dir, "locomo10.json"), p.sha256, p.size)
	if err != nil {
		t.Fatal(err)
	}
	e := &spiralEmbedder{index: map[string]int{}}
	for i, text := range locomo.Texts(convs) {
		e.index[text] = i
	}
	return e
}

func (e *spiralEmbedder) Embed(_ context.Context, text string) (engram.Vector, error) {
	if e.err != nil {
		return nil, e.err
	}
	i, ok := e.index[text]
	if !ok {
		return nil, errors.New("text not in the fixture")
	}
	n := float64(len(e.index))
	z := 1 - (2*float64(i)+1)/n
	r, phi := math.Sqrt(1-z*z), float64(i)*math.Pi*(3-math.Sqrt(5))
	v := make(engram.Vector, locomo.Dim)
	v[0], v[1], v[2] = float32(r*math.Cos(phi)), float32(r*math.Sin(phi)), float32(z)
	return v, nil
}

// noTemp fails the test if dir holds a temporary file of the command.
func noTemp(t *testing.T, dir string) {
	t.Helper()
	if tmp, _ := filepath.Glob(filepath.Join(dir, "eval-locomo-*.tmp")); len(tmp) > 0 {
		t.Errorf("temporary files left: %v", tmp)
	}
}

func TestFlags(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"-fetch", "-embed"}, {"-k", "10"}, {"embed"}, {"-embed", "x"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			srv, requests := server(t, http.StatusOK, nil)
			_, p := fixture(t)
			p.url = srv.URL
			dir := t.TempDir()
			var out, errb bytes.Buffer
			if code := run(append(args, "-dir", dir), &out, &errb, p, teiURL, noEmbedder(t)); code != 2 {
				t.Errorf("exit %d, want 2; stderr %q", code, errb.String())
			}
			if args[0] == "embed" || args[len(args)-1] == "x" {
				if want := fmt.Sprintf("unexpected argument %q", args[len(args)-1]); !strings.Contains(errb.String(), want) {
					t.Errorf("stderr %q does not say %s", errb.String(), want)
				}
			}
			if n := requests.Load(); n != 0 {
				t.Errorf("%d requests, want none", n)
			}
			if entries, _ := os.ReadDir(dir); len(entries) > 0 || out.Len() > 0 {
				t.Errorf("wrote %d files and stdout %q, want nothing", len(entries), out.String())
			}
		})
	}
	t.Run("-h", func(t *testing.T) {
		t.Parallel()
		_, p := fixture(t)
		var out, errb bytes.Buffer
		if code := run([]string{"-h"}, &out, &errb, p, teiURL, noEmbedder(t)); code != 2 {
			t.Errorf("exit %d, want 2", code)
		}
		var names []string
		for _, m := range regexp.MustCompile(`(?m)^  -(\w+)`).FindAllStringSubmatch(errb.String(), -1) {
			names = append(names, m[1])
		}
		if want := []string{"dir", "embed", "fetch"}; !slices.Equal(names, want) {
			t.Errorf("flags %q, want exactly %q:\n%s", names, want, errb.String())
		}
	})
}

func TestFetchAcceptsPinnedBytes(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	srv, requests := server(t, http.StatusOK, data)
	p.url = srv.URL + "/data/locomo10.json"
	dir := t.TempDir()
	path := filepath.Join(dir, "locomo10.json")
	var out, errb bytes.Buffer
	if code := run([]string{"-fetch", "-dir", dir}, &out, &errb, p, teiURL, noEmbedder(t)); code != 0 {
		t.Fatalf("exit %d, want 0; stderr %q", code, errb.String())
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) { // #nosec G304 -- test temp path
		t.Errorf("kept %d bytes (%v), want the %d served", len(got), err, len(data))
	}
	noTemp(t, dir)
	if !strings.Contains(errb.String(), path) {
		t.Errorf("stderr %q does not name %s", errb.String(), path)
	}

	errb.Reset()
	if code := run([]string{"-fetch", "-dir", dir}, &out, &errb, p, teiURL, noEmbedder(t)); code != 0 {
		t.Fatalf("second -fetch: exit %d, want 0; stderr %q", code, errb.String())
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("%d requests after the second -fetch, want 1", n)
	}
	if !strings.Contains(errb.String(), path) {
		t.Errorf("second -fetch: stderr %q does not name %s", errb.String(), path)
	}
}

func TestFetchRefusesWrongBytes(t *testing.T) {
	t.Parallel()
	data, _ := fixture(t)
	changed := slices.Clone(data)
	changed[len(changed)/2] ^= 1
	longer := append(slices.Clone(data), '\n')
	longerSum := sha256.Sum256(longer)
	for _, tc := range []struct {
		name   string
		status int
		body   []byte
		pinSHA string   // the sha256 to pin instead of the fixture's, when set
		parts  []string // beyond the URL
	}{
		{"wrong bytes", http.StatusOK, changed, "", []string{"sha256"}},
		// The longer body's own sha256 is pinned, so only the size check can refuse it.
		{"one byte too many", http.StatusOK, longer, hex.EncodeToString(longerSum[:]), []string{fmt.Sprintf("got %d bytes", len(data)+1), fmt.Sprintf("want %d bytes", len(data))}},
		{"status 404", http.StatusNotFound, nil, "", []string{"404"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv, _ := server(t, tc.status, tc.body)
			_, p := fixture(t)
			if tc.pinSHA != "" {
				p.sha256 = tc.pinSHA
			}
			p.url = srv.URL + "/data/locomo10.json"
			dir := t.TempDir()
			var out, errb bytes.Buffer
			if code := run([]string{"-fetch", "-dir", dir}, &out, &errb, p, teiURL, noEmbedder(t)); code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			parts := append([]string{p.url}, tc.parts...)
			if tc.status == http.StatusOK {
				parts = append(parts, p.sha256)
			}
			for _, part := range parts {
				if !strings.Contains(errb.String(), part) {
					t.Errorf("stderr %q does not name %q", errb.String(), part)
				}
			}
			if entries, _ := os.ReadDir(dir); len(entries) > 0 {
				t.Errorf("%d files left in the data directory, want none", len(entries))
			}
		})
	}
}

// A file with the pinned size and sha256 that the loader cannot parse is still a valid
// download: -fetch keeps it and makes no request.
func TestFetchKeepsUnparsableButPinnedFile(t *testing.T) {
	t.Parallel()
	data := []byte("not json at all")
	sum := sha256.Sum256(data)
	srv, requests := server(t, http.StatusOK, data)
	p := pin{url: srv.URL, sha256: hex.EncodeToString(sum[:]), size: int64(len(data))}
	dir := dataDir(t, data)
	var out, errb bytes.Buffer
	if code := run([]string{"-fetch", "-dir", dir}, &out, &errb, p, teiURL, noEmbedder(t)); code != 0 {
		t.Fatalf("exit %d, want 0; stderr %q", code, errb.String())
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("%d requests, want none", n)
	}
	if path := filepath.Join(dir, "locomo10.json"); !strings.Contains(errb.String(), path) {
		t.Errorf("stderr %q does not name %s", errb.String(), path)
	}
}

// Not parallel: it sets the environment variable os.UserCacheDir reads.
func TestFetchDefaultDir(t *testing.T) {
	cache := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("LocalAppData", cache)
	case "darwin", "ios":
		t.Setenv("HOME", cache)
	default:
		t.Setenv("XDG_CACHE_HOME", cache)
	}
	base, err := os.UserCacheDir()
	if err != nil || !strings.HasPrefix(base, cache) {
		t.Fatalf("os.UserCacheDir() = %q, %v; want it under %s", base, err, cache)
	}
	data, p := fixture(t)
	srv, _ := server(t, http.StatusOK, data)
	p.url = srv.URL + "/data/locomo10.json"
	var out, errb bytes.Buffer
	if code := run([]string{"-fetch"}, &out, &errb, p, teiURL, noEmbedder(t)); code != 0 {
		t.Fatalf("exit %d, want 0; stderr %q", code, errb.String())
	}
	path := filepath.Join(base, "engram", "locomo", "locomo10.json")
	if _, err := os.Stat(path); err != nil {
		t.Errorf("no file at %s: %v", path, err)
	}
	if !strings.Contains(errb.String(), path) {
		t.Errorf("stderr %q does not name %s", errb.String(), path)
	}
}

func TestSelfCheckRefusesMismatch(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	got := p.want
	p.want.Dropped++
	var out, errb bytes.Buffer
	if code := run([]string{"-embed", "-dir", dataDir(t, data)}, &out, &errb, p, teiURL, noEmbedder(t)); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	for _, part := range []string{"loader defect", "nothing was scored", "nothing should be published",
		fmt.Sprintf("%+v", p.want), fmt.Sprintf("%+v", got)} {
		if !strings.Contains(errb.String(), part) {
			t.Errorf("stderr %q does not say %q", errb.String(), part)
		}
	}
}

func TestRunRefusesBadData(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	changed := slices.Clone(data)
	changed[len(changed)/2] ^= 1
	edited := dataDir(t, changed)
	for _, tc := range []struct {
		name, dir string
		parts     []string
	}{
		{"no data file", t.TempDir(), []string{"go run ./cmd/eval-locomo -fetch"}},
		{"edited data file", edited, []string{filepath.Join(edited, "locomo10.json"), p.sha256, "go run ./cmd/eval-locomo -fetch"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out, errb bytes.Buffer
			if code := run([]string{"-dir", tc.dir}, &out, &errb, p, teiURL, noEmbedder(t)); code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			for _, part := range tc.parts {
				if !strings.Contains(errb.String(), part) {
					t.Errorf("stderr %q does not name %q", errb.String(), part)
				}
			}
		})
	}
}

func TestRunWithoutCacheNamesEmbed(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	var out, errb bytes.Buffer
	if code := run([]string{"-dir", dataDir(t, data)}, &out, &errb, p, teiURL, noEmbedder(t)); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(errb.String(), "go run ./cmd/eval-locomo -embed") || out.Len() > 0 {
		t.Errorf("stdout %q, stderr %q; want no report and go run ./cmd/eval-locomo -embed named", out.String(), errb.String())
	}
}

func TestEmbedThenRun(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	dir := dataDir(t, data)
	emb := newSpiralEmbedder(t, p, dir)
	var gotURL string
	newEmbedder := func(url string) engram.Embedder { gotURL = url; return emb }
	var out, errb bytes.Buffer
	if code := run([]string{"-embed", "-dir", dir}, &out, &errb, p, teiURL, newEmbedder); code != 0 {
		t.Fatalf("-embed: exit %d, want 0; stderr %q", code, errb.String())
	}
	stderr := errb.String()
	lines := strings.Split(stderr, "\n")
	if gotURL != teiURL || !strings.Contains(lines[0], "14 texts") || !strings.Contains(lines[0], teiURL) {
		t.Errorf("embedder built for %q; first stderr line %q, want the count of texts (14) and %s", gotURL, lines[0], teiURL)
	}
	if !strings.Contains(stderr, "embedded 14 of 14") || strings.Index(stderr, "embedded ") < len(lines[0]) {
		t.Errorf("stderr %q, want progress after the first line", stderr)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "vectors.json")) // #nosec G304 -- test temp path
	if err != nil {
		t.Fatal(err)
	}
	var c locomo.Cache
	if err := json.Unmarshal(raw, &c); err != nil || c.Header != (locomo.Header{DataSHA256: p.sha256, Model: "BAAI/bge-small-en-v1.5", Dim: 384}) {
		t.Errorf("cache header %+v (%v), want the pin's sha256, BAAI/bge-small-en-v1.5 and 384", c.Header, err)
	}
	noTemp(t, dir)

	errb.Reset()
	if code := run([]string{"-dir", dir}, &out, &errb, p, teiURL, noEmbedder(t)); code != 0 {
		t.Fatalf("run: exit %d, want 0; stderr %q", code, errb.String())
	}
	if !strings.HasPrefix(out.String(), "external check: LoCoMo (not gated, not part of the CI baseline)\n") {
		t.Errorf("stdout does not start with the title:\n%s", out.String())
	}
	for _, s := range fixtureStrings {
		for name, b := range map[string][]byte{"stdout": out.Bytes(), "stderr": []byte(stderr + errb.String()), "vectors.json": raw} {
			if bytes.Contains(b, []byte(s)) {
				t.Errorf("%s holds fixture text %q", name, s)
			}
		}
	}
}

func TestEmbedSidecarDown(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	dir := dataDir(t, data)
	emb := newSpiralEmbedder(t, p, dir)
	emb.err = errors.New("connection refused")
	var out, errb bytes.Buffer
	if code := run([]string{"-embed", "-dir", dir}, &out, &errb, p, teiURL, func(string) engram.Embedder { return emb }); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	for _, part := range []string{teiURL, "docker compose up -d --wait tei"} {
		if !strings.Contains(errb.String(), part) {
			t.Errorf("stderr %q does not name %q", errb.String(), part)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "vectors.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("vectors.json exists after a failed -embed (%v)", err)
	}
	noTemp(t, dir)
}
