package locomo

import (
	"math"
	"testing"
	"time"

	"github.com/Fraancuus/engram/eval"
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
