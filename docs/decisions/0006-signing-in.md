# 0006 – First administrator, administrators and Discord

**Status:** accepted, 2026-12-28 (requested by the project owner)

- **First start:** like PocketBase, the server writes a one-time setup link into its log until an administrator exists. Unlike
  PocketBase, it never opens a browser, and the link leads to our own page. It creates the administrator and an ordinary profile
  with the same password. The code changes at every start and is compared in constant time.
- **Administrators on the normal login page:** if no ordinary account matches, the page tries the administrator login and exchanges
  it for the administrator's ordinary profile. The browser keeps only the ordinary token.
- **Discord** uses PocketBase's OAuth2 support and is configured through the environment. New accounts take name and e-mail from
  Discord only. `APP_DISCORD_SIGNUP=false` limits new accounts to people with an invitation.
- If somebody signs in with Discord and an account with the same confirmed e-mail address exists, that account is used. PocketBase
  then replaces its password for safety, because the address was never confirmed before. Connecting Discord on the profile page
  keeps the password.
