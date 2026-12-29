# 0008 – The app updates itself

**Status:** accepted, 2026-12-29 (requested by the project owner)

- **Source:** while connected, the app asks its own server, whose image contains the matching app. It therefore never gets newer than the
  server that has to understand it. Without a connection, it asks for the newest published release on GitHub, once a day.
- **Trust:** `update.json` names version, size and SHA-256 of the program and carries an Ed25519 signature of the project. The public key is
  part of the app. A server operator, a stolen server or somebody in the network can therefore not make the app run another program. Only
  later versions are accepted, so an old one with a known problem cannot be brought back.
- **Time:** nothing is loaded or replaced within 2 minutes after the last data of the game. The app restarts by itself only without a visible
  window; otherwise it shows a button. A version that is ready is also installed when the user quits the app.
- **Way:** the new file is stored next to the old one, compared, and started once with `--self-test`. Then the running file is renamed, which
  Windows allows, and the new version starts as soon as the old one has stored everything. If it cannot be started, the old one comes back.
- **Not chosen:** an installer or updater service (needs administrator rights or a second program), and downloads that are only protected by
  HTTPS (every server operator could run programs on the PCs of the members).

The private key is the secret `UPDATE_SIGNING_KEY` of the repository, used only by the release workflow. If it is lost, a new key needs one more
manual download by everybody. If it is stolen, replace it in the same way and withdraw the affected release.

Images that somebody builds without the key contain no `update.json`. Development builds never update themselves.
