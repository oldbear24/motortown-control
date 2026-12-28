# Coolify

1. Create a resource from the public repository `https://github.com/oldbear24/motortown-control`, build pack **Dockerfile**,
   location `/deploy/Dockerfile`, base directory `/`, port `8090`.
2. Set the domain with `https://`. Traefik obtains the certificate.
3. Add a persistent volume with the destination `/app/pb_data`. **Without it, every deployment deletes all data.**
4. Environment variables:

   | Name | Value |
   |---|---|
   | `APP_PUBLIC_URL` | `https://your-domain` |
   | `APP_TRUSTED_PROXY_HEADER` | `X-Forwarded-For` |
   | `APP_ENCRYPTION_KEY` | output of `openssl rand -hex 32`, marked as secret |
   | `APP_BACKUP_CRON` | `0 3 * * *` |
   | `APP_ALLOW_REGISTRATION` | `true` until your account exists, then `false` |

5. Deploy. The image has its own health check. Leave the number of replicas at one, and turn off rolling updates: two
   processes must not use the same database.
6. Open the domain, create your account and organization, turn registration off and deploy again.

To check live updates, open the map in two browsers: a change in one must appear in the other within two seconds. If it does
not, a proxy in front of Traefik buffers `/api/realtime`.

These steps follow Coolify's documentation. They have not been run on a Coolify server yet; the container itself is tested in CI.
