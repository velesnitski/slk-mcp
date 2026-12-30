# 171. Mentions a caller can act on, and results that survive a deadline

## Status

Accepted

## Date

2026-12-30

## Problem

Deciding which messages still need an answer took extra calls or failed:

- `get_mentions` printed a sender and a minute, no link. A caller could not
  open the message or tell a repeat from a new one, and an ask answered
  with an emoji looked like one never seen.
- `read_canvas` needed a channel, while the unread summary prints links.
- A Cyrillic stem finds nothing in Slack search, and the empty result did
  not say why.
- When the deadline cut the main pass of `get_unread_summary`, everything
  read by then was discarded, by that pass and by the others.
- A thread reply also sent to the conversation was printed twice.

## Decision

- `get_mentions` uses the search renderer, which already adds the link.
  Links built for DM history use the workspace's own host, so they route to
  the right workspace.
- `pending_only` shows the operator's own reactions. The thread read of the
  pending check returns the mention itself, so this costs no call. A
  reaction is still not a reply: the mention stays listed.
- `read_canvas` takes `canvas` (link or `F…` id). `channel` is no longer
  required by the schema; one of the two is required by the tool. A file of
  another type is refused.
- A Cyrillic query with no hits gets one hint line. No automatic retry:
  guessed word forms would hide what was searched.
- Only a failure of the unread pass itself is an error. If the deadline cut
  it, what was read is shown under the "incomplete" note. The cursor rule
  of ADR 121 is unchanged.
- The digest keeps the top-level copy of a broadcast reply, which the reply
  cap cannot hide, marks it, and drops the copy under the parent.

## Consequences

- Mention lists are longer by one line per hit.
- Slack may shorten the user list of a reaction with many people; the
  operator's own reaction is then not shown.
- Why a large workspace reaches the deadline is still to be measured.
