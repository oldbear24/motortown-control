# Deployment

## Compose

Follow the README. The image is `ghcr.io/oldbear24/motortown-control`; set `FLEET_VERSION=0.1.0` in `.env` to stay on one version
instead of `latest`. To build from a local copy instead: `FLEET_SOURCE=.. docker compose up -d --build` inside `deploy/`. All settings are explained in
[.env.example](../.env.example).

Data is in the volume `motortown-fleet_data`, mounted at `/app/pb_data`. The process runs as user 65532. If you use a
directory instead of a volume, for example on Unraid, give it to that user first: `chown -R 65532:65532 /mnt/user/appdata/motortown`.

Instead of opening registration, you can create the first account on the command line:

```sh
docker compose exec fleet /app/server create-user you@example.com "Your name"
```

If somebody forgets their password, set a new one:

```sh
docker compose exec fleet /app/server reset-password you@example.com
```

## HTTPS

Agents and browsers on other computers need HTTPS.

- **Own domain, nothing else on ports 80 and 443:** set `FLEET_DOMAIN` in `.env`, download `compose.https.yaml` and run
  `docker compose -f compose.yaml -f compose.https.yaml up -d`.
- **Existing reverse proxy:** forward to port 8090, set `APP_PUBLIC_URL` and `APP_TRUSTED_PROXY_HEADER=X-Forwarded-For`, and
  turn response buffering off for `/api/realtime`. If the proxy runs on another host, set `FLEET_BIND` to a private address.
- **Coolify:** use `compose.coolify.yaml`, see [deploy/coolify.md](../deploy/coolify.md).

Set `APP_TRUSTED_PROXY_HEADER` only behind a proxy that sets the header itself. Without it, all visitors share one rate
limit; with it but without a proxy, visitors can evade the limits.

## Administration

The application needs no administrator. To use PocketBase's administration UI at `/_/`:

```sh
docker compose exec fleet /app/server superuser upsert admin@example.com 'a long password'
```

Clear the command from your shell history, and restrict access as described in [security](security.md). Do not change
collections there: the migrations define them. `GET /api/fleet/v1/ops/metrics` shows job failures, database size and the
newest backup to superusers.

## Backup and restore

The server creates a consistent archive every night at 03:00 UTC and keeps seven inside the volume. Copy them elsewhere:

```sh
./scripts/backup.sh /mnt/backups/motortown
```

Keep `.env` as well: stored webhooks cannot be read without the same `APP_ENCRYPTION_KEY`.

Restore into an **empty** volume:

```sh
docker compose down
docker volume create motortown-fleet_restored
docker run --rm -v motortown-fleet_restored:/data -v "$PWD:/backup:ro" alpine \
  sh -c 'unzip -q /backup/motortown-YYYYMMDD-HHMMSS.zip -d /data && chown -R 65532:65532 /data'
```

Then point the `data` volume in `compose.yaml` to it (`name: motortown-fleet_restored`, `external: true`), start and check your
trips. The old volume stays untouched until you delete it. An automated test performs the same steps on every change.

## Updates

Read the changelog, make a backup, then run `docker compose pull && docker compose up -d`. Migrations run at startup. To go back, restore the backup with the old version. Never run two
servers on the same data.
