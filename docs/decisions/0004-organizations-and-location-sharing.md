# 0004 – Self-service organizations, invitations and location sharing

**Status:** accepted, 2026-12-28 (requested by the project owner)

- Any signed-in user can create an organization (the `companies` collection) and becomes its owner.
- Owners and admins invite people with a one-time, expiring link that carries a role. Only the digest of the
  invitation secret is stored. An invited person without an account registers through the link, so open
  registration stays disabled by default.
- All members can see every other member's live driving state and position on the shared map, with the driver's
  name and the age of the data. Other organizations see nothing.
- Each member controls `shareLocation` on their own membership. While it is off, the server does not store
  positions from that member's agents, so nothing can leak through REST, realtime, trips or exports.
- The accept screen tells people what will be shared before they join.
