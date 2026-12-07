# 163. get_my_actions: DM answers outside the thread, need statements, reactions, recurring posts

## Status

Accepted

## Date

2026-12-07

## Problem

The "Waiting on others — ping" list of get_my_actions held items nobody
owed anything on:

1. **Answered outside the thread.** The operator asked a question inside
   a thread of a 1:1 DM; the counterpart answered later as a new
   top-level DM message. A request in a DM thread was judged from that
   thread alone, so the answer was never read and the item stayed
   "no reply".
2. **Statements read as requests.** The operator's own message became a
   request on any request word, and the request list included statements
   of need ("need", "needs", "нужно", "надо", "нужен"). An explanation
   ("the script sends a plain request, it needs no extra setup") and a
   joking "we need it)" under a link were listed for a ping. One of them
   had also been seen and reacted to by its addressee, which counted for
   nothing: only done reactions (white_check_mark and the like) did.
3. **Recurring posts counted twice.** A templated request posted every day
   with the same first line ("dashboard 1 · traffic in the thread, pls
   review") produced one ping item per day.

## Decision

1. For the operator's request in a 1:1 DM, the DM's history is read also
   when the request sits in a thread. If what followed in the thread or
   turn leaves it open, any later message from the counterpart in that DM
   settles it as answered: a top-level message, or a reply in another
   thread of the DM (seen from the thread root's `reply_users` and
   `latest_reply`, without reading every thread).
2. Statements of need move to their own lexicon category, `need`. The
   detector still treats them as request words for messages addressed to
   the operator, but the operator's own message is a request on a need
   word only with a question mark, a deadline or an urgency word. "please",
   "pls", "can you", "можешь", "пожалуйста" and the rest of the request
   list keep a message a request on their own.
3. A reaction from an addressee (anyone mentioned, or the DM counterpart;
   anyone but the operator when none is known) on an undated request of
   the operator's that has no explicit request phrase marks it
   acknowledged. An acknowledged undated item is not on the ping list;
   due=all shows it as "bob reacted :eyes: — not marked done". A request
   with an explicit phrase ("could we pls add @bob") stays open whatever
   the reactions.
4. Open items whose kind, channel and addressees match and whose first
   lines match once digits are dropped and whitespace collapsed are
   folded into the newest, shown with "(+N earlier)".

## Consequences

- Fewer false pings from DMs, explanations and daily auto-posts.
- An operator's need-only message without a date ("need the footer
  fixed") is no longer tracked; adding "pls" or a deadline brings it back.
- A counterpart's unrelated later DM message settles a 1:1 request. In a
  1:1 DM a later message almost always follows up on the open question,
  and a missed ping is cheaper than a wrong one.
- Two genuinely different requests whose first lines differ only in
  numbers are shown as one item with a count; the newest one is linked.
