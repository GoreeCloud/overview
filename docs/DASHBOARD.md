# Dashboard

Internal document revision: rev.1. Last edited: 2026-12-22T11:42:32Z.

`gc-overview serve` starts a read-only dashboard for this computer. It is development software: not released, not deployed, and without sign-in.

## Try it

```
go run ./cmd/gc-overview serve --sample
```

Open http://localhost:8790. Everything shown is invented and covers every source state.

## Use real sources

Overview reads nothing unless you name it.

| Option | Reads |
| --- | --- |
| `--github ACCOUNT` | The account's public repository list, every 15 minutes, without sign-in. GitHub sees your IP address |
| `--assurance FILE --assurance-sha256 DIGEST` | One reviewed [Assurance Lens](ASSURANCE-LENS.md) file, checked against a digest you kept separately |
| `--port NUMBER` | Nothing. Changes the port from 8790 |

`--sample` cannot be combined with a real source.

## Source states

| Shown as | Meaning |
| --- | --- |
| Waiting | No answer yet |
| Up to date | Read in full, recently |
| Incomplete | Read recently, but not in full |
| Last update failed | The last attempt failed. Earlier data is still recent |
| Out of date | The data is too old to rely on |
| Access refused | Access was refused, so nothing is kept |
| Unavailable | The source failed and there is no earlier data |

An item without a health result is "not assessed". It is never shown as healthy.

## How it works

1. A connector declares every kind of item and every value it reads, and the one website its links may point to.
2. The collector runs each connector with a time limit. A source that fails, hangs or crashes does not affect the others. Repeated failures wait longer, up to an hour, and request limits are respected.
3. A result with anything undeclared, malformed or dated in the future is refused as a whole. The last accepted result stays.
4. `GET /api/v1/overview` returns one consistent view. The page refreshes every 30 seconds.

Results are kept in memory only and are gone when Overview stops.

## Add a connector

Implement `observation.Connector`: `Describe` returns the declaration and `Collect` reads the source. `Collect` must not change anything at the source. Return `ErrDenied` when access is refused, because that removes earlier data. Add tests for refused data, access failures and interrupted reads.

## Security limits

- It listens on `127.0.0.1` only, and this cannot be changed. Other people signed in to the same computer can open it.
- It answers only `GET` and `HEAD`, checks the address used, and refuses requests from other websites.
- There is no sign-in because GoreeCloud Identity is not connected yet. Do not put it behind a public proxy.
- It holds no credentials. A future source that needs one requires its own review first.
