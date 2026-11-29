# 160. DM delivery to guests, invitees and external people

Date: 2026-11-29

## Status

Accepted

## Context

A DM target was resolved by handle or user ID and opened with
conversations.open; any refusal came back as a bare Slack code. Several
people a member wants to reach are not plain members:

- a person invited but not yet signed in (`is_invited_user`): Slack has
  nowhere to deliver a message;
- a deactivated person: the DM would never be read;
- a single-channel guest (`is_ultra_restricted`): members may DM them only
  from the channel they belong to;
- a guest in a workspace that limits DMs to guests (`is_restricted`);
- a Slack Connect person (another `team_id`): conversations.open answers
  `invalid_user_combination` when no channel is shared.

People are also often known by e-mail rather than by handle.

## Decision

- A DM target may be an e-mail address; it resolves through
  users.lookupByEmail (the `users:read.email` scope the manifests already
  grant).
- Before opening a DM, one users.info call checks the recipient: a pending
  invitation, a deactivated account or an app/bot is refused at once with
  what to do instead, and nothing is sent.
- When Slack refuses the DM, the error says why in plain words for the
  recipient's type and names up to five channels the operator can see that
  the person is in (users.conversations with `user=`), so the operator can
  post there with a mention. slk-mcp never posts there on its own.
- It lives in the shared conversation resolution, so post_message and
  every tool that takes a DM target behave the same way.

## Consequences

- One extra users.info call per DM target (two when the operator's team
  is read to recognise an external person after a refusal).
- Starting a first DM with a Slack Connect person is still impossible
  through the API; the error says to start it from the Slack app.
