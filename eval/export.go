package eval

// Exported for eval/locomo, so that the external check scores with the same definitions.

// PrecisionAt is the fraction of the top k results that are relevant.
func PrecisionAt(ret []string, rel map[string]bool, k int) float64 { return precisionAt(ret, rel, k) }

// RecallAt is the fraction of relevant items found in the top k results.
func RecallAt(ret []string, rel map[string]bool, k int) float64 { return recallAt(ret, rel, k) }

// NDCGAt is binary-gain nDCG over the top k results.
func NDCGAt(ret []string, rel map[string]bool, k int) float64 { return ndcgAt(ret, rel, k) }

// ReciprocalRank is 1/rank of the first relevant result in the top k, or 0.
func ReciprocalRank(ret []string, rel map[string]bool, k int) float64 {
	return reciprocalRank(ret, rel, k)
}

// Aggregate returns the mean and sample (n-1) standard deviation of xs.
func Aggregate(xs []float64) Stats { return aggregate(xs) }

// SweepGrace and SweepHardFloor are the sweep settings every eval arm uses.
const (
	SweepGrace     = sweepGrace
	SweepHardFloor = sweepHardFloor
)
