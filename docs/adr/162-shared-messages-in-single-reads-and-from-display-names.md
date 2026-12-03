# 162. Shared messages in single reads, search over shared text, from: by display name

Date: 2026-12-03

## Status

Accepted

## Context

Three gaps showed up when a bot alert was shared into a DM from a
conversation the reader cannot open:

1. get_message and get_thread printed the shared message as a one-line
   preview cut at the digest limit, "(+N chars)". The lines that matter
   in an alert – its fields, the per-item breakdown, the footer naming
   who should look – were never shown. The preview points at
   get_message as the drill-in, yet get_message only lifted the shared
   text (not fields or blocks), and only when the sharer added no
   comment of their own. get_thread capped it like a digest.
2. search_messages returned the forwarding DM, matched by its own
   words, and nothing of the shared body that held the searched phrase.
   The source is a private conversation, so there is no hit for it and
   no link to follow.
3. `from:@Display Name` returned nothing: Slack's from: knows handles
   only. get_user_messages with the handle worked.

Rejected: fetching the source of each shared hit (one API call per hit,
and it fails anyway for a conversation the token cannot read); raising
the digest preview limit (digests must stay compact).

## Decision

1. `format.SharedPayloadBudget` (4000 runes) bounds a single-message
   read. get_message and get_thread expand each shared message under a
   header – "↪ shared from <author> <permalink>", or "↪ shared from a
   private conversation – no source link" – with pretext, title, text,
   each field as "Title: Value" and the block text, one item per
   indented line, de-duplicated. Beyond the budget the text is cut with
   "[truncated at N of M chars]". Digests keep the HiddenPayloadLimit
   preview.
2. A shared message is recognised by `is_share` / `is_msg_unfurl` as
   well as by a ts plus an /archives/ permalink: a share from a
   conversation the reader cannot open may come without the permalink.
   It is "private" when it has no /archives/ permalink or its footer
   says it comes from a private conversation – read from the attachment,
   no extra call.
3. search_messages matches the free-text terms of the query (operators,
   exclusions and boolean words dropped; quoted phrases kept) against
   the shared text of each returned hit. When every term is there, the
   hit gets a "↪" line with a 300-rune excerpt around the first term
   (whole with full_text) under the same header.
4. `from:@X`, `from:X` and `from:"Full Name"` are resolved against the
   roster with the matcher post_message uses for @mentions (handle,
   display name, real name; longest name first; ADR 137) and rewritten
   to `from:<@U…>`. A shared name is left as typed and reported with
   its candidates; an unknown name is left as typed with a note.
   `from:me` and an existing `from:<@U…>` are untouched. The roster is
   read only when the query has such a filter.

Also: the OAuth refresh stamped the new expiry with the wall clock while
Source runs on its own (injectable) clock; it now uses the caller's
clock. A test pinned to a fixed date started failing once the wall clock
passed it.

## Consequences

- A single read of a message with a large share costs up to 4000 more
  runes of output.
- The search excerpt only sees what Slack returned with the hit; a
  shared body Slack does not attach to the hit is still not found.
- Inflected name forms are not matched by from: – only the forms the
  roster holds.
- One users.list read per search with a from: name filter.
