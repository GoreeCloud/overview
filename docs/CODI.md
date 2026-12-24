# The version in Codi

Internal document revision: rev.2. Last edited: 2026-12-24T12:28:24Z.

`overview.codi` is the dashboard service written in [Codi](https://github.com/GoreeCloud/codi), GoreeCloud's own language. It does what `gc-overview serve` in Go does: same page, same API, same options, same saved files. It is meant to run beside the Go version for 30 days, and to take over only if both agree. Neither version is released or deployed.

## Try it

You need a checkout of Codi 0.0.20 or later next to this folder, a C compiler, and OpenSSL 3 on the computer for reading GitHub.

```
(cd ../codi && cargo build --release)
../codi/target/release/codi build overview.codi -o overview
./overview serve --sample
```

The options are those in [Dashboard](DASHBOARD.md). The `assurance` commands for the terminal exist only in the Go version.

## What was compared

`tests/codi/compare.py` starts both versions with the same invented input and compares every answer:

- random and damaged server reports and Assurance files, with old, missing, shared and linked files
- saved history that one version wrote and the other went on with, in every order
- damaged saved files, folders that others can open, and two programs in one folder
- pages, headers, refusals, and command lines that make no sense
- the Codi version killed at random moments while saving

`overview_test.codi` tests the GitHub source against a stand-in, and sources that fail, hang and crash. CI also runs the browser checks with the Codi version.

It also ran once with real input, on December 23, 2026: it showed the reports of two servers as they were, and all 74 public repositories with the same values as GitHub gave directly.

## Where it differs on purpose

| Case | Go | Codi |
| --- | --- | --- |
| A saved value that is empty (`null`), which neither version writes | Shown as 0 | The file is refused as damaged, because nobody measured that 0 |
| An address with hidden dots, such as `/%2e%2e/x` | 404 | 400 |
| A file with the same field twice | The last one counts | Refused |
| Several sources at once | At most 4 are read at the same time | At most 16 |

## The 30 days

How both versions run side by side, how they are compared and what counts as passed is in [Thirty days side by side](TRIAL.md).
