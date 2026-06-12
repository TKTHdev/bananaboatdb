# BananaboatDB

BananaboatDB is a work-in-progress educational database engine written in **Go**.

It is a port of [AyeAyeDB](../AyeAyeDB) (originally written in C# / .NET 8), which in
turn follows the SimpleDB architecture from Edward Sciore's *Database Design and
Implementation*. The port is being done bottom-up, layer by layer:

| Layer | Package | Status |
|-------|---------|--------|
| Block file I/O | `file` | in progress |
| Write-ahead log | `log` | todo |
| Buffer pool | `buffer` | todo |
| Concurrency control | `concurrency` | todo |
| Transactions + recovery + checkpoints | `tx` | todo |
| Record manager | `record` | todo |
| Metadata catalog | `metadata` | todo |
| Scans + predicates | `query` | todo |
| SQL parser | `parse` | todo |
| Query/update planner | `plan` | todo |
| `SimpleDB` facade | `bananaboatdb` | todo |

## Design notes

- **Idiomatic Go errors** — operations that can fail return `(T, error)`; the C#
  exceptions become sentinel/typed errors (`ErrBufferAbort`, `ErrLockAbort`,
  `BadSyntaxError`).
- **On-disk format** matches AyeAyeDB: little-endian primitives, ASCII null-terminated
  strings, 4-byte length-prefixed byte arrays.

## Out of scope (for now)

The JDBC-style client API and the network demo client/server from AyeAyeDB are deferred
until the core engine is complete.

## Running tests

```sh
go test ./...
```
