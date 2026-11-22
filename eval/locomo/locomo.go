// Package locomo is the LoCoMo external check: it loads the pinned benchmark file, reads its
// vector cache, replays each conversation under the eval's three decay models on virtual time,
// and scores recall against the benchmark's evidence labels. It is not gated.
package locomo
