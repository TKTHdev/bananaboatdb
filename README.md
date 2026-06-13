# BananaboatDB

BananaboatDB is a work-in-progress educational database engine written in **Go**.

It is a port of [AyeAyeDB](../AyeAyeDB) (originally written in C# / .NET 8), which in
turn follows the SimpleDB architecture from Edward Sciore's *Database Design and
Implementation*. The port is being done bottom-up, layer by layer:

| Layer | Package | Status |
|-------|---------|--------|
| Block file I/O | `file` | done |
| Write-ahead log | `log` | done |
| Buffer pool (7 replacement policies) | `buffer` | done |
| Concurrency control (wait-die, wound-wait) | `concurrency` | done |
| Transactions + recovery + checkpoints | `tx` | done |
| Record manager | `record` | done |
| Scans + predicates (`=`, `<>`/`!=`, `<`, `<=`, `>`, `>=`; incl. `TableScan`) | `query` | done |
| Metadata catalog | `metadata` | done |
| SQL parser | `parse` | done |
| Query/update planner | `plan` | done |
| `SimpleDB` facade | `bananaboatdb` | done |

> **Package ordering note:** unlike the C# namespaces, two groups had to merge to
> keep Go's import graph acyclic. `TableScan` lives in `query` (not `record`) so
> the scan interface, predicates, and concrete scans form one package; and the
> recovery manager + log records live with `Transaction` in `tx`. The `query`
> package is built before `metadata` (which depends on `TableScan`).

## Design notes

- **Idiomatic Go errors** — operations that can fail return `(T, error)`; the C#
  exceptions become sentinel/typed errors (`ErrBufferAbort`, `ErrLockAbort`,
  `BadSyntaxError`).
- **On-disk format** matches AyeAyeDB: little-endian primitives, ASCII null-terminated
  strings, 4-byte length-prefixed byte arrays.

## SQL notes

- **`WHERE` predicates** support the comparison operators `=`, `<>` (also spelled
  `!=`), `<`, `<=`, `>`, `>=`. Terms are combined with `AND` only; `OR`, `NOT`,
  and parentheses are not yet supported. Ordering operators rely on same-type
  values (no implicit int/string coercion).

## Out of scope (for now)

The JDBC-style client API and the network demo client/server from AyeAyeDB are deferred
until the core engine is complete.

## Running tests

```sh
go test ./...
```
