# 167. read_document keep_file accepts any Slack-hosted attachment

## Status

Accepted

## Date

2026-12-16

## Problem

`read_document` with `keep_file=true` refused a `.zip` attachment with
"no matching attachment; files present: export.zip (application/zip)".
The file was found and named in the error, yet could not be fetched.

`keep_file` (ADR 114) exists to hand back the raw bytes instead of a
text conversion, but it reused the readable-document filter of the
converting path. That filter only admits types the converter can render,
so any archive or binary was refused by the one mode that never converts
anything.

## Decision

`keep_file` uses its own predicate, `isKeepableFile`: every attachment
Slack hosts is accepted, whatever its type. Files hosted outside Slack
are still refused, since Slack credentials cannot fetch them (ADR 094).

The converting path is unchanged: without `keep_file`, a `.zip` is still
refused, with the "files present" hint pointing at what the message
carries. The `keep_file` description now names archives and binaries.

## Consequences

- An archive, binary or any other non-text upload can be saved locally
  and opened with the right tool.
- Kept files are raw and unredacted, as before; the result says so.
