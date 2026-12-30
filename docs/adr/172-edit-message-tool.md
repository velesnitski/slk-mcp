# 172. edit_message: correct a posted message in place

## Status

Accepted

## Date

2026-12-30

## Problem

A posted message could only be corrected by deleting it and posting again.
That takes two calls, gives the message a new timestamp and place, loses its
reactions, and leaves nothing if the second call fails.

## Decision

- Add `edit_message`, a wrapper of `chat.update`. `text` replaces the whole
  message. No patch or find-and-replace mode: the caller has the text.
- The target rules are those of `delete_message` (permalink, or channel +
  timestamp; the permalink wins and picks the workspace). Both tools share
  `resolveOwnMessage`, so the rules cannot drift.
- `@names` go through the code `post_message` uses, now `linkMentions`.
  Without it an edit would turn a real mention back into plain text.
- Empty text is refused before any call and points to `delete_message`.
- Ownership and the edit window stay Slack's checks. The common refusals get
  a hint, as with `chat.delete`.
- It is a write tool: `SLACK_READ_ONLY` hides it. No new scope, since
  `chat:write` covers it.

## Consequences

- Only text is sent, so Slack drops the blocks of the old message and keeps
  its attachments. Rich formatting that text markup cannot express is lost.
- Slack does not document whether an edit notifies a newly added mention. To
  be sure a person is notified, post a new message.
- `delete_message` now accepts `@handle` and user IDs too.
