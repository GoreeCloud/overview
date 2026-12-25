# Thirty days side by side

Internal document revision: rev.3. Last edited: 2026-12-25T11:19:32Z.

The Go and the Codi version of the dashboard run next to each other on one computer, with the same real sources, for 30 days. Every hour, `trial.codi` compares what they show. The Codi version may take over only if they agree. See [The version in Codi](CODI.md).

## What runs

| Service | What it does |
| --- | --- |
| `overview-trial-go` | The Go version, on port 18801 |
| `overview-trial-codi` | The Codi version, on port 18802 |
| `overview-trial-compare`, every hour | Compares both, and writes one line into a file |

Both answer only on the computer itself. They start with the computer and again after a crash. The system lets them read the program and the reports, and write their own folder. They see nothing else of the home folder and no other disks, and get at most 256 MB of memory and a quarter of one processor each.

## How they are compared

- Everything that the page shows about a source has to be the same: state, items, status, reasons and values.
- They look at GitHub at different moments, so something new can reach one a little earlier. The comparison tries again for up to 40 minutes. Each value has to be the same once within that time, and only a value that never was counts. What begins to differ meanwhile is left to the next comparison.
- A change that one of them listed must be known to the other. A step that came and went between two looks is no difference, if it lasted no longer than an hour.
- The line in the file also says how much memory and processor time each has used.

On December 25, 2026, the comparison itself was corrected, and the 30 days went on. It had read a step of 16 minutes as a missed change, because the end of the list of changes lay between its two halves. Since then it goes by how long a value lasted. That also shows long steps that one version missed, which went unnoticed before.

A second correction on the same day: until then, everything had to be the same in one moment. When many repositories change, that moment may never come, although both versions are right. Now each value is waited for by itself. The first correction also had a mistake: it compared a step with the newest value of the version that saw it, and not with the value that the other one shows.

## Install

Needs Go 1.24 or later, a C compiler, and a built checkout of Codi next to this folder. `REPORTS` is the private folder that Server Tools writes to.

```
REPORTS="$HOME/path/to/reports"
P=~/.local/share/goreecloud/overview-trial; U=~/.config/systemd/user
mkdir -p "$P" "$U"
CGO_ENABLED=0 go build -trimpath -o "$P/gc-overview" ./cmd/gc-overview
../codi/target/release/codi build overview.codi -o "$P/overview"
../codi/target/release/codi build trial.codi -o "$P/trial"
for f in deploy/trial/*; do sed "s|@REPORTS@|$REPORTS|" "$f" > "$U/$(basename "$f")"; done
systemctl --user daemon-reload
systemctl --user enable --now overview-trial-go overview-trial-codi overview-trial-compare.timer
```

Without `loginctl enable-linger`, they only run while you are signed in.

## Look at the result

```
~/.local/share/goreecloud/overview-trial/trial summary ~/.local/state/goreecloud/overview-trial/compare/log
journalctl --user -u overview-trial-go -u overview-trial-codi
```

## Stop and remove

This takes away everything that was installed. The reports and all other services stay as they are.

```
systemctl --user disable --now overview-trial-compare.timer overview-trial-go overview-trial-codi
rm ~/.config/systemd/user/overview-trial-*
rm -r ~/.local/share/goreecloud/overview-trial ~/.local/state/goreecloud/overview-trial
systemctl --user daemon-reload
```

## Passed when

- 30 days have gone by, with at least 23 comparisons on every day that the computer was on.
- No difference stays unexplained. A fault in a version that is fixed on the way starts the 30 days again. A fault in the comparison alone does not.
- Neither version stopped by itself.
