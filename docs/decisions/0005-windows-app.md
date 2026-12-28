# 0005 – A Windows app that works without a server

**Status:** accepted, 2026-12-28 (requested by the project owner). Replaces the tray agent.

- The app is one program with a window (Wails, using the WebView2 component of Windows). The interface shares its components with
  the website. The window talks to the program inside the process; no network port is opened for it.
- **Local first:** every sample goes into a SQLite database on the PC. Trips and roads are calculated there with the same code as on
  the server (`internal/shared/drive`). An account is never required.
- **Uploading later:** the local database is also the queue. The current drive is sent first, older ones follow. Servers accept
  drives as old as their track retention (30 days by default). Drives that one organization received are not sent to another one.
- **Signing in through the browser:** the app opens the website, which returns a single-use pairing code to a port on 127.0.0.1. A
  random value in the request makes sure that the answer belongs to it. The app never handles passwords or Discord logins.
- The app shows the live state of the organization through two read-only endpoints for agents. They return what the user sees on the
  shared map anyway. The specification allowed agents no reads at all; this is the only exception.
- An app never sends data to a server with an older upload schema, because the server would refuse it. It keeps the drives instead.
