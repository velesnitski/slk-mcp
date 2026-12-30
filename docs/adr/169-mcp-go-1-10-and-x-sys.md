# 169. Dependency advisories: mcp-go 1.10, x/sys 0.51

## Status

Accepted

## Date

2026-12-30

## Problem

A dependency scan reported two advisories:

- mcp-go 1.5.0, GO-2026-6911: its HTTP client transports follow redirects
  to other origins with the caller's headers. This server does not build
  that package into the binary; only the integration test uses the client.
- golang.org/x/sys 0.27.0, CVE-2026-39824: an indirect dependency.

## Decision

Upgrade both to their latest releases, each out for more than two weeks:
mcp-go 1.10.0 and x/sys 0.51.0. No code changes were needed. mcp-go now
also requires golang.org/x/time.

## Consequences

- The scan reports no known issues.
- mcp-go's stdio server now refuses a tool call with an error when 100
  calls are already queued. Clients send far fewer at once.
