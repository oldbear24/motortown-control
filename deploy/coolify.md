# Coolify

Use [compose.coolify.yaml](compose.coolify.yaml), not `compose.yaml`: that one publishes port 8090 on the server, which fails with
`port is already allocated` if another program uses it, and bypasses Coolify's proxy.

1. Create the resource in one of two ways:
   - **From the public repository** `https://github.com/oldbear24/motortown-control`: build strategy (build pack) **Compose**, base
     directory `/deploy`, Docker Compose location `/compose.coolify.yaml`.
   - **Pasted:** a new Docker Compose resource with the content of the file.
2. Give the service `fleet` the domain `https://your-domain:8090`. The number tells the proxy the internal port. People open
   `https://your-domain`.
3. Environment variables, all optional:

   | Name | Value |
   |---|---|
   | `APP_DISCORD_CLIENT_ID`, `APP_DISCORD_CLIENT_SECRET` | For signing in with Discord, see [deployment](../docs/deployment.md#discord) |
   | `APP_ENCRYPTION_KEY` | For Discord alerts: output of `openssl rand -hex 32` |

4. Deploy and open **Logs**. The server writes a setup link there. Open it to create the administrator, which is also your normal
   account. If the link shows another address, open `https://your-domain/setup` and enter the part after `#`.

The data is in the volume `data`. Do not delete it with the resource, and never run two copies on it. To update, deploy again with
the option to pull the latest image, or set `FLEET_VERSION` to a fixed version.

To check live updates, open the map in two browsers: a change in one must appear in the other within two seconds. If it does not, a
proxy in front of Coolify buffers `/api/realtime`.

These steps follow Coolify's documentation. The file is started in CI, but not on a Coolify server.
