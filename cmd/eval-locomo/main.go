// Command eval-locomo runs the LoCoMo external check: -fetch downloads the pinned data file,
// -embed builds its vector cache through the inference sidecar, and a plain run replays the
// benchmark under the eval's three decay models and prints the report. It is not gated.
package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval/locomo"
	"github.com/Fraancuus/engram/inference"
)

// The files of the data directory.
const (
	dataFile  = "locomo10.json"
	cacheFile = "vectors.json"
)

const (
	dataURL    = "https://raw.githubusercontent.com/snap-research/locomo/3eb6f2c585f5e1699204e3c3bdf7adc5c28cb376/data/locomo10.json"
	dataSHA256 = "79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4"
	dataSize   = 2_805_274
)

// pin names the data file a run accepts and what the loader must find in it.
type pin struct {
	url, sha256 string
	size        int64
	want        locomo.Stats
}

// pinned is the real file: the constants above and the counts design.md D4 expects.
var pinned = pin{url: dataURL, sha256: dataSHA256, size: dataSize, want: locomo.Stats{
	Conversations: 10, Sessions: 272, Turns: 5882, Captioned: 1226, Questions: 1986,
	Category5: 446, Category1To4: 1540, NoEvidence: 4, Scored: 1536, Repaired: 2, Dropped: 3,
	DanglingDates: 16,
}}

func main() {
	teiURL := cmp.Or(os.Getenv("TEI_URL"), "http://localhost:8080")
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, pinned, teiURL, func(url string) engram.Embedder {
		return inference.New(url)
	}))
}

// run is the whole command, with its inputs as parameters so main_test.go can drive it over
// the fixture and an httptest server. teiURL is only printed and passed to newEmbedder.
func run(args []string, stdout, stderr io.Writer, p pin, teiURL string, newEmbedder func(url string) engram.Embedder) int {
	flags := flag.NewFlagSet("eval-locomo", flag.ContinueOnError)
	flags.SetOutput(stderr)
	fetch := flags.Bool("fetch", false, "download and verify the data file, then exit")
	embed := flags.Bool("embed", false, "build the vector cache through the sidecar at TEI_URL, then exit")
	dirFlag := flags.String("dir", "", "data directory (default: engram/locomo in the user cache directory)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "unexpected argument %q\n", flags.Arg(0))
		return 2
	}
	if *fetch && *embed {
		_, _ = fmt.Fprintln(stderr, "-fetch and -embed are mutually exclusive")
		return 2
	}
	dir := *dirFlag
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "find the user cache directory: %v; pass -dir\n", err)
			return 1
		}
		dir = filepath.Join(base, "engram", "locomo")
	}
	var err error
	switch {
	case *fetch:
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		err = doFetch(ctx, stderr, p, dir)
	case *embed:
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		err = doEmbed(ctx, stderr, p, dir, teiURL, newEmbedder)
	default:
		err = doRun(context.Background(), stdout, p, dir)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// load loads the data file and compares what Load counted with the pin's counts.
func load(p pin, dir string) ([]locomo.Conversation, locomo.Stats, error) {
	convs, st, err := locomo.Load(filepath.Join(dir, dataFile), p.sha256, p.size)
	if err != nil {
		return nil, locomo.Stats{}, err
	}
	if st != p.want {
		return nil, locomo.Stats{}, fmt.Errorf("loader defect: the counts differ from the pinned file's, so nothing was scored and nothing should be published\nwant %+v\ngot  %+v", p.want, st)
	}
	return convs, st, nil
}

// doFetch keeps the pinned data file in dir: an accepted file already there, or a download
// that is exactly the pinned size and sha256.
func doFetch(ctx context.Context, stderr io.Writer, p pin, dir string) error {
	path := filepath.Join(dir, dataFile)
	if err := locomo.Verify(path, p.sha256, p.size); err == nil { // size and sha256 only: a loader defect must never cause a second download
		_, _ = fmt.Fprintf(stderr, "%s is already there and verified\n", path)
		return nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return fmt.Errorf("download %s: %w", p.url, err)
	}
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", p.url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP status %s", p.url, resp.Status)
	}
	tmp, err := os.CreateTemp(dir, "eval-locomo-*.tmp")
	if err != nil {
		return fmt.Errorf("download %s: %w", p.url, err)
	}
	h := sha256.New()
	n, cerr := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, p.size+1))
	if err := errors.Join(cerr, tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("download %s: %w", p.url, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); n != p.size || got != p.sha256 {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("download %s: got %d bytes with sha256 %s, want %d bytes with sha256 %s; nothing kept", p.url, n, got, p.size, p.sha256)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("keep %s: %w", path, err)
	}
	_, _ = fmt.Fprintf(stderr, "kept %s\n", path)
	return nil
}

// doEmbed rebuilds the vector cache: one call to the sidecar per distinct text, then one write.
func doEmbed(ctx context.Context, stderr io.Writer, p pin, dir, teiURL string, newEmbedder func(string) engram.Embedder) error {
	convs, _, err := load(p, dir)
	if err != nil {
		return err
	}
	texts := locomo.Texts(convs)
	_, _ = fmt.Fprintf(stderr, "embedding %d texts through TEI_URL=%s, one per call\n", len(texts), teiURL)
	h := locomo.Header{DataSHA256: p.sha256, Model: locomo.Model, Dim: locomo.Dim}
	c, err := locomo.Embed(ctx, newEmbedder(teiURL), h, texts, stderr)
	if err != nil {
		return fmt.Errorf("%w\nis the sidecar up at TEI_URL=%s? start it with docker compose up -d --wait tei; no cache was written", err, teiURL)
	}
	path := filepath.Join(dir, cacheFile)
	if err := locomo.WriteCache(path, c); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stderr, "wrote %s\n", path)
	return nil
}

// doRun replays the benchmark on the cached vectors and prints the report.
func doRun(ctx context.Context, stdout io.Writer, p pin, dir string) error {
	convs, st, err := load(p, dir)
	if err != nil {
		return err
	}
	c, err := locomo.ReadCache(filepath.Join(dir, cacheFile), locomo.Header{DataSHA256: p.sha256, Model: locomo.Model, Dim: locomo.Dim})
	if err != nil {
		return err
	}
	r, err := locomo.Run(ctx, convs, st, c)
	if err != nil {
		return err
	}
	if err := locomo.WriteTable(stdout, r); err != nil {
		return fmt.Errorf("write the report: %w", err)
	}
	return nil
}
