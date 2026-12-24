# GoreeCloud Overview

**One ecosystem. One view. Complete awareness.**

| Document control | Value |
| --- | --- |
| Internal document revision | rev.3 |
| External document version | 1.1.0 |
| Last edited | 2026-12-24T05:09:07Z |
| Status | In development; nothing released or deployed |

GoreeCloud Overview is a planned private-first, self-hosted, read-only ecosystem observability and intelligence dashboard. It is intended to unify authorized infrastructure health, network and DNS statistics, software development activity, deployment metadata, project progress and notification summaries in a single workspace.

The dashboard will preserve the authority of each source system and enforce read-only access at credential, connector and API boundaries. It will not restart workloads, modify configurations, publish alerts or manage upstream work items. Private deployment information and credentials must never be committed to this public repository.

## Try the dashboard

You need Go 1.24 or later.

```
go run ./cmd/gc-overview serve --sample
```

Open http://localhost:8790 to see invented data. The same service also exists in Codi, see [The version in Codi](docs/CODI.md). See [Dashboard](docs/DASHBOARD.md) for real sources and current limits, and the [roadmap](docs/ROADMAP.md) for what comes next.

## Development direction

- Web and PWA first; native Android and Linux clients planned. All platforms are currently untested.
- Versioned read-only API, bounded provider adapters, source attribution and freshness, search, timeline and historical observations.
- Accessible UI, strict authorization, privacy-preserving data projection and optional intelligence.
- Independent connector, security, recovery and release qualification before production use.

This repository is development source, not a deployed product. Contributions and proposed changes require review; no supported release exists yet.

## License

Original repository source is licensed under Apache-2.0. See [LICENSE](LICENSE). Third-party material retains its applicable licenses. The GC UI design tokens in `internal/web/static` are [MIT-licensed](internal/web/static/GC-UI-LICENSE.txt).

## Assurance Lens (development source foundation)

A bounded offline CLI projects explicitly submitted, digest-pinned evidence observations into seven fixed indicators. See [Assurance Lens](docs/ASSURANCE-LENS.md). The dashboard can also display one of these files.
