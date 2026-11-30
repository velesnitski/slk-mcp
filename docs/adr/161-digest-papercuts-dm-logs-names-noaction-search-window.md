# 161. Digest papercuts: DM log mode, mention names, no-action asks, search window

Date: 2026-11-30

## Status

Accepted

## Context

A weekend of digests showed four defects:

1. A DM with a person rendered as a log feed (`[LOG MODE] severity:
   FATAL`). The newest messages were the operator's own release notes,
   posted through an app, so they carried a `bot_id` and counted as bot
   posts.
2. get_mentions printed DM messages read from history as `() ok`, under a
   raw user ID: those messages have no username, and the list did not
   resolve names.
3. get_my_actions kept two non-requests open: a release note that says
   "Nothing from you is waiting on us" (request-like words such as
   "needs" inside the description), and a joke "don't do X, pls" (a
   prohibition whose only request word was a politeness particle).
4. Every run reported "search page limit (500 hits) reached": the
   operator's own week of messages fills five pages, and the start of the
   window was silently lost.

## Decision

1. In a 1:1 DM only the counterpart's messages decide whether it is a
   feed. A DM with a calendar or alert bot is still one.
2. get_mentions resolves the author of a hit without a username, and a
   DM's counterpart, to names; a DM hit from history is named by its
   counterpart like a search hit.
3. A `noAction` category in each language table ("nothing from you is
   waiting", "no action needed", "ничего делать не нужно"…) makes a
   message no request at all. Bare "FYI" is not in it: a real ask often
   follows it. An operator's request whose only request word is a
   politeness particle next to a negative imperative ("не занимайся …
   пж", "please don't merge") waits for nothing. The bare "-и" ending is
   left out of the Russian imperative ("не могли бы", "не пришли").
4. A query that fills every page is re-read one day at a time
   (`on:YYYY-MM-DD`) from the start of the window to the day of the
   oldest hit, and merged; the truncation note stays only when a single
   day is still full.

slack-go moves to v0.36.0 (released more than two weeks ago); the full
suite and the sign-in transport smoke pass on it. mcp-go v1.6.0 waits
for the next release.

## Consequences

- One search call per missing day, only when a query is capped.
- The no-action and prohibition rules are phrase rules: an unusual
  wording can still be read as a request.
