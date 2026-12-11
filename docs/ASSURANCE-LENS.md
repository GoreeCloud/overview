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
