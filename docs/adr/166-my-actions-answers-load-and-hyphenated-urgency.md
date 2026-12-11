# 166. get_my_actions: answers to own requests, load statements, hyphenated urgency

## Status

Accepted

## Date

2026-12-11

## Problem

Three false items stayed on the ping list through a whole day:

1. **An answered request of the operator's.** The operator asked several
   people in DMs "подскажи, можно ли перенести … ?". The replies
   ("перенесем", "да, все перенесем, без проблем", a longer reply that
   handed it to a colleague) only acknowledged it, so each stayed
   "replied — not marked done". The question-and-answer rules existed
   for asks of the operator, not for the operator's own requests.
2. **A load statement read as an ask.** "сегодня p0 …, нужно N пунктов
   сделать – не могу отвлекаться сегодня" sat under "On you", overdue:
   "нужно" is a request word, though the writer explained why they were
   busy.
3. **A hyphenated urgency word.** "сегодня много asap-задач" in the
   operator's own request made it urgent and due today, shown as
   “asap-”.

## Decision

1. The two answer rules in `Resolve` – a request put as a question, and
   a request for an answer ("подскажи", "let me know") – apply to
   `Waiting` as they do to `Ask`. Accepting the work ("ок", "сделаю")
   still only acknowledges it; a substantive reply settles a request for
   an answer.
2. A new lexicon category `busy` ("не могу отвлекаться", "занят",
   "загружен…", "нет времени"; "busy", "swamped", "no time"). A message
   to the operator with a busy word, no explicit request, no "?" and no
   word naming the reader is no ask. Plain "не могу" is left out: "не
   могу зайти, нужен доступ" is a real ask.
3. `urgentWord` skips an urgency word joined to the next word by a
   hyphen; it is used wherever urgency counts (the deadline and the
   own-need rule).

## Consequences

- An own question-request answered "нет" or "через неделю" is settled,
  even if the work it implied is not done – the same trade-off asks of
  the operator already make.
- A real ask that only states a need next to "занят" is missed; any
  request word, "?" or "ты/you" brings it back.
- "asap-задачи" as a whole request with no other cue loses its urgency.
