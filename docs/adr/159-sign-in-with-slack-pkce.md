# 159. Sign in with Slack (OAuth PKCE)

Date: 2026-11-29

## Status

Accepted

## Context

Every install path ended with the person copying a user token (`xoxp-…`)
from Slack into a terminal or a form. In Claude Desktop and Cowork an
agent can do everything else, but must never touch that token, so the
copy stayed manual and error-prone (Bot token pasted instead of User
token). Slack made PKCE generally available in March 2026: an app with
`oauth_config.pkce_enabled` is a public client that exchanges the code
without a client secret, treats `http://localhost` redirects as desktop
redirects, allows user scopes only, and issues rotating tokens (12-hour
access token; refresh tokens expire after 30 days).

## Decision

- Two sign-in manifests (`slack-app-manifest.signin.yaml`,
  `slack-app-manifest.signin.readonly.yaml`): the scopes of the token
  manifests, PKCE on, redirect `http://localhost/slk-mcp/callback` saved
  without a port (Slack matches any port), token rotation on.
- `SLACK_CLIENT_ID` turns sign-in on for the primary workspace when no
  user token is set. The Client ID is public; it is the only value the
  person supplies, so an agent may handle it.
- `internal/auth`:
  - login: a one-shot callback server on 127.0.0.1 and ::1 (same port),
    the consent page in the system browser with S256 challenge and a
    random state, and the code exchange with the verifier;
  - refresh with the Client ID alone, 2 minutes before expiry; the new
    refresh token replaces the old one;
  - storage in the system credential store (macOS Keychain, Windows
    Credential Manager, Secret Service) through go-keyring, with a 0600
    file fallback for machines without one;
  - a token source: the MCP server opens the browser sign-in on first use
    and answers "approve in the browser, then ask again"; headless runs
    never open a browser and point to `slk-mcp login`.
- The configuration carries a placeholder token, and an HTTP transport
  swaps in the live token wherever the code puts a token: the
  Authorization header, a `token` form field (slack-go sends it so for
  many methods) or the query. Code written for a static token is
  unchanged. The transport refuses to send a request it cannot fill.
- `slk-mcp login` / `logout` for terminals; the desktop extension form
  gains *Slack app Client ID* and makes the token field optional.
- Tests: Slack's documented PKCE vector; a full simulated browser
  sign-in against a fake Slack (verifier checked, no client secret);
  denied consent; forged state; refresh and dead refresh tokens; the
  transport on header, form and query; manifests in step with the scope
  lists the sign-in requests.

## Consequences

- Desktop and Cowork installs copy nothing secret: create the app, paste
  the Client ID, click Allow once.
- `pkce_enabled` cannot be switched off without Slack support; it only
  affects the app made from the sign-in manifest.
- After 30 days without use the refresh token expires and the person
  approves again.
- The live flow against Slack is verified by a person's first sign-in;
  the automated tests cover it against a fake Slack.
