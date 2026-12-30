# 168. Summaries page, and open items are carried forward

## Status

Accepted

## Date

2026-12-24

## Problem

Two tools could lose something the operator needed:

- `get_unread_summary` caps its output. Channels past the cap were left as
  a preview or a count, with advice to read each one by hand. The delta
  cursor had already moved on, so the next pull did not show them.
- `get_my_actions` knows only what its searches return. An open request
  left the list once it was older than `days`, or past the search page
  limit, or past `limit`, with nothing said.

## Decision

**Next page.** `get_unread_summary` takes `channels` (IDs or names) and
reads only those. The footer of a capped summary prints the call for the
channels it cut, with the cursor that summary started from. A page may be
capped too and then prints its own next page; it always shows at least one
channel, so paging ends. A page returns no cursor.
`get_multi_channel_digest` was not reused: it reads no thread replies and
takes hours, not a cursor.

**Carried items.** Each run stores references to its open items per
workspace in `slack-open-items.json`, next to the mutes (ADR 165): key,
channel name, permalink. The next run re-reads those its searches missed
and judges them like any other hit, so a reply still settles them. Known
items are exempt from `limit`; the count of new ones past it is printed.

A reference is dropped when the item is settled, its message is deleted,
or it is 31 days old. One that could not be read is kept and counted. A
run cut by the deadline removes nothing.

## Consequences

- An unanswered ping stays listed past `days`, up to 31 days. `mute`
  hides one that no longer matters.
- One history call per carried item outside the search, plus its thread.
- The state file names conversations but holds no message text; it is
  owner-only, and `SLACK_STATE_DIR=off` turns carrying off.
