package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/mock"
)

func TestDoForgetDispatches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		mode  string
		check func(*mock.FakeStore) bool
	}{
		{"soft", func(s *mock.FakeStore) bool { return len(s.Forgot) == 1 && s.Forgot[0] == "id1" }},
		{"hard", func(s *mock.FakeStore) bool { return len(s.Deleted) == 1 && s.Deleted[0] == "id1" }},
		{"pin", func(s *mock.FakeStore) bool { return len(s.PinnedIDs) == 1 && s.PinnedIDs[0] == "id1" }},
		{"supersede", func(s *mock.FakeStore) bool {
			return len(s.Superseded) == 1 && len(s.Superseded[0]) == 1 && s.Superseded[0][0] == "id1"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			t.Parallel()
			st := &mock.FakeStore{}
			h := testHandlers(&mock.FakeEmbedder{}, st)
			out, err := h.doForget(context.Background(), ForgetInput{ID: "id1", Mode: tt.mode})
			if err != nil {
				t.Fatalf("doForget(%s): %v", tt.mode, err)
			}
			if !out.OK {
				t.Errorf("doForget(%s) ok = false", tt.mode)
			}
			if !tt.check(st) {
				t.Errorf("doForget(%s) did not dispatch to the right store op", tt.mode)
			}
		})
	}
}

func TestDoForgetValidation(t *testing.T) {
	t.Parallel()
	st := &mock.FakeStore{}
	h := testHandlers(&mock.FakeEmbedder{}, st)
	if _, err := h.doForget(context.Background(), ForgetInput{ID: "id1", Mode: "nuke"}); err == nil {
		t.Error("want error for invalid mode")
	}
	if _, err := h.doForget(context.Background(), ForgetInput{ID: "  ", Mode: "soft"}); err == nil {
		t.Error("want error for blank id")
	}
	if len(st.Forgot)+len(st.Deleted) != 0 {
		t.Error("no store op should run on invalid input")
	}
}

func TestDoForgetNotFoundIsLegible(t *testing.T) {
	t.Parallel()
	st := &mock.FakeStore{DeleteErr: engram.ErrNotFound}
	h := testHandlers(&mock.FakeEmbedder{}, st)
	_, err := h.doForget(context.Background(), ForgetInput{ID: "missing", Mode: "hard"})
	if !errors.Is(err, engram.ErrNotFound) {
		t.Errorf("doForget(hard, missing) = %v, want wrapped ErrNotFound", err)
	}
}

func TestDoForgetStoreErrorSanitized(t *testing.T) {
	t.Parallel()
	st := &mock.FakeStore{SetForgottenErr: errors.New("db-internal-xyz")}
	h := testHandlers(&mock.FakeEmbedder{}, st)
	_, err := h.doForget(context.Background(), ForgetInput{ID: "id1", Mode: "soft"})
	if err == nil {
		t.Fatal("want error when the store fails")
	}
	if strings.Contains(err.Error(), "db-internal-xyz") {
		t.Errorf("leaks internal detail: %q", err.Error())
	}
}

func TestDoForgetSoftNotFound(t *testing.T) {
	t.Parallel()
	st := &mock.FakeStore{SetForgottenErr: engram.ErrNotFound}
	h := testHandlers(&mock.FakeEmbedder{}, st)
	_, err := h.doForget(context.Background(), ForgetInput{ID: "missing", Mode: "soft"})
	if !errors.Is(err, engram.ErrNotFound) {
		t.Errorf("doForget(soft, missing) = %v, want wrapped ErrNotFound", err)
	}
}

func TestDoForgetInvalidModeEchoCapped(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, value, quoted string }{
		{"long ascii", strings.Repeat("x", maxContentBytes), `"` + strings.Repeat("x", 32) + `"`},
		{"multi-byte", strings.Repeat("語", 40), `"` + strings.Repeat("語", 32) + `"`},
		{"short wrong value", "nuke", `"nuke"`},
		{"invalid bytes", strings.Repeat("\xff", 40), `"` + strings.Repeat(`\xff`, 32) + `"`},
		{"bidi override", "a\u202eb", `"a\u202eb"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := &mock.FakeStore{}
			_, err := testHandlers(&mock.FakeEmbedder{}, st).doForget(context.Background(), ForgetInput{ID: "id1", Mode: tt.value})
			want := "invalid mode " + tt.quoted + ": want soft, hard, pin, or supersede"
			if err == nil || err.Error() != want {
				t.Fatalf("err = %.80v, want %q", err, want)
			}
			if len(st.Forgot)+len(st.PinnedIDs)+len(st.Deleted)+len(st.Superseded) != 0 {
				t.Error("an invalid mode reached the store")
			}
		})
	}
}

func TestDoForgetNotFoundHidesStoreText(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("i", maxEntityBytes)
	tests := []struct {
		name string
		in   ForgetInput
		st   *mock.FakeStore
		want string
	}{
		{"pin, store wording dropped", ForgetInput{ID: "missing", Mode: "pin"},
			&mock.FakeStore{PinErr: fmt.Errorf("pin %q: %w", "missing", engram.ErrNotFound)}, // as the Neo4j store wraps it
			`forget "missing": memory not found`},
		{"hard, id at its bound", ForgetInput{ID: long, Mode: "hard"},
			&mock.FakeStore{DeleteErr: fmt.Errorf("delete %q: %w", long, engram.ErrNotFound)},
			`forget "` + long + `": memory not found`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := testHandlers(&mock.FakeEmbedder{}, tt.st).doForget(context.Background(), tt.in)
			if !errors.Is(err, engram.ErrNotFound) {
				t.Fatalf("err = %v, want it to match engram.ErrNotFound", err)
			}
			if err.Error() != tt.want {
				t.Errorf("err = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}
