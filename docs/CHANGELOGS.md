# Changelogs

Internal document revision: rev.7. Last edited: 2026-12-24T12:28:24Z.

No version has been released.

## Unreleased

### 2026-12-24

- Added what is needed to run the Go and the Codi version side by side for 30 days: a comparison every hour, and locked-down services. See [Thirty days side by side](TRIAL.md).

### 2026-12-23

- Added the dashboard service in Codi, beside the Go version. Both give the same answers in every comparison. See [The version in Codi](CODI.md).

### 2026-12-22

- Added server health from Server Tools reports, with `--servers FOLDER`.
- CI now opens the dashboard in Chromium, Firefox and WebKit on every change.
- The dashboard now follows the device when it switches between light and dark, unless you chose a theme.
- Added a list of recent changes, and saved history with `--data FOLDER`.
- A restart no longer reads GitHub again before the normal 15 minutes have passed, if saved history is used.
- Ran the GitHub source against GitHub for the first time. It read 69 public repositories in full.
- Protected `main`: changes need a pull request, and force pushes and deletion are blocked.
- Added the first dashboard, `gc-overview serve`, with sample data, source states, search and sorting.
- Added the connector contract and an isolated collector with time limits, back-off and stale-data handling.
- Added two read-only sources: public GitHub repositories and a reviewed Assurance Lens file.
- CI now uses Go 1.27.5 instead of 1.27.4, and current pinned releases of its two actions.
- Building now needs Go 1.24 or later instead of 1.23.

### 2026-12-11

- Added the offline Assurance Lens, Delta, Brief and Trail commands. See [Assurance Lens](ASSURANCE-LENS.md).
