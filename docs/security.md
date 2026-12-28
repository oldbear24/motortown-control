# Security

## Boundaries

- **Between organizations:** every record has a company. PocketBase rules check membership and role for REST and for every
  realtime subscriber. Independently, a hook rejects a changed company and any relation into another one. Tests try every
  collection and route with a second organization, a guest and an agent token.
- **Roles:** owner, administrator, dispatcher, driver. The pages hide what a role cannot do, but only the server decides.
- **Agents** can use four endpoints. Organization and driver come from the server's records, never from the request. An agent
  has no access to collections, and removing a member revokes their agents in the same transaction.
- **Location:** members see each other's position by design, and the invitation says so before joining. When somebody turns
  sharing off, the server drops the position before storing anything and clears the current one. Earlier tracks remain until
  those trips are deleted. Speed, vehicle and trip totals stay visible.

## Secrets

| Secret | Protection |
|---|---|
| Password | bcrypt by PocketBase, at least 10 characters, 10 attempts per minute and address |
| Pairing code | 100 random bits, 10 minutes, single use, locked after 5 wrong attempts; only a digest is stored |
| Invitation | 256 random bits in the URL fragment, which browsers do not send to servers; 7 days, limited uses, digest only |
| Agent credential | 256 random bits, 90 days, renewed automatically; digest on the server, DPAPI on the PC |
| Discord webhook | AES-256-GCM with `APP_ENCRYPTION_KEY`, bound to its organization; without a key it cannot be saved |

Comparisons are constant-time. Secrets are not logged, and the agent requires HTTPS for every other computer, validates
certificates and follows no redirects.

## Other measures

Strict request schemas and size limits, rate limits per address, user and agent, bounded queues, a content security policy
that allows scripts only from the own origin, formula protection in CSV files, webhook destinations limited to Discord's
hosts, and a read-only container without shell, capabilities or root.

The administration UI at `/_/` can do everything. Limit it with `APP_SUPERUSER_IPS` or block the path in the reverse proxy,
use a long password and turn on MFA. The server never opens that page and prints no setup link.

## Known limits

- Anybody with the invitation link can join until it is used up. Withdraw links that got into the wrong hands.
- The agent cannot tell the game's packets from those of another program on the same PC. A member can falsify their own data.
- PocketBase 0.40 contains `disintegration/imaging`, which can crash on crafted TIFF files; no fix exists. TIFF uploads are
  not accepted, and only administrators can upload images.
- The Windows programs are not signed.
- PocketBase is not at version 1.0. Read its changelog and test a restore before an update.

Please report vulnerabilities through GitHub's private vulnerability reporting instead of a public issue.
