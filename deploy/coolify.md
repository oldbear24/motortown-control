# Coolify

Use [compose.coolify.yaml](compose.coolify.yaml), not `compose.yaml`: that one publishes port 8090 on the server, which fails with
`port is already allocated` if another program uses it, and bypasses Coolify's proxy.

1. Create the resource in one of two ways:
   - **From the public repository** `https://github.com/oldbear24/motortown-control`: build strategy (build pack) **Compose**, base
     directory `/deploy`, Docker Compose location `/compose.coolify.yaml`.
   - **Pasted:** a new Docker Compose resource with the content of the file.
2. Give the service `fleet` the domain `https://your-domain:8090`. The number tells the proxy the internal port. People open
   `https://your-domain`.
3. Environment variables:

   | Name | Value |
   |---|---|
   | `APP_ALLOW_REGISTRATION` | `true` until your account exists, then `false` |
   | `APP_ENCRYPTION_KEY` | Optional, for Discord alerts: output of `openssl rand -hex 32` |

4. Deploy, open the domain, and create your account and organization. Then set `APP_ALLOW_REGISTRATION` to `false` and deploy again.
   People you invite can still register.

The data is in the volume `data`. Do not delete it with the resource, and never run two copies on it. To update, deploy again with
the option to pull the latest image, or set `FLEET_VERSION` to a fixed version.

To check live updates, open the map in two browsers: a change in one must appear in the other within two seconds. If it does not, a
proxy in front of Coolify buffers `/api/realtime`.

These steps follow Coolify's documentation. The file is started in CI, but not on a Coolify server.
