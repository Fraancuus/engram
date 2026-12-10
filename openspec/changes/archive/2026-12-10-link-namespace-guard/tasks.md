## 1. Fix

- [x] 1.1 Red tests: `TestMemStoreLinkSkipsCrossNamespaceTarget`, `TestStoreLinkSkipsTargetInAnotherNamespace` (integration)
- [x] 1.2 `Link` in `neo4j/store.go` and `mock/memstore.go` skips a target in another namespace; comments updated
- [x] 1.3 Stats fixture seeds its legacy cross-namespace edge directly; gates pass
