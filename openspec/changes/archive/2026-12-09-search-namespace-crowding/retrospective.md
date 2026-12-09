# Retrospective: search-namespace-crowding

**What went well.** Measuring first gave a crossover (between 40 and 100 neighbours at k=5) instead of
a guess, and showed the polluted store was already hitting the bug. The red test failed for the right
reason (0 of 3).

**What went wrong.** My first probe used the one-hot direction, which the 305 leftover rows of other tests
share, so it measured pollution, not crowding. A random unit direction isolated it. The first Cypher
used a map projection on a property and failed at the first integration run.

**Lessons.** A probe on a shared store needs a direction no other row has. Run the integration suite
before the first commit, not after.

**Follow-ups.** None filed. Latency of a widened query on a very large store is unmeasured.
