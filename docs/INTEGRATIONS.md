# Integrations

Internal document revision: rev.5. Last edited: 2026-12-24T05:09:07Z.

| System | Status |
| --- | --- |
| GC UI | Partial. Uses an unmodified copy of the design tokens from [gc-ui](https://github.com/GoreeCloud/gc-ui) commit `00de723b3c4db33db5439b4cf03770ece02f7517` (MIT). A test detects edits. The components themselves are not used yet |
| Mesh | Not connected. The GitHub source connects directly until Mesh offers a tested read-only connector |
| Identity | Not connected. This is why the dashboard is limited to one computer. Identity's sign-in rules and engine are tested, but it is not deployed and has no accounts yet. The web sign-in code that Overview would reuse is still inside GoreeShield |
| Open Sync | Not connected. Only the theme choice is saved, in the browser |
| Wardveil | Not connected |
| GoreeShield | Not connected. Overview collects no usage data |
| GitHub | Development. Public repository list only, no sign-in. Keeps name, link, last push, open item count, main language and archived state |
| Server Tools | Development. Reads its private report files, checked against version `9080e94`. Uses its warning levels |
| Headless | Not used. It only opens its own built-in page, so it cannot test this one yet. Playwright covers the gap |
| Codi | Development. The service also exists in Codi, built with version 0.0.20. It runs nowhere yet |
| Assurance Lens | Development. Reads one local file |

Overview itself contains no third-party Go or JavaScript packages. Its browser tests use Playwright (`playwright-core` 1.64.1, Apache-2.0), locked by checksum.
