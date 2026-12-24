# Roadmap

Internal document revision: rev.5. Last edited: 2026-12-24T05:09:07Z.

| Phase | Goal | Status |
| --- | --- | --- |
| 1 Foundation | API, normalized records, connector contract, first screen, access control, stored history | In progress. Access control is missing |
| 2 First sources | GitHub, NetBird, AdGuard Home, Cloudflare Pages, containers | GitHub repositories and server health |
| 3 Unified view | Timeline, search across sources, history, relationships | A basic list of recent changes only |
| 4 GoreeCloud platform | Mesh, Identity, Open Sync, Wardveil, GoreeShield, GC UI, Monitor, Metrics, Containers | GC UI tokens only |
| 5 Clients | Installable web app, Android, Linux, terminal, MCP | Not started |
| 6 Release | Security review, recovery test, packaging, release approval | Not started |

Codi is GoreeCloud's language for services. The service exists in Codi too, and gives the same answers in tests. The Go version stays in charge until both have run side by side for 30 days. That has not started. See [The version in Codi](CODI.md).

Every phase keeps source systems read-only. A release also needs every applicable GoreeCloud platform integration to work and be tested.
