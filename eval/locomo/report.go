package locomo

import (
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
	"strings"
	"text/tabwriter"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval"
)

// caption is the report's second line, so a pasted header keeps the disclaimer.
const caption = "With every turn typed episodic, the type-aware arm differs from the uniform arm only by its rate constant (2 days against 14). This table shows what forgetting changes on text this project did not generate. It does not test whether type-aware decay beats uniform decay."

// label is an arm's name in every table: the third arm always carries "(episodic only)".
func label(name string) string {
	if name == engram.DecayTypeAware {
		return name + " (episodic only)"
	}
	return name
}

func meanStd(xs []float64) string {
	s := eval.Aggregate(xs)
	return fmt.Sprintf("%.3f±%.3f", s.Mean, s.Std)
}

// errWriter keeps the first write error and drops later writes, so WriteTable can report it once.
type errWriter struct {
	w   io.Writer
	err error
}

func (e *errWriter) Write(b []byte) (int, error) {
	if e.err != nil {
		return 0, e.err
	}
	n, err := e.w.Write(b)
	e.err = err
	return n, err
}

// goamd64 returns the GOAMD64 level this binary was built with, or "n/a" when the build records
// none (another architecture). The header prints it because at v3 the compiler fuses the
// multiply-add of the cosine, so a similarity near a threshold can differ on the same vectors.
func goamd64() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "GOAMD64" {
				return s.Value
			}
		}
	}
	return "n/a"
}

// WriteTable prints the external check's report: the header lines, the arm table, the
// merged-evidence line, the age table and the per-conversation table. It returns the first
// error the writer gave, so a cut-off report is never mistaken for a whole one.
func WriteTable(out io.Writer, r *Results) error {
	w := &errWriter{w: out}
	p := func(format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
	st := r.Stats
	p("external check: LoCoMo (not gated, not part of the CI baseline)\n%s\n", caption)
	p("data: locomo10.json sha256 %s\n", r.Header.DataSHA256)
	p("vectors: model %s, dim %d, cache sha256 %s\n", r.Header.Model, r.Header.Dim, r.CacheSHA256)
	p("k %d, rerank none; every turn typed episodic; questions asked after the last session; GOARCH %s, GOAMD64 %s, %s\n",
		K, runtime.GOARCH, goamd64(), runtime.Version())
	p("conversations %d, sessions %d, turns %d (%d with a caption); date keys with no session skipped %d\n",
		st.Conversations, st.Sessions, st.Turns, st.Captioned, st.DanglingDates)
	p("questions %d: category 5 skipped %d, categories 1 to 4 %d, no evidence %d, scored %d; evidence ids repaired %d, dropped %d\n",
		st.Questions, st.Category5, st.Category1To4, st.NoEvidence, st.Scored, st.Repaired, st.Dropped)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(tw, "\narm\tprecision@%d\trecall@%d\tndcg@%d\tmrr\twritten\tmerged\tpruned\tpresent\n", K, K, K)
	var merged []string
	evidenceTurns := 0 // the same in every arm: it counts the questions' evidence, not the store
	for _, c := range r.Arms[arms[0].name] {
		evidenceTurns += c.EvidenceTurns
	}
	for _, am := range arms {
		var prec, rec, ndcg, mrr []float64
		var written, mergedTurns, present, mergedEvidence int
		for _, c := range r.Arms[am.name] {
			prec, rec = append(prec, c.Precision), append(rec, c.Recall)
			ndcg, mrr = append(ndcg, c.NDCG), append(mrr, c.MRR)
			written, mergedTurns, present = written+c.Written, mergedTurns+c.Merged, present+c.Present
			mergedEvidence += c.EvidenceMerged
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%d\t%d\t%d\t%d\n", label(am.name),
			meanStd(prec), meanStd(rec), meanStd(ndcg), meanStd(mrr), written, mergedTurns, written-present, present)
		merged = append(merged, fmt.Sprintf("%s %d", label(am.name), mergedEvidence))
	}
	_ = tw.Flush() // w keeps the first error; WriteTable returns it

	p("\nevidence turns with no memory of their own (merged at write): %s, of %d\n", strings.Join(merged, ", "), evidenceTurns)

	p("\nrecall@%d of evidence by age when asked (pooled; each pair weighs 1/n, n the evidence turns of its question)\n", K)
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprint(tw, "arm\tage<=9d\t9d<age<=63d\tage>63d\n")
	for _, am := range arms {
		var hit, weight [3]float64
		var pairs [3]int
		for _, c := range r.Arms[am.name] {
			for b := range 3 {
				hit[b], weight[b], pairs[b] = hit[b]+c.AgeHit[b], weight[b]+c.AgeWeight[b], pairs[b]+c.AgePairs[b]
			}
		}
		_, _ = fmt.Fprint(tw, label(am.name))
		for b := range 3 {
			figure := "n/a"
			if weight[b] > 0 {
				figure = fmt.Sprintf("%.6f", hit[b]/weight[b]) // six decimals: P2 is judged on the printed figure
			}
			_, _ = fmt.Fprintf(tw, "\t%s (%d pairs)", figure, pairs[b])
		}
		_, _ = fmt.Fprintln(tw)
	}
	_ = tw.Flush()

	p("\nper conversation\n")
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprint(tw, "conversation\tarm\tturns\tturns<=30d\tturns<=82d\tpresent\tmerged\trecall@5\n")
	for i, ci := range r.Conversations {
		for _, am := range arms {
			c := r.Arms[am.name][i]
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%d\t%d\t%.3f\n", ci.ID, label(am.name),
				ci.Turns, ci.Within30, ci.Within82, c.Present, c.Merged, c.Recall)
		}
	}
	_ = tw.Flush()
	return w.err
}
