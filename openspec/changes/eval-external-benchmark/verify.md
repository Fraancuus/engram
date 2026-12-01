# Verification: eval-external-benchmark

## LoCoMo run (tasks 10.2 to 10.5)

Facts of the run:

- Fetch: 2026-11-22, exit 0, sha256 equal to the pin.
- First embed attempt, 2026-11-22: stopped in `Load` (`results/locomo-embed-stop-stderr.txt`, design D4 record). The loader rule was amended in commit b4ae4b8. No arm had run.
- Embed: 2026-12-01, exit 0, 7,405 texts, one per call, `TEI_URL=http://localhost:8080`. Wall time about 2 min 15 s, taken from the file timestamps of the captured stderr; it includes compiling and was not timed directly. Cache sha256 `8f6fd8f4093684471d2c83ea2dcfe115a65497a537c2f1138a9b72066ffe6b5c`.
- `docker compose images tei`: `ghcr.io/huggingface/text-embeddings-inference`, tag `cpu-1.6`, linux/amd64, image id `66db77d7856c`, 914MB.
- Run: 2026-12-01, once, exit 0, wall 11 s, stderr empty. GOARCH amd64, GOAMD64 v1, go1.26.4. Results commit c0f3d38 (`results/locomo-run.txt`).
- The loader self-check passed: the counts in the header equal the expected Stats, including 16 date keys with no session.

Outcome, by the verdict rules of design.md "How the outcome is stated" (no significance test):

| Prediction | Verdict | Figures |
|---|---|---|
| P1 | held | 10 of 10 conversations: `present(none) = written(none)` and `present(type-aware) < present(uniform) < present(none)` in each |
| P2 (a) | held | age over 63 d: uniform 0.049918, type-aware 0.000000, both at most 0.05 |
| P2 (b) | NOT held | 9 d to 63 d: type-aware 0.066413, above 0.05 |
| P2 (c) | held | age up to 9 d: type-aware 0.703304 at least none 0.431044 |
| P2 (d) | held | 9 d to 63 d: uniform 0.614043 at least none 0.554963 |
| P3 | held | 10 of 10 conversations; means 0.523 > 0.262 > 0.094 |
| P4 | held | `merged(none)` = 319, within 287 to 351 |

Reference, not judged: 86 of 1,428 evidence turns merged under none, as the planning simulation found.

P2 (b) is contradicted and is stated as it is. No setting was changed.

P2 (c) and (d) say nothing about type-awareness. Overall: decay costs most of the long-range recall on this benchmark (for evidence older than 63 days, recall@5 is 0.525235 with no decay, 0.049918 with uniform decay and 0.000000 with type-aware decay; overall it is 0.523, 0.262 and 0.094). This is a negative result for forgetting on this kind of question, with these constants and no access between the evidence and the question.
