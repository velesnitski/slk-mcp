# 170. Release binaries use a pinned, patched Go

## Status

Accepted

## Date

2026-12-30

## Problem

The release workflow takes its Go version from `go.mod`. That file had only
`go 1.26.0`, the minimum the dependencies need, so the desktop extension was
built with Go 1.26.0 and without later security fixes to the standard
library. Go 1.27.5 fixes issues in net/http and encoding/json, and this
server uses both.

## Decision

- Add `toolchain go1.27.5` to `go.mod`. `setup-go` prefers it over the `go`
  line, and a local `go build` with an older Go downloads it.
- Keep `go 1.26.0` as the minimum, still tested in CI.
- Pin the Docker builder image to the same version.

## Consequences

- Release, Docker and local builds use the same Go.
- A new Go security release needs a bump of both lines and a new release.
