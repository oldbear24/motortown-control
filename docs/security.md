# Security

## Boundaries

- **Between organizations:** every record has a company. PocketBase rules check membership and role for REST and for every
  realtime subscriber. Independently, a hook rejects a changed company and any relation into another one. Tests try every
  collection and route with a second organization, a guest and an agent token.
- **Roles:** owner, administrator, dispatcher, driver. The pages hide what a role cannot do, but only the server decides.
- **The app** (an "agent" for the server) can upload, and read the live state, driven roads and map images that its user sees on the shared map.
  Organization and driver come from the server's records, never from the request. It has no access to collections, and removing a
  member revokes their PCs in the same transaction.
- **Location:** members see each other's position by design, and the invitation says so before joining. When somebody turns
  sharing off, the server drops the position before storing anything and clears the current one. Earlier tracks remain until
  those trips are deleted. Without a position there are no learned speeds, problem places, laps or names of places either. Direction and movement forces are dropped too, because the shape of the way could be drawn from them. The other
  values, such as speed, steering and tyres, stay visible.

## Secrets

| Secret | Protection |
|---|---|
| Password | bcrypt by PocketBase, at least 10 characters, 10 attempts per minute and address |
| Pairing code | 100 random bits, 10 minutes, single use, locked after 5 wrong attempts; only a digest is stored |
| Invitation | 256 random bits in the URL fragment, which browsers do not send to servers; 7 days, limited uses, digest only |
| Agent credential | 256 random bits, 90 days, renewed automatically; digest on the server, DPAPI on the PC |
| Setup link | 100 random bits in the server's log, new at every start, valid until an administrator exists |
| Update signing key | Ed25519; a secret of the GitHub repository that only the release workflow reads. The app contains the public key |
| Discord login | Client secret in the environment and in PocketBase's database, and therefore in backups |
| Web push | The server creates its identity at the first start and keeps it in the database. Addresses and keys of the devices cannot be read through the API |
| Discord webhook | AES-256-GCM with `APP_ENCRYPTION_KEY`, bound to its organization; without a key it cannot be saved |

Comparisons are constant-time. Secrets are not logged, and the agent requires HTTPS for every other computer, validates
certificates and follows no redirects.

## Other measures

Strict request schemas and size limits, rate limits per address, user and agent, bounded queues, a content security policy
that allows scripts only from the own origin, formula protection in CSV files, webhook destinations limited to Discord's
hosts and push services to those of the browser makers, and a read-only container without shell, capabilities or root.

The administration UI at `/_/` can do everything. Limit it with `APP_SUPERUSER_IPS` or block the path in the reverse proxy,
use a long password. The server never opens a browser. Whoever can read the log of a new server can create its administrator.

## Known limits

- Anybody with the invitation link can join until it is used up. Withdraw links that got into the wrong hands.
- Driven roads do not say who drove there or when. A member's roads stay on the map when they leave; an administrator can clear them.
- The app cannot tell the game's packets from those of another program on the same PC. A member can falsify their own data.
- The app installs updates only with the project's signature ([ADR 0008](decisions/0008-automatic-updates.md)). The signing key is a secret of the repository.
- Imported world files are checked strictly: sizes, image types, references and numbers. Their texts are shown as text only.
- Jobs trust the telemetry, which a member can falsify on the own PC. They are a help for playing together, not a proof.
- Notifications travel through the push service of the browser maker (Google, Mozilla, Apple or Microsoft). The text is encrypted for the device
  (RFC 8291), but the service sees the address of the server and the time. The server calls only these services, whatever address a browser reports.
  Signing out ends the notifications of that device.
- Whoever sends the money balance shows it to the organization, and also every single change with what it was probably for. It is off by default.
- Learned speeds are kept by driver, but only the server reads them. They are deleted with the account.
- Navigation sends the position of the vehicle to the own server even if it is hidden from other members. It is used for the answer and not stored.
- Messages on the CB radio reach only members who drive within range and share their position. Every listener has an own copy, as it was heard, and nobody can
  read the copy of somebody else. The channel is no secret: the server sends all channels, and the page shows the chosen one. Messages are deleted after 12 hours
  and are not part of the export. The signal tells a listener roughly how far away the speaker is.
- Organizations can add images to their map. The project does not check whether they are allowed to use them.
- PocketBase 0.40 contains `disintegration/imaging`, which can crash on crafted TIFF files; no fix exists. TIFF uploads are
  not accepted, and only administrators can upload images.
- The Windows programs are not signed.
- PocketBase is not at version 1.0. Read its changelog and test a restore before an update.

Please report vulnerabilities through GitHub's private vulnerability reporting instead of a public issue.
