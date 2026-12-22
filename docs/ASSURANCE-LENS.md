# Signature capability: Assurance Lens

Offline source foundation. Fixed seven-capability catalog, explicit missing
observations, 24-hour review window relative to the nominated caller clock,
separate reported source maturity and freshness state. No live provider
adapter, network listener, data store or operational control.

    gc-overview assurance EXPECTED_INPUT_SHA256 AS_OF_UTC < reviewed.json

Input is one bounded UTF-8 JSON object with schema 1 and observations array.
Each row contains exactly capability, reported_stage, observed_at and
evidence_sha256. See tests for fictional examples. Retain raw input digest
independently. Use exact UTC seconds (YYYY-MM-DDTHH:MM:SSZ); no future
observation admitted. Stage is a caller-reported classification, not a
validated upstream result. Missing rows stay missing; stale is never hidden.
Evidence digests are references, not evidence verification. No composite
readiness score, signed provenance, authenticated clock, production grant
or live integration claim. No arbitrary user text, identifiers, tokens,
paths or payloads in the projection. Use only explicitly authorized
review data; stdin can block if caller never closes it. Bounded bytes,
not a wall-clock deadline. Integrations with UI, Mesh, Identity, Open Sync,
Wardveil and GoreeShield are required-unqualified. No public deployment.

Local verification: offline Go standard library only, go test -race ./...,
go vet ./..., go build ./..., and formatting check. No third-party modules.

## Assurance Delta — evidence comparison

    gc-overview assurance-delta PRIOR_SHA256 CURRENT_SHA256 PRIOR_AS_OF CURRENT_AS_OF < pair.json

The pair is an exact JSON object with only prior and current members, each
holding a complete Assurance Lens input object. The separate pins cover
the exact nested object bytes from opening to closing brace, not surrounding
wrapper whitespace. The wrapper is bounded to 2*16KiB+256 bytes. Review clocks
must advance strictly; identical retained input objects are allowed to show
aging. Compare reported stages and evidence references independently, flag
timestamp regression, same-time conflict, disappearance and missing/stale
evidence. All reported stage/reference changes and newly appearing observations
require review. No ordering of maturity stages is inferred. A refresh may
reuse a digest and is not proof of new evidence. No raw evidence digests,
identifiers or paths in Delta output. Exit 0 indicates successful comparison,
not review clearance. No authenticated source, clock, history, underlying
evidence or production authorization. No collector, persistence or live data.

CI uses existing pinned checkout/setup-go action revisions and read-only
contents permission; no persisted checkout credentials or module fetching
during Go commands. Hosted toolchain acquisition is separate. Source
verification does not qualify production admission or platform integrations.

## Assurance Brief — private review handoff

    gc-overview assurance-brief PRIOR_SHA256 CURRENT_SHA256 PRIOR_AS_OF CURRENT_AS_OF < pair.json

Reuses the exact same pair validation as Delta before any output is emitted.
Produces deterministic UTF-8 Markdown with semantic headings and plain-text
review reasons, not an HTML app or verified GoreeCloud UI implementation.
Preserves every simultaneous review reason and all seven catalog entries,
omits digest references and caller pins, and explicitly states every
unqualified assurance predicate. Even zero comparison review conditions
does not establish release clearance. Output contains no arbitrary notes
or remote URLs. Intended for authorized owner-local review; the output
may reveal development status and must not be published indiscriminately.
No persisted export, telemetry, network operation or new grant. The caller
owns file redirection and retention; no claim of atomic file publication.

## Assurance Trail — bounded checkpoint review

    gc-overview assurance-trail EXPECTED_TRAIL_SHA256 < trail.json

The independently retained digest covers the exact UTF-8 wrapper bytes,
including the ordered checkpoint membership and nominated clocks. Wrapper
schema is exactly {"schema":1,"checkpoints":[...]}; each checkpoint has
exactly as_of, input_sha256 and input (a complete Lens input object).
Each nested digest covers the exact nested object bytes. Two to eight
checkpoints, strictly advancing UTC clocks, 16KiB per Lens input and
133120 bytes total. No claim of independent custody of each nested pin
beyond the independently retained wrapper digest. Preserve the exact
bundle; never replace an expected digest just to pass a check.

Reuse validated Lens projections and Delta's adjacent comparison. Each
capability has ordered checkpoint observations and independent review
reasons. Compare a present observation with all earlier present
observations to flag timestamp regression or same-time disagreement
across missing intervals. Reappearance after a gap is explicit. Earlier
review conditions remain visible even when endpoints match. Counts mean
review conditions observed in the submitted checkpoints, not current
unresolved incidents. No claim of history completeness, authenticated
sources, clocks, provenance or underlying evidence. Does not discover
omitted snapshots, establish continuous availability or grant production
authorization. Output omits pins and evidence references; caller owns
private retention. No live data, network, persistence or new dependencies.
