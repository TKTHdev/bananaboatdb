# Working in this repository

BananaboatDB is a bottom-up Go port of the SimpleDB/AyeAyeDB teaching database.
The port proceeds layer by layer (see the progress table in `README.md`).

## Contribution workflow (please follow for every change)

- **One branch + one PR per change.** Never commit directly to `master`. Branch
  off `master` (e.g. `feat/<topic>`, `fix/<topic>`), then open a PR into `master`.
- **Every PR needs a bilingual summary (Japanese + English)** in its description.
  Write the Japanese section first, then an English section, covering: what
  changed, why, and how it was verified.
- **Verify before opening the PR**: `go build ./...`, `go vet ./...`,
  `go test ./...`, and `gofmt -l .` (must be clean).
- Keep commit messages and PR bodies focused on a single logical change.

### PR description template

```
## 概要 (JP)
- 変更内容:
- 背景・理由:
- 検証:

## Summary (EN)
- What changed:
- Why:
- Verification:
```

## Code conventions

- Doc comments start with the identifier they document and are full sentences.
- Return errors rather than panicking; match the surrounding error-handling style.
- Keep the package dependency graph acyclic. Current direction:
  `record` ← `query` ← `index` ← `metadata` ← `plan`. `query` imports only
  `record`; scan/predicate types that would otherwise create cycles live in
  `query` (e.g. `TableScan`), and index-driven scans live in `index`.
- Add interface-satisfaction assertions, e.g. `var _ Index = (*HashIndex)(nil)`.
- Slow/benchmark tests should skip under `testing.Short()`.

## Notes / known limitations

- Types are `int` and `varchar` only — no decimal/float/date.
- `WHERE` supports `=, <>, !=, <, <=, >, >=` combined with `AND` only (no
  `OR`/`NOT`/parens). No aggregates, `GROUP BY`, `ORDER BY`, `DISTINCT`, or joins
  beyond the implicit comma-product.
- Hash indexes (Phase 1) accelerate equality lookups only; range predicates need
  a future B-tree (Phase 2). `CREATE INDEX` backfills existing rows.
- `Open` on an existing but empty directory enters recovery and can panic; pass a
  fresh (non-existent) directory path for a new database.
