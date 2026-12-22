# Implemented features

Internal document revision: rev.2. Last edited: 2026-12-22T11:54:55Z.

All of this is development source. Nothing is released or deployed.

| Feature | Evidence | Limits |
| --- | --- | --- |
| Dashboard | Go tests for the server. The page was checked by hand-run scripts in Chromium at 320, 375 and 1280 pixels, in light and dark themes | Other browsers, screen readers and real phones are untested. The browser check is not in CI |
| Connector contract | Tests that undeclared, malformed and future data is refused | |
| Collector | Tests for crash, hang, denial, back-off, request limits and stale data | Memory only, so there is no history |
| GitHub source | Tests against a local stand-in server. One live read on December 22, 2026 returned 69 public repositories in full, with only declared fields | Failures and request limits were only tested against the stand-in |
| Assurance file source | Tests with synthetic files | Stages are reported by the reviewer, not verified |
| Assurance Lens, Delta, Brief and Trail | Existing tests. See [Assurance Lens](ASSURANCE-LENS.md) | Offline commands only |

Tested on Linux x64 only.
