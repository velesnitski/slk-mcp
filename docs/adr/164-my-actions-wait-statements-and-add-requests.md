# 164. get_my_actions: wait statements and requests to add members

## Status

Accepted

## Date

2026-12-07

## Problem

get_my_actions still listed two kinds of item nobody owed anything on:

1. **"I'm waiting on a third party" read as an ask of you.** In a DM,
   after the operator sent a document, the counterpart wrote "я жду
   финальные договора чтобы направить" and a minute later "мы уже все
   правки внесли – осталось только получить от" the vendor. "жду" sat in
   the request list, so the first message was listed under "On you –
   asked of you", though the speaker was waiting on someone else.
2. **"Add @X" after @X was added.** The operator's "could we pls add
   @alice / @bob" in #general stayed on the ping list after both were
   added: nobody replied, and adding people leaves no message to read.

## Decision

1. Wait words move to their own lexicon category, `wait`: "жду", "ждем",
   "ожидаю", "ожидаем", "waiting for/on", "still waiting …", "awaiting".
   From the operator they still count as an explicit request, so "жду
   ответа" waits as before. From anyone else a wait statement is an ask
   only with another request word, a "?", a mention, or a word naming the
   reader from the new `reader` category ("жду от тебя договор", "waiting
   for your answer").
2. An ask that is a wait statement is settled when its writer's next
   message within five minutes names someone other than the operator as
   the source ("осталось получить от X", "waiting on X", "from X").
3. An open request of the operator's in a channel that asks to add people
   (add, invite, добавь, добавить, пригласи) and mentions them is marked
   done, "all mentioned are members", once conversations.members shows
   every mentioned person in the channel. The members are read once per
   channel per run (the existing ChannelService.Members helper, up to
   1000 members) and only for channels holding such a request; a failed
   read leaves the item as it was. No new scope: get_channel_info already
   reads members.

## Consequences

- "я жду …" / "still waiting on …" without an ask no longer appears under
  "On you". A real ask phrased only as "жду договор" with no "you", no
  "?" and no request word is now missed; adding any of those brings it
  back.
- An English "waiting for …" from the operator now counts as a request of
  theirs, as "жду" already did.
- A person beyond the first 1000 members of a channel is not seen, and
  the request stays open: a missed close, not a wrong one.
