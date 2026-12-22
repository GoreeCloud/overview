# Overview source admission — development gate

On December 22, 2026 the founder approved protecting main and merging pull
requests #1 to #6 in order. Main now accepts changes only through a pull
request, for administrators too. Force pushes and deletion are blocked. No
approving review or passing check is enforced by GitHub yet, so the author
must confirm both.

Before any merge:
- Review the current main and the exact proposed change.
- Confirm that the pinned source workflow passed for the exact commit.
- Check that the merged files are the reviewed files.
- Record the result in the canonical documentation. Stop if evidence is
  missing or main changes at the same time.
- Changes to repository permissions or branch protection need the owner's
  approval.

Production and Anchor admission remain distinct. Mesh is the integration
authority, Identity the authorization authority, Open Sync the application
state authority, Wardveil the security authority, GoreeShield the privacy
authority and GoreeCloud UI the design authority. Their development
contracts are not live acceptance evidence. No auth substitute, state-sync
engine or parallel privacy/security policy here. A direct connector is allowed
only as documented temporary continuity until Mesh offers a qualified one, as
the Overview architecture permits. The GitHub source is the only one today.
Actual authenticated access, source-owned verification, accessibility,
retention, recovery and independent qualification remain required.

Since December 14, 2026 the founder no longer requires a separate independent
reviewer. The author's review must still cover the exact change and be
described as self-review.
