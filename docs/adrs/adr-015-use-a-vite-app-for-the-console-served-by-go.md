# ADR-015: Use a Vite App for the Console, Served by Go

## Status

Accepted

## Date

2026-10-30

## Decision

The console is a Vite React single-page app, built to static files and embedded in the Go registry binary. One image serves the API and the console.

### Sign-in

The Go server handles login before the console loads, and the browser never holds a token.

1. With no session, the server redirects to the identity provider.
2. The provider redirects back with a one-time code.
3. The server swaps the code for tokens, checks the ID token and maps the claims (ADR-012).
4. The server sets an httpOnly session cookie and serves the app.
5. The app calls `/api/...` with that cookie, and `/api/me` tells it the user's name and roles.

One exception: for an issuer whose file sets `id_token_hint`, sign-out sends the stored ID token to the issuer in the redirect's query string, so it passes through the browser once (AURO-134).

A pasted link survives sign-in: the server keeps the original URL through the login and returns the user there. It accepts relative paths only, so a crafted link can't redirect someone to another site.

Sessions are stored in Postgres. The console needs this login for the demo, so it is built in Sprint 1, ahead of U-001.

### Libraries

TanStack Router, TanStack Query and TanStack Table, with Orval-generated hooks. Tests use Vitest, Testing Library and Playwright. Biome handles linting and formatting.

## Overrides

- Ticket U-001: Next.js, and login in Sprint 3.
- Architecture sections 3 and 13: Next.js.

## Rationale

Next.js would ship a Node runtime and a large dependency tree into each client's cluster, which is more to patch and a larger SBOM. Self-hosting is also its second-class path. Serving the app from Go gives one image with no Node runtime. Keeping tokens out of the browser matters because this console approves decisions about people, and JavaScript can't read an httpOnly cookie.

## Consequences

- Identity is handled once, in Go.
- There is no server-side rendering. A dashboard behind sign-in doesn't need it.
- Console changes are released with the registry.
- Local development needs Vite's dev server to proxy to Go, so the cookie works.

## Alternatives Considered

- Next.js: rejected for the reasons above.
- TanStack Start: rejected for now, because what it adds needs a Node server. We revisit it if the console needs server-side logic that doesn't belong in Go.
- Login in the browser: rejected, because a token in the browser can be stolen by any script on the page.
