# Dashboard

Internal document revision: rev.4. Last edited: 2026-12-22T17:45:25Z.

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
| `--servers FOLDER` | The report files that GoreeCloud Server Tools writes on this computer. See [Servers](#servers) |
| `--assurance FILE --assurance-sha256 DIGEST` | One reviewed [Assurance Lens](ASSURANCE-LENS.md) file, checked against a digest you kept separately |
| `--data FOLDER` | Nothing from outside. Keeps results and changes in this folder between restarts |
| `--port NUMBER` | Nothing. Changes the port from 8790 |

`--sample` cannot be combined with a real source or a data folder.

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

## Servers

`--servers FOLDER` shows each server's memory and disk use, how many containers run or are stopped, and how many services have failed. Overview only reads files that [Server Tools](https://github.com/GoreeCloud/server-tools) already writes. It has no connection to Docker or to any server, so it cannot start, stop or change anything.

| Shown as | When |
| --- | --- |
| Needs attention | Disk at 80% or more, memory above 85%, a failed service, a container that is restarting or dead, or Docker not answering |
| Unknown | No report for 30 minutes, container and service numbers older than 2 hours, or something could not be checked |
| OK | Everything above was checked and is fine |

- An old report never shows its numbers, only when it arrived.
- Stopped containers are counted but are not a problem by themselves.
- Reports have no container or service names, so Overview cannot say which one failed.
- Memory and disk use change constantly, so they are not listed as changes. A change of status is.
- Files must be private to your account. Links and shared files are refused.
- Server Tools checks signatures. Overview does not, and trusts the folder.

## Recent changes and saved history

Overview compares each read with the one before and lists what was added, removed or changed. The first read is the starting point, so it lists nothing. An incomplete read never counts as a removal.

Without `--data`, everything is forgotten when Overview stops. With it:

- Each source has one file. It holds the last result and up to 1,000 changes from the last 90 days. The page shows the newest 100 for each source.
- The folder must be private to your account (mode 700). Overview creates it if needed. Only one Overview can use it at a time.
- A save replaces the whole file in one step, so a crash or power cut leaves the old or the new version.
- When a source refuses access, its file is deleted. Copies in your backups are not.
- A damaged file, one from another version, or one for a different GitHub account stops Overview from starting. The file is left as it is.
- The files are not encrypted. Use an encrypted disk if that matters.

**Back up:** copy the `.json` files at any time. **Restore:** stop Overview, put the files back in the folder, and start it again. **Start over:** stop Overview and move the source's file away.

## Add a connector

Implement `observation.Connector`: `Describe` returns the declaration and `Collect` reads the source. `Collect` must not change anything at the source. Return `ErrDenied` when access is refused, because that removes earlier data. Add tests for refused data, access failures and interrupted reads.

## Check the page in a browser

You need Node.js 20 or later. The first two commands download a test tool and the browser.

```
cd tests/browser
npm ci --ignore-scripts
node node_modules/playwright-core/cli.js install chromium
go build -o gc-overview ../../cmd/gc-overview
node check.mjs ./gc-overview chromium
```

CI also runs it with `firefox` and `webkit`. The tool is only used for testing and is not part of Overview.

## Security limits

- It listens on `127.0.0.1` only, and this cannot be changed. Other people signed in to the same computer can open it, including any server numbers you show.
- It answers only `GET` and `HEAD`, checks the address used, and refuses requests from other websites.
- There is no sign-in because GoreeCloud Identity is not connected yet. Do not put it behind a public proxy.
- It holds no credentials. A future source that needs one requires its own review first.
