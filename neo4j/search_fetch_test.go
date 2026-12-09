package neo4j

import "testing"

func TestFirstFetch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ k, want int }{
		{1, 50}, {10, 50}, {11, 55}, {100, 500}, {2000, maxFetch}, {2001, maxFetch}, {5000, maxFetch}, {1 << 40, maxFetch},
	} {
		if got := firstFetch(tc.k); got != tc.want {
			t.Errorf("firstFetch(%d) = %d, want %d", tc.k, got, tc.want)
		}
	}
}

func TestNextFetch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		cur, want int
		ok        bool
	}{
		{50, 200, true}, {200, 800, true}, {800, 3200, true}, {3200, maxFetch, true}, {maxFetch, 0, false}, {maxFetch + 1, 0, false},
	} {
		got, ok := nextFetch(tc.cur)
		if got != tc.want || ok != tc.ok {
			t.Errorf("nextFetch(%d) = %d, %v; want %d, %v", tc.cur, got, ok, tc.want, tc.ok)
		}
	}
}

func TestShouldWiden(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                  string
		kept, k, total, fetch int
		want                  bool
	}{
		{"enough rows", 5, 5, 50, 50, false},
		{"short and index full", 3, 5, 50, 50, true},
		{"short but index exhausted", 3, 5, 40, 50, false},
		{"none and index full", 0, 5, 50, 50, true},
		{"at the cap", 3, 5, maxFetch, maxFetch, false},
	} {
		if got := shouldWiden(tc.kept, tc.k, tc.total, tc.fetch); got != tc.want {
			t.Errorf("%s: shouldWiden = %v, want %v", tc.name, got, tc.want)
		}
	}
}
