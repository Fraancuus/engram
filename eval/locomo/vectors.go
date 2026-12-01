package locomo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/Fraancuus/engram"
)

// Model and Dim are what the cache header declares for the real run. The sidecar does not
// attest them: Model is this code's statement of what the compose file serves.
const (
	Model = "BAAI/bge-small-en-v1.5"
	Dim   = 384
)

// embedHint ends every error that a rebuilt cache fixes.
const embedHint = "rebuild it with go run ./cmd/eval-locomo -embed"

// Header says which data and which model a cache was built from.
type Header struct {
	DataSHA256 string `json:"data_sha256"`
	Model      string `json:"model"`
	Dim        int    `json:"dim"`
}

// Cache maps the lowercase hex sha256 of each embedded text, exactly as embedded, to its
// vector. It holds no benchmark text.
type Cache struct {
	Header  Header                   `json:"header"`
	Vectors map[string]engram.Vector `json:"vectors"`
	SHA256  string                   `json:"-"` // of the cache file, set by ReadCache
}

// key is the cache key of a text: the lowercase hex sha256 of its bytes.
func key(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// Texts returns every text a run embeds, distinct and sorted: each turn's content and each
// scored question's text.
func Texts(convs []Conversation) []string {
	set := map[string]bool{}
	for _, c := range convs {
		for _, s := range c.Sessions {
			for _, t := range s.Turns {
				set[t.Content] = true
			}
		}
		for _, q := range c.Questions {
			set[q.Text] = true
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// Embed embeds texts in order, one per call to e, and returns them as a cache under h, keyed by
// the sha256 of each text. It writes a progress line to progress every 500 texts and after the
// last. A vector whose length is not h.Dim is an error. An error names the text's index, never
// the text.
func Embed(ctx context.Context, e engram.Embedder, h Header, texts []string, progress io.Writer) (*Cache, error) {
	c := &Cache{Header: h, Vectors: make(map[string]engram.Vector, len(texts))}
	for i, text := range texts {
		v, err := e.Embed(ctx, text)
		if err != nil {
			return nil, fmt.Errorf("embed text index %d of %d: %w", i, len(texts), err)
		}
		if len(v) != h.Dim {
			return nil, fmt.Errorf("embed text index %d of %d: got a %d-dim vector, want %d", i, len(texts), len(v), h.Dim)
		}
		c.Vectors[key(text)] = v
		if n := i + 1; n%500 == 0 || n == len(texts) {
			_, _ = fmt.Fprintf(progress, "embedded %d of %d\n", n, len(texts))
		}
	}
	return c, nil
}

// WriteCache writes c to path through a temporary file in the same directory.
func WriteCache(path string, c *Cache) error {
	data, err := json.Marshal(c) // map keys come out sorted, so the same vectors give the same file
	if err != nil {
		return fmt.Errorf("encode vector cache: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "eval-locomo-*.tmp")
	if err != nil {
		return fmt.Errorf("write vector cache %s: %w", path, err)
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("write vector cache %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("write vector cache %s: %w", path, err)
	}
	return nil
}

// ReadCache reads the cache at path and refuses it unless its header equals want.
func ReadCache(path string, want Header) (*Cache, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- operator-supplied path
	if err != nil {
		return nil, fmt.Errorf("read vector cache %s: %w; %s", path, err, embedHint)
	}
	var c Cache
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse vector cache %s: %w; %s", path, err, embedHint)
	}
	for _, f := range []struct{ name, got, want string }{
		{"data_sha256", c.Header.DataSHA256, want.DataSHA256},
		{"model", c.Header.Model, want.Model},
		{"dim", strconv.Itoa(c.Header.Dim), strconv.Itoa(want.Dim)},
	} {
		if f.got != f.want {
			return nil, fmt.Errorf("vector cache %s: header %s is %q, want %q; %s", path, f.name, f.got, f.want, embedHint)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(c.Vectors)) {
		if len(c.Vectors[k]) != want.Dim {
			return nil, fmt.Errorf("vector cache %s: vector %s is %d-dim, want %d; %s", path, k, len(c.Vectors[k]), want.Dim, embedHint)
		}
	}
	c.SHA256 = key(string(data))
	return &c, nil
}
