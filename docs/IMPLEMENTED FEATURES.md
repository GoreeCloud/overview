# Implemented features

Internal document revision: rev.7. Last edited: 2026-12-24T05:09:07Z.

All of this is development source. Nothing is released or deployed.

| Feature | Evidence | Limits |
| --- | --- | --- |
| Dashboard | Go tests for the server. CI opens the page in Chromium, Firefox and WebKit at 320, 375 and 1280 pixels, in light and dark themes. It checks source states, search, sorting, keyboard use, contrast, touch size and a lost connection | Screen readers and real phones are untested. WebKit on Linux is close to Safari, but not the same. There, the security policy blocks inline styles inside WebKit's own menu, which the check excuses |
| Connector contract | Tests that undeclared, malformed and future data is refused | |
| Collector | Tests for crash, hang, denial, back-off, request limits and stale data | |
| Recent changes | Tests for additions, removals, changed values and incomplete reads | Shows what changed between reads, not everything that happened in between |
| Saved history | Tests for restart, damage, wrong version, wrong account, failed saves, deletion after refused access, and restoring a copy elsewhere. The real program was killed 60 times while running and always started again with usable history | Linux only so far. Not encrypted. A real power cut is untested |
| GitHub source | Tests against a local stand-in server. One live read on December 22, 2026 returned 69 public repositories in full, with only declared fields | Failures and request limits were only tested against the stand-in |
| Server health source | Tests for every status, old and missing reports, malformed data, and shared or linked files. The test reports were also accepted by Server Tools' own checks | Run once with real reports from two servers on December 22, 2026; the numbers matched. Counts only, no container names |
| The service in Codi | `tests/codi/compare.py` gives both versions the same input and compares every answer. `overview_test.codi` covers GitHub and sources that misbehave | Ran once with real reports and the real GitHub list. Linux x64 only. See [The version in Codi](CODI.md) |
| Assurance file source | Tests with synthetic files | Stages are reported by the reviewer, not verified |
| Assurance Lens, Delta, Brief and Trail | Existing tests. See [Assurance Lens](ASSURANCE-LENS.md) | Offline commands only |

Tested on Linux x64 only.
