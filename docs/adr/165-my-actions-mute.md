# 165. get_my_actions: mute an item until its conversation moves

## Status

Accepted

## Date

2026-12-08

## Problem

get_my_actions lists a request of the operator's for a ping every day
until someone answers it. Some of them the operator has decided to leave
alone – a "waiting on others" item they will not chase – and it then sits
on the ping list each morning, crowding out the ones that need action.
Nothing in Slack marks such a decision, so no phrase rule can see it.

## Decision

1. get_my_actions takes `mute` and `unmute`: comma-separated item keys or
   message permalinks. Every listed item ends with `key <channel>/<ts>`
   (e.g. `key C123/1700000000.000100`) so it can be muted. A channel ID
   with a microsecond ts names one message; the key carries no workspace,
   so a permalink, which names none either, maps to it directly.
2. A mute is stored as {key, muted_at} in `slack-mutes.json` in the local
   state directory, next to the Slack preferences file (ADR 143), written
   by the same atomic, owner-only writer (generalised from the prefs file
   to any value). With local state off (`SLACK_STATE_DIR=off`) a mute is an
   error, not a silent no-op. Mutes older than 31 days – past the widest
   window get_my_actions reads – are dropped on the next write.
3. A muted item is hidden while nothing newer than the mute was read in
   its thread or conversation: the newest message among the follow-ups
   already read to judge it. Once one is newer, the item is listed again
   with no action from the operator; the entry stays and never matches
   again. An item whose follow-ups could not be read stays muted.
4. Hidden items are counted in the footer, "N muted (hidden; show_muted=true
   lists them)". `show_muted=true` lists them in their usual section,
   marked "🔇 muted".

A separate tool was considered and rejected: the keys come from this
tool's output and the result of a mute is best seen in the same listing.

## Consequences

- No new Slack calls or scopes: the activity check reuses the history and
  replies already read.
- Any new message lifts a mute, the operator's own nudge included, and in a
  DM a message at its top level counts as activity for every top-level
  item in it.
- A recurring post (ADR 163) collapses to its newest copy; muting that copy
  does not mute the next day's repost, which has its own key.
