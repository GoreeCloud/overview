# Planned features

Internal document revision: rev.1. Last edited: 2026-12-22T11:42:32Z.

None of this exists yet.

| Priority | Feature | Needs | Done when |
| --- | --- | --- | --- |
| High | Sign-in and per-person access | GoreeCloud Identity | A person without access sees nothing, proven by tests |
| High | History between restarts | A reviewed storage dependency, retention limits | Data survives a restart, old data is removed, and a restore is tested |
| High | Containers and server health | A restricted local collector for GoreeCloud Containers, Metrics or Docker | Attempts to change or run anything are refused by the collector itself |
| Normal | GitHub pull requests, checks and releases | A read-only GitHub App for the higher request limit | The app's own permissions refuse writes |
| Normal | NetBird, AdGuard Home and Cloudflare Pages | Read-only credentials for each | Each source passes scope, outage and redaction tests |
| Normal | Changes since the last visit, and a timeline | History | Events are not repeated or lost across restarts |
| Normal | Browser checks in CI | A pinned browser | The page's behavior is tested on every change |
| Low | Installable web app, Android and Linux apps | Stable API | Tested on real devices |
