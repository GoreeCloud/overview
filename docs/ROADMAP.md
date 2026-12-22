# Roadmap

Internal document revision: rev.4. Last edited: 2026-12-22T17:45:25Z.

| Phase | Goal | Status |
| --- | --- | --- |
| 1 Foundation | API, normalized records, connector contract, first screen, access control, stored history | In progress. Access control is missing |
| 2 First sources | GitHub, NetBird, AdGuard Home, Cloudflare Pages, containers | GitHub repositories and server health |
| 3 Unified view | Timeline, search across sources, history, relationships | A basic list of recent changes only |
| 4 GoreeCloud platform | Mesh, Identity, Open Sync, Wardveil, GoreeShield, GC UI, Monitor, Metrics, Containers | GC UI tokens only |
| 5 Clients | Installable web app, Android, Linux, terminal, MCP | Not started |
| 6 Release | Security review, recovery test, packaging, release approval | Not started |

Codi is GoreeCloud's language for services. Overview stays in Go until Codi passes its Phase 4 gate, because Codi 0.0.3 has no networking or threads.

Every phase keeps source systems read-only. A release also needs every applicable GoreeCloud platform integration to work and be tested.
