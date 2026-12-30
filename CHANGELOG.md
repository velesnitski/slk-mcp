# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.93.0] - 2026-12-30

### Added

- **edit_message: replace the text of a message you posted**, by permalink
  or channel + timestamp. Mentions resolve as in `post_message`; hidden by
  `SLACK_READ_ONLY` (ADR 172).

### Changed

- **delete_message also takes `@handle` or a user ID** for a DM, like
  `post_message` (ADR 172).

## [1.92.0] - 2026-12-30

### Added

- **get_mentions: a link on every line**, and with `pending_only=true` your
  own reaction ("you reacted :eyes:"), at no extra Slack call. Links to DM
  messages read from history now use the workspace's own address (ADR 171).
- **read_canvas: open a canvas by link or `F…` id** (`canvas=`), without
  naming its channel. A link also picks the workspace (ADR 171).
- **search_messages: a hint when a Cyrillic query finds nothing.** Slack
  matches whole words, so a stem has no hits (ADR 171).

### Fixed

- **get_unread_summary: a deadline no longer empties the result.** When the
  main pass was cut, everything already read was thrown away. It is now
  shown under the "incomplete" note; the cursor still does not move
  (ADR 171).
- **get_channel_digest and get_unread_summary: a thread reply also sent to
  the conversation is printed once**, marked as a reply (ADR 171).

## [1.91.1] - 2026-12-30

### Security

- **Built with Go 1.27.5**, which carries security fixes to net/http and
  encoding/json. The desktop extension was being built with Go 1.26.0, the
  minimum version in `go.mod`. Building from source still needs only
  Go 1.26 (ADR 170).

## [1.91.0] - 2026-12-30

### Added

- **get_unread_summary: next page for channels the cap cut.** The footer
  now gives the exact call (`channels=… after=…`) that reads them, thread
  replies included, without re-reading every conversation. Each page shows
  at least one channel and never moves the delta cursor (ADR 168).

### Fixed

- **get_my_actions: open items no longer vanish.** An item still open is
  re-read by reference once it leaves the search window or page limit, and
  stays listed until it is settled, deleted or 31 days old. References are
  stored locally, never message text (ADR 168).
- **get_my_actions: `limit` no longer cuts silently.** The output says how
  many older commitments were not checked.

### Security

- **Dependencies:** mcp-go 1.10.0 (GO-2026-6911, in client code this server
  does not ship) and golang.org/x/sys 0.51.0 (CVE-2026-39824) (ADR 169).

## [1.90.2] - 2026-12-16

### Fixed

- **read_document keep_file saves any attachment.** A `.zip` (or any
  other non-text upload) was refused with "no matching attachment" even
  though `keep_file` converts nothing. It now saves every file Slack
  hosts; files linked from outside Slack are still refused (ADR 167).

## [1.90.1] - 2026-12-11

### Fixed

- **get_my_actions: your question-request is settled by its answer.**
  "можно ли перенести …?" or "подскажи …" from you is answered by
  "перенесем" or a longer reply, as an ask of you already was; accepting
  the work ("ок, сделаю") still leaves it waiting.
- **A need beside the writer's own load is not an ask of you.** "нужно
  N пунктов сделать – не могу отвлекаться", "swamped, need to finish X"
  is listed only with a request word, a "?" or a word naming you.
- **A hyphenated urgency word is no deadline.** "много asap-задач",
  "p0-tickets" names a kind of work; it no longer makes the item urgent
  and due today (ADR 166).

## [1.90.0] - 2026-12-08

### Added

- **get_my_actions: mute an item.** Each item now ends with its key
  (`key C123/1700000000.000100`). `mute` (keys or permalinks,
  comma-separated) hides an item until its thread or conversation gets a
  new message, then it is listed again on its own; `unmute` lists it now;
  `show_muted=true` lists muted items marked 🔇. The footer counts hidden
  ones. Stored locally next to the Slack preferences (ADR 165).

## [1.89.2] - 2026-12-07

### Fixed

- **get_my_actions: "I'm waiting" is not an ask of you.** "я жду …",
  "still waiting on …" from someone else is listed only with a request
  word, a "?", a mention or a word naming you ("жду от тебя", "waiting
  for your answer"). An ask whose writer next names another source
  within five minutes ("осталось получить от X") is settled.
- **A request to add people is done once they are members.** "could we
  pls add @alice / @bob" is marked done when every mentioned person is
  in the channel (one members read per channel, ADR 164).

## [1.89.1] - 2026-12-07

### Fixed

- **get_my_actions: a DM answer outside the thread counts.** A request
  in a 1:1 DM is settled by any later message from the counterpart in
  that DM, at the top level or in another thread, not only by a reply in
  its own thread.
- **A statement of need is not a request of yours.** "we need it)", "the
  script needs no setup" no longer wait for a reply; with a "?", a
  deadline, urgency or "pls"/"can you" they still do.
- **A reaction acknowledges a remark.** An addressee's reaction (:eyes:,
  :+1: …) on an undated request without an explicit request phrase takes
  it off the ping list.
- **Recurring posts are one item.** The same templated request posted on
  several days is listed once, the newest, with "(+N earlier)" (ADR 163).

## [1.89.0] - 2026-12-03

### Fixed

- **A shared message is read in full on a single read.** get_message and
  get_thread expand a forwarded or shared message – its text, every
  field and the block text – instead of a "(+N chars)" preview, up to
  4000 characters with a "[truncated at N of M chars]" footer beyond
  that. A share from a conversation you cannot open is labelled
  "↪ shared from a private conversation – no source link". Digests keep
  the short preview (ADR 162).
- **search_messages shows the shared text it matched.** When the
  searched words sit in a message shared into a hit, the hit gets a
  "↪" line with the matching excerpt, labelled when its source cannot
  be opened.
- **`from:` takes display names.** `from:@Display Name`, `from:Real Name`
  and `from:"Full Name"` are resolved to the person's user id before
  searching; a name two people share is reported with the candidates,
  an unknown one with a note.
- A token refresh stamps the new expiry with the caller's clock.

## [1.88.1] - 2026-11-30

### Fixed

- **A DM with a person is never shown as a log feed**, even when its
  newest lines are your own app-posted messages; a DM with a bot still is.
- **get_mentions names people**: DM messages read from history no longer
  show an empty author or a raw user ID.
- **"Nothing is owed" is not a request.** "Nothing from you is waiting",
  "no action needed", "ничего делать не нужно" close nothing and open
  nothing; a prohibition with only "pls" ("не занимайся … пж", "please
  don't merge") no longer waits for a reply.
- **No more silent 500-hit cap.** get_my_actions re-reads a capped search
  one day at a time, so the start of the week is no longer lost (ADR 161).

### Changed

- slack-go v0.36.0.

## [1.88.0] - 2026-11-29

### Added

- **DM by e-mail.** `post_message` (and every tool that takes a DM
  target) accepts an e-mail address, resolved with users.lookupByEmail.
- **Smart DM delivery to non-members.** A pending invitation, a
  deactivated account or an app is refused before anything is sent, with
  what to do instead. When Slack refuses a DM – a single-channel guest, a
  restricted guest, a Slack Connect person with no shared channel – the
  error explains why and names the channels you share with them, so you
  can post there with a mention. Nothing is posted on its own (ADR 160).

## [1.87.0] - 2026-11-29

### Added

- **Sign in with Slack (OAuth PKCE).** Create the app from a sign-in
  manifest, give slk-mcp its public Client ID (`SLACK_CLIENT_ID`, or the
  new field in the desktop extension), and click **Allow** once in the
  browser. No token is ever copied: it goes straight into the system
  credential store (macOS Keychain, Windows Credential Manager) and
  renews itself. `slk-mcp login` / `logout` for terminals (ADR 159).
- Two sign-in manifests and their one-click create-app links; tests keep
  their scopes equal to the token manifests and to what the sign-in
  requests.
- docs/INSTALL.md: the Cowork prompt now sets up sign-in, so the agent
  can handle every value it is given; troubleshooting rows for sign-in.

### Changed

- The desktop extension's token field is optional; the Client ID field
  comes first.

## [1.86.5] - 2026-11-27

### Changed

- docs/INSTALL.md, from a Cowork review of the guide: the prompt says
  "walk me through installing" (the agent never installs), asks for a
  download link when no folder is connected, asks for the commit the tag
  should point to, and makes the locale optional. The troubleshooting
  table gains Desktop/Cowork rows: extension disabled or off for the
  task, and the Bot token pasted instead of the User token.

## [1.86.4] - 2026-11-27

### Changed

- docs/INSTALL.md: the Cowork / Claude Desktop prompt is now one
  version-free message that verifies the download (checksum, provenance,
  bundle) and then walks through the install, so it can be sent to
  anyone along with the repo link.

## [1.86.3] - 2026-11-27

### Added

- docs/INSTALL.md: a prompt to paste into Cowork that verifies the
  desktop extension before install, and the no-CLI route through
  GitHub's public attestations API, with what it does and does not prove.
  A Cowork sandbox may block both routes; the guide says to run the
  provenance check in your own terminal on the same file.

## [1.86.2] - 2026-11-27

### Changed

- **The desktop extension is built and attested in CI.** The release
  workflow builds `slk-mcp.mcpb` from the tag on a macOS runner,
  validates its manifest, publishes `SHA256SUMS`, and attaches a build
  provenance attestation: `gh attestation verify slk-mcp.mcpb -R
  velesnitski/slk-mcp` proves the file came from this repository at that
  commit. No more manual upload (ADR 158).
- docs/INSTALL.md: a "Verify the download" section; the Cowork agent
  verifies the file before asking you to open it.

## [1.86.1] - 2026-11-27

### Added

- **One-click "Create the Slack app" links** (full and read-only) in
  docs/INSTALL.md, with the manifest pre-filled; a test keeps them equal
  to the manifest files. `make manifest-url` now drops comments so the
  link stays short (ADR 157).
- **"Ask Claude to set it up" for Cowork and Claude Desktop:** a prompt
  to paste into a Cowork task and the agent's steps – the create-app
  link, the `.mcpb` download, the token form, verification – with what
  the agent must not do (install for the user, read the token).

## [1.86.0] - 2026-11-27

### Added

- **Desktop extension for Claude Desktop and Cowork, macOS and
  Windows.** `slk-mcp-<version>.mcpb` is attached to each release: open
  it, and the app asks for the token in a form and keeps it in the system
  keychain. One file carries a universal macOS binary and a Windows
  `.exe`. Optional fields: more workspaces, read-only, date and time
  format. `make mcpb` builds it on a Mac (ADR 156).
- docs/INSTALL.md: a Desktop/Cowork section, and why a remote custom
  connector is not supported (no HTTP authentication, the server holds
  your token).

## [1.85.0] - 2026-11-27

### Added

- **Dates read in their author's order.** In a workspace that mixes US
  and European writers, `get_my_actions` reads "by 12/3" as December 3
  from an author whose Slack profile has a month-first locale and a US
  time zone, and as 12 March from one with a day-first locale. Authors
  whose profile says nothing clear (Slack's default en-US outside the
  US) keep the workspace order. One users.list read per workspace, the
  same one that finds bot users. `SLACK_AUTHOR_DATE_ORDER=false` turns
  it off (ADR 155).

## [1.84.0] - 2026-11-27

### Added

- **`SLACK_LOCALE`** (e.g. `en-US`, `en-GB`, `ru-RU`) sets the date order
  and clock in one setting: `en-US` gives `11/27` dates, `3:04 PM` times
  and reads "by 12/3" as December 3. `SLACK_DATE_ORDER` and the new
  `SLACK_CLOCK` (`12h`/`24h`) override each part; per workspace:
  `locale`. The machine's `LANG` is not read, so nothing changes unless
  it is set (ADR 154).
- **12-hour clock** for every rendered time (digests, git-channel spans,
  get_my_actions). Digest days follow the primary workspace's order.

## [1.83.0] - 2026-11-27

### Added

- **Full US-English coverage in get_my_actions.** Follow-up nudges
  ("any update?", "ETA?", "just following up", "gentle reminder"),
  softer asks ("can u", "do you mind", "when you get a chance"), promises
  ("I'm gonna", "working on it", "leave it with me"), completion words
  ("finished", "all set", "LGTM", "it's live"), acks ("sounds good",
  "roger", :+1:), time off ("OOO", "out sick"), thanks ("appreciate it",
  "cheers") and urgency ("P0", "blocker", "time-sensitive").
- **English deadlines:** COB/EOB, "by noon", "by 5pm", "this afternoon",
  "first thing in the morning", "in a couple of days", "in a few days",
  "Thursday morning", "Friday EOD" (Friday, not today).
- **Status asks are settled by the answer:** "any update?", "what's the
  ETA", "keep me posted", "where are we on …".

### Changed

- The phrase lists live in one table per language (`lexicon_ru.go`,
  `lexicon_en.go`); golden-phrase tests pin each category (ADR 153).

## [1.82.0] - 2026-11-27

### Added

- **US date order.** `SLACK_DATE_ORDER=mdy` (or `en-US`) reads "by
  12/3" in `get_my_actions` as December 3 and prints dates as
  `Fri 11/27`; default `dmy` is unchanged. Per workspace: `date_order` in
  `SLACK_WORKSPACES`. Dotted dates stay day-first; a date valid only one
  way ("12/25", "25/12") is read that way in either order (ADR 152).
- **Ordinal dates.** "by Dec 3rd", "by Nov. 21st", "until the 22nd of
  November" now set a deadline.

### Fixed

- **A redirect is not a request.** Your "ask the ops team" or "по
  доступам обратись к devops" no longer lists as waiting on a reply;
  "ask me", "обратись ко мне", a question, or a request left after the
  redirect ("ask ops and let me know") still do.

## [1.81.0] - 2026-11-27

### Added

- **Slack app manifests.** `slack-app-manifest.yaml` (full tool set) and
  `slack-app-manifest.readonly.yaml` create the app with every scope in
  one step; `make manifest-url` prints a pre-filled one-click link. A test
  fails when the code uses a scope the manifest lacks (ADR 151).
- **docs/INSTALL.md**, a from-scratch guide a coding agent can follow:
  which steps are the person's, token entry that never passes through the
  chat, verification and troubleshooting.

### Fixed

- **Install commands no longer pull an unpublished image.** Quick start
  uses `go install`; Docker and compose build the image locally and bind
  to `127.0.0.1`.
- **Missing scopes in Quick start.** The hand-kept list lacked several
  scopes tools need; the manifest replaces it.

## [1.80.2] - 2026-11-25

### Fixed

- **An urgency word alone is not an ask.** "… а сейчас горит))) Ну
  работаем) Все ок" no longer lists as "urgent, asked of you"; a request
  word or a real date still makes an ask (ADR 150).
- **A delivery closes a request.** Plural and deploy replies ("сделали",
  "выкатили", "затолкали", "задеплоили", "pushed to prod") now close it.
- **A posted task id settles a request for one.** A waiting "нужен
  taskid" is answered by any reply carrying a tracker key or a link.
- **search_messages shows forwarded messages.** A hit with no text of
  its own renders the original's author and text.

## [1.80.1] - 2026-11-20

### Fixed

- **An ask for an answer is settled by the answer.** `get_my_actions`
  kept "give us an answer by tomorrow" open after the operator replied
  with the answer, because an ask without "?" was only acknowledged by
  any reply. Asks for an answer, status or update are now Answered by a
  reply that does not just accept them, or by one of ten words or more
  (ADR 149).

## [1.80.0] - 2026-11-16

### Fixed

- **A links-only mention is no longer a question.** `get_my_actions`
  read the `?` in a URL's query string as a question mark, so an FYI
  with links was listed as waiting for an answer. Link targets are now
  dropped before the phrase and deadline rules; a link's label is still
  read. See ADR 148.

### Changed

- **Channels cut by `max_chars` keep one line.** The first 8 capped
  channels show their volume and the newest message by someone other
  than the operator (a mention of the operator first), cut to 160
  characters. Feeds and channels only the operator or bots wrote in
  stay counts in the footer. See ADR 148.

## [1.79.0] - 2026-11-12

### Fixed

- **A DM no longer disappears into the max_chars footer.** When the
  sweep runs out of budget, each DM that did not fit still shows its
  newest message from the other side (cut to 200 characters) and the
  call to read it. A long, already-read DM had pushed a new DM into the
  footer as a bare count. See ADR 147.

### Changed

- **DMs with something new from the other side come first** in
  `get_unread_summary`, after priority, VIP and starred conversations.
- **Read DMs brought in by `dm_window_hours` show their last 5
  messages**, not 50, so they no longer use up the budget.

## [1.78.0] - 2026-11-12

### Fixed

- **Mentions of people who did not post now resolve.** `get_thread`,
  `get_message` and the other readers looked up names only for message
  authors, so someone mentioned in a thread they never posted in showed
  as a raw ID. Mentioned users are now resolved too. See ADR 146.

### Added

- **`list_users filter=` matches the Slack ID** (whole ID only), so a raw `U…` copied
  from a message finds the person.

## [1.77.0] - 2026-11-11

### Changed

- **Dependencies to their latest releases:** slack-go 0.15 → 0.35,
  mcp-go 0.32 → 1.5, every indirect module, and the CI actions. Closes
  the two open security advisories. Building from source now needs
  Go 1.26 or newer. See ADR 145.

### Security

- **File downloads send the token only to Slack.** A file whose download
  URL is not an https Slack host (or the configured API host) is no
  longer fetched with the token. Real Slack files are unaffected.

## [1.76.1] - 2026-11-11

### Fixed

- **`sync_slack_prefs` no longer asks for scopes that cannot be
  granted.** Slack refuses its VIP list and stars to apps (they need
  legacy scopes no current app gets); the tool now says that plainly,
  stores the refusal and asks again a day later instead of every half
  hour.

### Added

- **`SLACK_STARRED_CHANNELS`.** Channels that come right after VIP
  conversations in `get_unread_summary`, marked `☆` – set by hand, since
  Slack does not give its starred list to apps. See ADR 143.

## [1.76.0] - 2026-11-11

### Added

- **Slack's own VIP list and stars.** `sync_slack_prefs` reads your
  Slack VIP list and starred conversations and keeps them locally (IDs
  only, owner-only file, refreshed daily on its own). VIPs join
  `SLACK_VIP_USERS`; starred conversations follow VIP ones in
  `get_unread_summary`, marked `☆`. Slack's client endpoints are not a
  documented API, so every source is reported and any refusal skipped.
  See ADR 143.
- **Morning digest to your DM.** `slk-mcp run get_my_actions --post @me`
  also posts the result to your own DM, with mentions left as text; an
  all-clear result is not posted unless `--post-empty`.
- **`post_message` to `@me` and `@handle`.** Your own DM, or a person's
  DM by handle or user ID.
- **Follow-up drafts.** `get_my_actions drafts=true` adds under each
  item a short draft – a reminder, a nudge or an acknowledgement – with
  the `post_message` arguments for its DM or thread. Nothing is sent.
  See ADR 144.

## [1.75.0] - 2026-11-11

### Added

- **VIPs come first.** `SLACK_VIP_USERS` lists the people Slack lets
  through Do Not Disturb (Slack's own VIP list has no API). Their
  conversations follow the priority channels in `get_unread_summary`
  and are never collapsed; their asks lead `get_my_actions` and are
  listed for a reply at once, without waiting for `stale_hours`. Both
  are marked `⭐ VIP`. A name that matches nobody, or more than one
  person, is reported instead of guessed. See ADR 142.

## [1.74.0] - 2026-11-11

### Added

- **`get_my_actions` includes what you promised on calls.** Set
  `SLACK_MEETING_ITEMS_CMD` to a meeting-notes command that prints JSON
  (wispr-mcp in headless mode fits). Your own action items appear under
  "From meetings"; one already written down in Slack is counted instead
  of listed twice, and one that a later DM to its addressee seems to
  deliver is listed as "probably done" with that message. A failing
  command adds a note and never costs the Slack part.
  `include_meetings=false` skips it. See ADR 141.

## [1.73.2] - 2026-11-11

### Fixed

- **A failed page of the user list is retried, not the whole list.**
  Slack sometimes answers `users.list` with `fatal_error`; the page is
  now requested again on its own cursor, and a listing that still fails
  says which page broke, after how many users and how long. Before, the
  whole listing was lost and the error said only `fatal_error`.
- **`list_usergroups` shows member names when the user list fails,**
  through per-person lookups instead of raw IDs. See ADR 139.

## [1.73.1] - 2026-11-11

### Fixed

- **Deadline parity with wispr-mcp.** «к вечеру», «к концу месяца» and
  "by end of month" now resolve to a due day, as they already did in
  wispr-mcp. Both repositories test the same phrase table, so a
  commitment made in a meeting and repeated in Slack gets one deadline
  (ADR 140).

## [1.73.0] - 2026-11-11

### Added

- **User groups.** `list_usergroups` lists the workspace's groups with
  their members; `manage_usergroup` creates a group or sets, adds or
  removes its members by handle or name, so one `@handle` tags a whole
  team in any message, typed or sent. A member that matches nobody, or
  more than one person, refuses the edit; `dry_run` previews it. Needs
  the `usergroups:read` and `usergroups:write` scopes. See ADR 138.
- **`post_message` tags user groups.** `@tech-leads` becomes a group
  mention when no person has that name.

## [1.72.0] - 2026-11-11

### Added

- **`post_message` tags people written as `@name`.** A handle, display
  name or real name after `@` becomes a real Slack mention that
  notifies the person; before, it was sent as plain text and notified
  nobody. The longest matching name wins, a name two people share is
  left as typed, and e-mail addresses, code, existing mentions and
  `@here`/`@channel`/`@everyone` are never touched. The result lists
  who was tagged and any `@word` left as text. `resolve_mentions=false`
  turns it off. See ADR 137.

## [1.71.1] - 2026-11-11

### Fixed

- **`get_my_actions` reads replies in a DM's threads.** A request sent
  in a DM and answered in the thread under it was listed as "no reply":
  the DM's history does not hold thread replies. Such threads are now
  read too.
- **An ask put as a question is settled by an answer.** "Do we need
  slides for tomorrow?" carries a request word, so it is an ask; a reply
  that answers it ("moved by two weeks, not needed yet") now closes it,
  while one that only accepts the work ("ok", "will do", "yes, on it")
  still leaves it open. See ADR 133.

## [1.71.0] - 2026-11-11

### Added

- **Headless mode: `slk-mcp run <tool>` and `slk-mcp tools`.** Any tool
  runs once from the command line for cron, launchd, CI or another bot,
  through the same in-process MCP server, so output and read-only
  gating match an MCP client exactly. `key=value` arguments typed by the
  tool's schema, `--args` JSON or stdin, `--json` with the delta cursor
  lifted out, and exit codes 0/1/2 a scheduler can branch on. See
  ADR 136.

### Documentation

- **README brought up to date with the tool surface.** Five tools were
  missing from the tables and the badge counted 24 of 33; descriptions of
  the unread summary, per-call workspaces and the read-only switch are
  corrected, and the whisper CPU fallback is documented. A test now fails
  when a tool is not listed or the count is wrong. See ADR 135.

## [1.70.4] - 2026-11-09

### Fixed

- **`get_my_actions` no longer reads a request's deadline from a date
  that belongs to something else.** In a request, a weak date ("сегодня",
  "завтра", "в пятницу") in a clause where the writer promises their own
  action ("we'll send the mockups today, take a look") or in a question
  that asks for nothing ("the demo on Friday?") is not the deadline, so
  such items stop showing as due today. Strong deadlines ("до завтра",
  "by Friday") are unchanged, and promises keep their own dates. See
  ADR 133.
- **`transcribe_audio` works when whisper's GPU backend is broken.** A
  whisper.cpp build that aborts loading the model on Metal failed every
  transcription; a failed run is now retried once on the CPU, and once
  the CPU works the GPU is skipped for the rest of the session. The
  error names whisper's actual cause instead of its first, unrelated
  log line. See ADR 134.

## [1.70.3] - 2026-11-09

### Fixed

- **`get_my_actions` shows the reply that answered an item**, the first
  one, instead of the latest message in a running DM, which was often
  about something else. A reply that closed the item is still the one
  shown.
- **A truncated search says how far back it reached.** Searches read up
  to five pages of 100 instead of three, and when a search still fills
  them the output names the date of its oldest hit instead of a generic
  warning. See ADR 133.

## [1.70.2] - 2026-11-09

### Fixed

- **`get_my_actions` no longer cuts off an answer** when the asker sent a
  clarification before it: a follow-up from the same person counts as a
  new turn only after the other side has replied.
- **A thank-you that mentions a deadline is not an ask.** "норм, дедлайн
  до завтра) мерси!" is the writer's own deadline. See ADR 133.

## [1.70.1] - 2026-11-09

### Fixed

- **`get_my_actions` no longer lists a notice of time off as a promise.**
  "возьму полдня больничного" or "беру отгул" commits to nothing.
- **A question asked at a channel's top level counts as answered** when
  the operator posts in that channel within three hours, not only when
  they reply in its thread. See ADR 133.

## [1.70.0] - 2026-11-03

### Added

- **`get_my_actions`**: your open commitments across workspaces — what you
  promised ("пришлю до пятницы", "will investigate"), what others asked of
  you, and what you asked of others and are still waiting for. Each
  deadline is read relative to when it was written, so "until tomorrow"
  said yesterday is due today. A done reaction, a "done" reply or a file
  closes an item; an acknowledgement ("принял") keeps it open and shows
  the reply. `due=today` (default) lists what is overdue or due today plus
  undated asks and requests nobody answered for `stale_hours` (the ping
  list); `due=week` and `due=all` widen it. Phrase rules in Russian and
  English, no model. Each search reads up to three pages. See ADR 133.

## [1.69.0] - 2026-11-03

### Fixed

- **`mentions_only` no longer hides DMs.** DMs and group DMs are addressed
  to you without an @-mention, so they are kept.
- **Forwarded messages name their author.** A forward used to read as the
  forwarder's own words, sometimes twice; it now renders as
  `↪ <author>: <text>`, and a forward with a comment keeps the forwarded
  text.
- **The omitted-channel list counts thread replies**, instead of showing
  `(0)` for a channel whose news is all in threads.

### Changed

- **The unread pass skips conversations with nothing new.** When a
  conversation's newest message is read and older than the 12-hour thread
  lookback, its history page is not read. DMs are read first.
- **The DM window no longer waits for the unread pass.** The two run side
  by side and share each DM page, so a deadline in the unread pass no
  longer drops the DM window. `show_timings` adds a line with the unread
  pass's history reads and skips. See ADR 132.

## [1.68.0] - 2026-11-01

### Changed

- **`get_unread_summary` is faster.** Its fetch phases (unread, priority
  channels, thread mentions, own threads, canvases) now run at the same
  time instead of one after another; the mention searches and own-thread
  reply fetches run in parallel too, and the joined-channel listing is
  fetched once per sweep instead of three times. Output is unchanged.

### Added

- **`show_timings`** on `get_unread_summary`: one line per workspace with
  the sweep's wall time and each phase's duration.
- **Experimental `unread_source=counts`**: asks Slack's undocumented
  `client.counts` which conversations have unread messages and reads only
  those; falls back on any error and reports what it did. See ADR 131.

## [1.67.0] - 2026-10-29

### Fixed

- **Replies addressed to you are no longer cut to the preview.** In the
  unread sweep, a reply in a thread you started or posted in, or one that
  @-mentions you, renders at up to 1500 chars instead of 280.
- **AFK no longer lands in workspaces you excluded.** `set_status`,
  `set_presence` and `set_dnd` without a workspace follow
  `SLACK_SWEEP_EXCLUDE` and list the workspaces left unchanged;
  `workspace=all` reaches every workspace.
- **A permalink passed as `url` or `link` is accepted** by every tool that
  takes one. See ADR 130.

## [1.66.0] - 2026-10-24

### Added

- **`get_channel_info` shows how far you have read a conversation:** your
  read marker, the newest message and how many messages by others came
  after it ("read" / "N unread"), from your own token's marker. It also
  accepts a DM as @handle or user id and labels it as a DM.
  `read_state=false` skips the extra call. See ADR 129.

## [1.65.0] - 2026-10-23

### Fixed

- **DMs are no longer cut to the per-channel cap.** The sweep reads and
  shows at least 50 messages of a DM, so the replies it shows keep the
  messages they answer.
- **A cut conversation says what is missing:** "+N older messages not
  shown", with the `get_channel_digest` call that reads the rest.
- **Merged mention hits keep newest-first order**, so a cut never drops
  a newer message in favour of an older one.
- **DMs are never collapsed into "short status updates"** and no longer
  carry the "you posted in this channel after it" note. See ADR 128.

## [1.64.0] - 2026-10-22

### Changed

- **A channel mention followed by your own post in that channel is
  marked.** When you answered with a new message in the channel rather
  than in a thread, the mention is kept and annotated "you posted in
  this channel after it (time)", since a channel post may be about
  something else. Thread answers are still dropped as before. See
  ADR 127.

## [1.63.0] - 2026-10-21

### Fixed

- **Pasted links keep their full URL.** A link whose label is Slack's
  own shortened display of the URL (scheme dropped, middle elided with
  "…") rendered as that label, so a long document link lost its id and
  could not be opened. It now renders as the URL; links with real text
  labels are unchanged.
- **Thread mentions already answered are no longer reported.** A mention
  the operator replied to later in the same thread is dropped from the
  thread-mention backstop. See ADR 126.

## [1.62.0] - 2026-10-20

### Fixed

- **A sweep cut by its deadline no longer advances its cursor past what
  it never read.** The unread pass, the DM window, the priority channels
  and the own-thread backstop logged deadline failures as ordinary
  per-item failures, so the phase looked complete. They now stop at the
  deadline, keep what they read and report the cut.
- **The delta cursor is capped at the moment the sweep began.** A
  message that landed in an already-read conversation during the sweep
  could be skipped by the next pull; it is now shown by the next pull.

### Changed

- **The DM window reuses the history pages the unread pass just read**
  instead of reading every DM again, removing the slowest phase of the
  sweep. get_mentions still reads DMs fresh. See ADR 125.

## [1.61.0] - 2026-10-19

### Added

- **`edit_canvas`** — edit a canvas as the operator through
  `canvases.edit`: insert at the start or end, insert before or after a
  section, replace or delete a section, replace the whole canvas, or
  rename it. The canvas is addressed by id or link, or through a channel
  (the canvas tab, or a shared canvas picked with `match` / `date`).
  A section is addressed by its text via `canvases.sections.lookup` and
  must match exactly one section; a whole-canvas replace needs
  `replace_all=true`; a channel with several canvases and no selector is
  refused with the list; `dry_run` resolves everything without writing.
  Needs a user token with `canvases:write`; hidden in `SLACK_READ_ONLY`.
  See ADR 124.

## [1.60.0] - 2026-10-16

### Fixed

- **Thread replies are no longer dropped in log, git and low-signal
  channels.** Those renderers summarise top-level messages and silently
  discarded every reply with them — including a human answer in a thread
  the operator took part in, brought in by the own-thread backstop.
  Replies now follow the summary as a "+ N replies in earlier threads"
  block. `skip_log_mode` / `skip_git_mode` still hide the bot feed but
  keep a channel's thread replies.
- **A small mixed window is no longer rendered as a log.** With fewer
  than 4 new messages a channel counts as a feed only when all of them
  are from bots (or its name says so); one automated post next to one
  human message had collapsed a human channel into a severity histogram.
- **Report channels render in full.** "report"/"reports" no longer mark
  a channel as a feed by name: they carry hand-written status reports.
  A bot-driven report channel still qualifies by bot share.

ADR 123.

## [1.59.0] - 2026-10-15

### Added

- **`SLACK_LOG_FILE`**: logs also go to a file (0600, rotated at 10 MB on
  start), so sweep timings can be read back — MCP hosts don't keep a
  server's stderr.
- **`SLACK_SWEEP_EXCLUDE`**: workspaces `get_unread_summary` and
  `get_mentions` skip unless named. The output says which were skipped
  and their delta cursor carries over unchanged.
- **Sweep stats in the log**: one line per unread pass (channels,
  history reads, failures, list time, slowest channel) and one per
  workspace with its total time.

### Changed

- **Workspaces are swept concurrently** in `get_unread_summary` and
  `get_mentions`; output order and the combined cursor are unchanged.

ADR 122.

## [1.58.0] - 2026-10-15

### Added

- **Sweep deadline** for `get_unread_summary` and `get_mentions`
  (`SLACK_SWEEP_TIMEOUT`, default 100 s, `0` = off). When it passes, the
  tools return what they gathered and name the phases or workspaces they
  did not finish. A workspace whose unread sweep was cut keeps its
  incoming delta cursor, so the next pull re-reads instead of skipping.
  Display-only phases (answered-DM probe, pending-reply check) never
  hold the cursor back. ADR 121.
- **Per-phase timing in the log**: every fetch phase logs one INFO line
  with its workspace and duration, so a slow sweep shows where the time
  went.

### Fixed

- **A Slack server that accepts a connection and never answers no
  longer hangs a tool call.** The Web API clients now bound dialing, the
  TLS handshake and the wait for response headers. Bodies are not time
  capped, so long file downloads are unaffected; a replaced
  `http.DefaultTransport` is still honoured.
- **A rate-limit wait longer than the caller's remaining deadline fails
  at once** instead of sleeping until the deadline and failing anyway.

## [1.57.0] - 2026-10-13

### Added

- **`list_users with_email` and `email_domain`**: an email column, and a
  filter that keeps only users on a domain or its subdomains (`ru`
  matches `mail.ru`, not `guru.com`). A coverage line says how many
  emails Slack returned; with none it names the missing
  `users:read.email` scope instead of reporting an empty match. ADR 120.

## [1.56.0] - 2026-10-13

### Added

- **`get_message reactors=true` names who reacted**: one line per emoji
  plus a de-duplicated, sorted roster of everyone who reacted, so "who
  did not react" is a set difference against a channel's members. User
  lists Slack cut short in history are completed with `reactions.get`
  (full); if that fails the partial lists are shown and marked. Needs
  `reactions:read` only for the completion. ADR 119.

## [1.55.0] - 2026-10-11

### Added

- **Mutation testing** (`make mutate`, gremlins, default and extended
  mutators): 3,136 mutants across all packages, none survived.
- **Fuzz targets** for every parser of untrusted input — PDF reading and
  page walk, HTML, XLSX, Block Kit, message text, permalinks, file URLs,
  the closer filter. Seeds run in CI; `make fuzz` explores.
- **Protocol integration tests**: the real server over the streamable
  HTTP transport, driven by an MCP client against a fake Slack.
  ADR 118.

### Fixed

- **An uncompressed PDF page that only draws a picture is flagged.** The
  generic stream decoder dropped content streams without text
  operators, so such a page was never listed as missing from the text.

## [1.54.0] - 2026-10-11

### Added

- **`read_document` names PDF pages missing from the text.** Pages with
  little or no text that draw images — slides that are pictures of
  tables or charts — are listed as page ranges, and the file is kept so
  they can be read visually. The header shows the page count. ADR 117.

### Changed

- **Truncation notes give the full size:** `TRUNCATED to N of M chars
  (pass max_chars=M for all of it)`, for every document type.

## [1.53.2] - 2026-10-11

### Fixed

- **Messages from earlier days carry their date** (`02.10 17:17`);
  today's lines keep the short `17:17`.
- **`@handle` resolves DM partners from other organisations** (Slack
  Connect), who are missing from `users.list`.
- **Conversation rename stamps are dropped** by `drop_closing_acks`, like
  the join notice.
- **`rich_text` blocks are read**, so Slackbot reminders, workflow and
  app posts show their text instead of `[blocks: 1]`.
  ADR 116.

## [1.53.1] - 2026-10-02

### Fixed

- **DMs built from search hits are labelled `@handle`, not `#U0…`.**
- **`get_message` names the author of block-only bot and workflow
  posts** from `bot_profile` instead of printing an empty `from:`.
- **`drop_closing_acks` drops more closers:** short Russian/English
  confirmations ("Да", "Принял", "yes"), emoji-only replies, and Slack's
  "has joined Slack" notice. Asks after a confirmation still surface.
  ADR 115.

## [1.53.0] - 2026-10-01

### Added

- **`read_document keep_file`.** Saves the attachment unchanged to a
  local temp file and returns the path, for formats the text converter
  gets wrong. Not redacted; stays on local disk. ADR 114.

### Fixed

- **Links shared from another organisation (Slack Connect) resolve.** A
  shared file or channel keeps the other organisation's host, so ADR 110
  routing matched no workspace and only the primary was asked. When the
  host is unmatched and the primary cannot see the object, the other
  workspaces are now tried; a failure names every workspace tried.
  `get_message` and all file tools. ADR 114.
- **HTML: script source no longer leaks into the text.** Scripts and
  styles were removed with one expression whose closer was not tied to
  its opener, so a script containing `</style>` ended early and the rest
  of the bundle came out as text.
- **HTML: embedded content is kept.** Non-executable `<script>` blocks
  (JSON, Markdown) and long `data-*` attributes (base64-decoded when
  valid) are returned as content. A page that renders everything with
  JavaScript says so instead of returning a blank.

## [1.52.0] - 2026-09-25

### Added

- **Priority channels.** `SLACK_PRIORITY_CHANNELS` (and
  `priority_channels` per `SLACK_WORKSPACES` entry) name channels that
  `get_unread_summary` always shows for its window, even when already
  read — first in the output, marked `★`, with `· read` when nothing in
  them is new. Window: `priority_hours` (default 24) or everything after
  the `after` cursor. A listed channel that cannot be found is named in
  the output. ADR 112.

### Fixed

- **`dm_window_hours` shows the newest messages of a busy DM.** It
  fetched history anchored at `oldest`, which returns the oldest page of
  the window (the ADR 111 defect in another path).
- **The unread sweep no longer drops busy channels.** The per-channel
  unread fetch requested history bounded by `oldest` (last_read, pushed
  12h back for thread parents); Slack returns the page adjacent to that
  bound, so in a busy channel the page held only already-read messages
  and the channel disappeared from `get_unread_summary`. It now fetches
  the newest page and applies last_read locally. ADR 113.
- **Long threads show their newest replies.** Thread replies were read
  as a single page (100 in the unread sweep, 200 in digests and
  `get_thread`); `conversations.replies` is oldest-first, so later
  replies were never fetched. Replies now follow the cursor. ADR 113.

### Tests

- History and replies fakes that page like the live API (`svPager`,
  `pgHistory`); earlier fakes ignored `oldest`, `latest`, `limit` and
  `cursor`, and tests that asserted the `oldest` parameter now assert
  the returned messages instead.

## [1.51.0] - 2026-09-24

### Fixed

- **Busy conversations show their newest messages.** With `oldest` set
  and `latest` unset, `conversations.history` returns the page adjacent
  to `oldest` — the oldest messages of the range, not the newest. Any
  window holding more than one page therefore lost its recent end
  silently: `get_channel_digest` reported "(no activity)" for the last
  hours of a busy DM. Windows are now fetched from their upper edge and
  trimmed locally, in the channel digest, the multi-channel digest,
  `find_decisions`, `export_conversations` and the `post_message`
  duplicate guard (which could miss the operator's own post from a
  minute earlier). Thread discovery for pre-window threads is a second
  page fetched downward from the window edge. ADR 111.
- **Replies to threads started before the window are shown** alongside
  the window's messages; previously they rendered only when the window
  had no top-level message.
- **A permalink routes to the workspace it came from** in every tool
  that accepts one: `view_image`, `read_document`, `transcribe_audio`,
  `download_audio`, `analyze_audio_tone`, `delete_message` and
  `mark_read`. They previously sent every link to the primary
  workspace and failed with `channel_not_found`. A fallback to the
  primary for an unknown host is now stated in the error. ADR 110.
- **Truncation budgets count characters, not bytes** in search results
  and decision lines; a byte cut split multi-byte characters and
  rendered U+FFFD. `LogChannelDigest` no longer mutates its input.
  ADR 108.

### Added

- `mark_read` accepts `workspace`, and reports its target without a
  doubled `#`.
- `config.APIURL`, a test-only seam for pointing the Web API at an
  `httptest` server; it has no environment binding. ADR 107.

### Tests

- Coverage 56.1% → 93.5%. A history fake that pages like the live API
  (`pgHistory`); earlier fakes ignored `oldest`, `latest` and `limit`,
  which is why the paging defect passed every test. ADR 109, 111.

## [1.50.0] - 2026-09-17

### Fixed

- **A reply counts as activity even when its parent predates the
  window.** `get_channel_digest` returned a blank result for a channel
  that was active: `conversations.history` yields only top-level
  messages, and thread expansion looked for parents *in the fetched
  page*, so a reply posted inside the window to a thread started before
  it had no anchor — `conversations.replies` needs a root timestamp.
  The reply was invisible at any `hours` setting that did not happen to
  reach back to the parent. Discovery now extends 7 days before the
  window while only in-window messages render; `latest_reply` decides
  which threads moved, so no extra API call is spent on stale ones, and
  the call count and per-channel cap are unchanged.

- **An empty digest says so.** With nothing to render the digest
  returned `""`, which reaches the caller as a blank tool result and is
  indistinguishable from a failed call. It now returns `(no activity)`.
  Token efficiency is entirely `WithOmitEmpty`'s job, which the sweep
  passes — sweeps still drop quiet channels unchanged.

- **Without `with_replies`, a windowed digest with no top-level
  messages now reports how many threads received replies** instead of
  returning nothing. The count comes off the page already fetched, so
  it costs nothing. See ADR 106.

## [1.49.0] - 2026-09-17

### Fixed

- **PDF extraction picks the reading that produced words.** 1.48.0
  tried the /ToUnicode mapping first and fell back only if it missed a
  quality bar. A document whose body text uses simple fonts still ships
  a small CMap — a bullet, a trademark sign — so that first reading
  cleared the bar with a page of symbols while several hundred thousand
  characters sat in the reading never tried. Both readings now run and
  the one with more word-shaped runs wins, which is correct for both
  document classes rather than for one of them.

- **A wrong reading is no longer reported as success.** The quality
  check asked whether output was mostly printable with a few dozen
  letters; a wrong reading passes both, because it produces characters
  and not words. It now counts runs of letters, and control bytes are
  stripped from the output rather than counted against it.

- **Embedded fonts and images no longer leak into the text.** They
  inflate exactly like page content and contain `(` and `<` bytes by
  chance, appending a tail of noise. Streams are now classified by
  their own dictionary, parsed backwards from the `stream` keyword by
  matching brackets — a fixed byte window reaches into the preceding
  object and discarded whole pages whose content stream followed a font
  descriptor. See ADR 105.

## [1.48.0] - 2026-09-17

### Added

- **`read_document` reads PDFs.** It was the one accepted type that was
  never flattened: the file was downloaded, left on disk and reported
  by path. PDFs are now extracted inline through the document's own
  `/ToUnicode` table, which is what makes a subset-embedded font
  readable — those put glyph indices in the content stream rather than
  characters, so reading the bytes directly yields plausible English
  and mangled everything else. Line breaks follow the text baseline,
  since a generator may position every glyph individually or wrap each
  word in its own text object. No new dependency. See ADR 104.

### Fixed

- **PDFs stopped accumulating, and stopped bypassing redaction.** Being
  the only type left on disk, a PDF was also the only one that never
  reached `export.Redact` — one carrying key material was handed back
  as a path to a file that still contained it. Extracted text now goes
  through redaction and truncation like every other document, and the
  file is deleted once read. A PDF with no text layer still falls back
  to the saved path, because then the file is the only way to read it.

- **Downloaded attachments are created 0600**, matching the mode this
  codebase already uses for written exports, rather than `os.Create`'s
  0666-and-umask.

## [1.47.0] - 2026-09-17

### Fixed

- **The drill-in stopped clipping.** `get_message` promises full text
  and is documented as the drill-in for any `(+N chars)` preview, but
  for a message with an empty `text` field it rendered the lifted
  payload through the digest's renderer and so capped it — the one
  tool that exists to reveal a clipped body clipped it again, with
  nothing deeper to point at. It now renders the payload whole; the
  digest keeps its cap. This matters most for a forwarded message,
  which carries its entire body in an attachment: when the original
  sits in a conversation the reader cannot open, the payload on the
  forward is the only reachable copy of that text.

- **Truncation no longer splits a character.** Both truncation sites
  cut with a byte-index slice, which splits the final multi-byte rune
  and leaves a replacement glyph at the end of any non-ASCII line, and
  counted the remainder in bytes while labelling it `chars`. A single
  rune-safe helper now does both, so every rendered line is valid
  UTF-8 and every `(+N chars)` counts characters. See ADR 103.

## [1.46.0] - 2026-09-17

### Fixed

- **A mention in a channel is no longer invisible.** `get_mentions` and
  the unread sweep's thread-mention backstop both searched `to:me`, on
  the documented premise that it matches "DMs to you, plus `<@SELFID>`
  mentions". It does not. Slack scopes `to:` to the message's
  recipient, which in practice means DMs, so a channel message tagging
  the operator was never returned by either path — the tool answered
  "no mentions" while a direct ask sat unanswered in a channel, and the
  more DM traffic an account carried the more complete that empty
  answer looked. Both paths now also search the operator's `@handle`,
  which is what Slack's index matches a channel tag by, and merge the
  two result sets. Messages the operator wrote themselves are dropped,
  since the handle query matches those too, and `limit` now bounds the
  merged set rather than each query. See ADR 102.

## [1.45.0] - 2026-09-15

### Fixed

- **`get_thread` honours the permalink's workspace.** `get_message`
  already routed a pasted link to the workspace its host belongs to;
  `get_thread` resolved against the primary instead, so a link copied
  out of a second workspace came back `channel_not_found` — an error
  that names the channel and therefore reads as "this thread does not
  exist" rather than "wrong workspace". Both tools now use the same
  router, and the thread header reports when the workspace was
  inferred. Its header also stopped doubling the sigil (`##name`,
  `#@person`), the same defect ADR 099 closed for digests. See ADR 101.

- **File lookups resolve DMs by handle.** `view_image`,
  `read_document`, `download_audio` and `transcribe_audio` resolved a
  `channel` + `timestamp` pair through the channel-only resolver, so
  `@handle` and a bare `U…` id — the shapes this server's own DM
  headers print — failed as `channel #@handle not found`, with a sigil
  the caller never typed. They now use the same conversation resolver
  the tools' own latest-mode already used a few lines above.

- **A forwarded message no longer reports itself as empty.** Slack
  renders a forward as an attachment carrying the original's timestamp
  and author, with no file of its own — and `goslack.Attachment` has no
  `Files` field at all, so the forwarded file is unreachable from the
  forwarding message. `view_image`, `read_document` and
  `download_audio`/`transcribe_audio` answered "this message has no
  matching attachment", which is true of the message and false of the
  visible file preview the caller is looking at, sending them to debug
  the download path instead of opening the original. They now detect
  the forward, name the original's `ts`, and point at the direct file
  URL — the one route that does resolve. See ADR 100.

- **`get_message` reads attachment payloads.** A message with empty
  `text` was reported as `chars: 0` and nothing more, while
  `get_channel_digest` rendered the same message's content correctly.
  Bot notices and forwards both land in that shape. `get_message` now
  renders the payload when the text is empty and flags a forward
  explicitly, so the two tools stop contradicting each other.

## [1.44.0] - 2026-09-14

### Added

- **`get_channel_digest` can hand back an addressable key.** A digest
  line carried no `ts` and no permalink, so a message could be read but
  not cited, re-fetched, or linked — and recovering it meant searching
  its own text back out of the workspace, which fails precisely when
  the body was truncated or the wording is not distinctive. The new
  `with_ts` flag appends `ts=<timestamp>` to each top-level line, which
  is exactly what `get_message` takes alongside the channel. Off by
  default; default output is unchanged byte for byte. See ADR 099.

### Fixed

- **Digest headings no longer double their sigil.** The heading was
  `"#"+ref`, which rendered `#devops` as `##devops` and the DM
  `@person` as `#@person`; a bare conversation id got a sigil it has no
  business carrying. A channel now gets exactly one `#`, a DM keeps its
  `@`, and an id stands as written.

## [1.43.0] - 2026-09-11

### Fixed

- **A DM search hit no longer poses as a channel.** Slack returns no
  channel name for a direct message — it parks the counterpart's user
  ID in that field — so every DM hit came back labelled `#U…`: a
  channel that does not exist, named after a raw ID, rendered with the
  same glyph as a real channel. `search_messages` now reads the
  conversation ID, renders DMs and group DMs behind `@`, and resolves
  the parked ID to a handle in one batched lookup. A sweep that spans
  channels and DMs is now readable in a single pass. See ADR 097.

- **`get_channel_digest` documents the window it actually returns.**
  The `before` bound includes the day it names, but the tool
  description called it an "exclusive day end" and the doc comment
  claimed `after=2026-04-30 before=2026-05-01` was one day — it is
  two. A caller trusting either description silently received a
  different window than the one asked for, with no visible error.
  Behaviour is unchanged; both descriptions now say that each named
  day is included, and a test pins the single-day case. See ADR 098.

## [1.42.0] - 2026-09-07

### Added

- **Bot payloads render their text instead of a count.** Alert feeds,
  scanner reports and billing notices post with an empty `text` field
  and put everything a human reads into an attachment. Those rendered
  as `[attached: 1]`, so the only way to learn what one said was to
  open Slack. The renderer now lifts `title`, `text`, fields and nested
  blocks out of each attachment, falling back to Slack's own `fallback`
  summary only when the structured fields are empty. Identical strings
  collapse, output is capped with an exact overflow count, and the
  counter survives for payloads that genuinely carry no prose so a line
  is never silently empty. See ADR 092.
- **`list_users` leads each row with the Slack ID.** Payloads carry IDs,
  the roster listed only handles, so an unresolved `<@U…>` had no route
  back to a person. See ADR 096.
- **Rendered clock times name their zone.** The unread-summary header
  carries `times: <zone> (UTC±HH:MM)`, so times copied into an incident
  timeline or compared against UTC logs can be lined up without
  guessing the offset. See ADR 095.

### Fixed

- **A failed name lookup is no longer permanent.** Any error resolving a
  user ID was written into the success cache, so one transient
  rate-limit pause pinned that person to a raw `U…` on every surface for
  the rest of the session, with no indication anything had failed.
  Failures now live in a separate map honoured for one minute: inside
  the window the ID is returned without an API call, after it the
  lookup is retried, and a success clears the record. See ADR 093.
- **External documents are refused before the fetch.** A file linked in
  from a third-party service looks like an upload in every visible
  field, but its content lives elsewhere, so downloading it returned a
  bare `401` — the same status a genuine Slack permissions problem
  gives, sending the reader after tokens and channel membership that
  were never the cause. These are now detected from metadata, named
  with their service, and answered with the link instead of an error.
  Listings mark them in place. See ADR 094.

### Changed

- `renderUserRows` split out of the `list_users` handler as a pure
  function so the row format is testable without a live roster fetch.

## [1.41.2] - 2026-09-03

### Fixed

- **File downloads fall back to the user token when the bot is refused.**
  `read_document` could classify a file correctly and still return `401
  Unauthorized` for a document the operator had open in their own Slack
  client: downloads authenticated as the bot, and a bot is only a member
  of channels it was invited to. HR material, review forms and board
  documents live in private channels and group DMs — exactly where the
  bot is not. Only auth refusals retry (a 404 is 404 for both tokens),
  the fallback never repeats an identical request when one token serves
  both roles, and the sink is reset before the retry so a partial body
  cannot be appended to. See ADR 091.

## [1.41.1] - 2026-09-03

### Added

- **`.xlsm`, `.xltx` and `.xltm` read like `.xlsx`** — same ZIP-of-XML
  container, so declining them was an arbitrary gap.

### Changed

- **Legacy `.xls` is recognised and explained instead of being sent to
  `view_image`.** It is an OLE2/BIFF binary, unrelated to `.xlsx`, and a
  partial reader for it would emit plausible but wrong numbers — so it
  is declined deliberately, with the reason and a one-step fix. The note
  is derived from the file's bytes: OLE2 magic confirms a real legacy
  workbook, a `PK` header reports an OOXML file with the wrong
  extension. See ADR 090.

## [1.41.0] - 2026-09-02

### Added

- **`read_document` reads `.xlsx` workbooks**, flattened per sheet and
  **with their cell comments** — a spreadsheet sent for review carries
  the review in its comments, so extracting only the grid would drop the
  part worth reading. Parsed with `archive/zip` + `encoding/xml` rather
  than a spreadsheet library: this server is public and parses files
  other people hand it, so the dependency it does not have is attack
  surface it does not have. Dates render as serial numbers rather than
  guessed formats. Capped at 20k cells / 64 columns, reported when hit.
  See ADR 089.

## [1.40.1] - 2026-09-02

### Added

- **Releases publish themselves.** `.github/workflows/release.yml` fires
  on a `v*` tag and creates the GitHub Release from that version's
  `CHANGELOG.md` section, read through the new
  `scripts/changelog-section.sh` so the notes on GitHub and in the repo
  share one source. A tag with no changelog entry fails the workflow
  rather than publishing empty notes; re-running on an existing release
  updates it. Releases had drifted seven tags behind because publishing
  was manual.
- **`.github/dependabot.yml`** watches Go modules and the pinned GitHub
  Actions weekly, targeting `dev` (everything reaches `main` by
  fast-forward). Minor and patch updates are grouped into one PR;
  majors stay separate.

See ADR 088.

## [1.40.0] - 2026-09-01

### Fixed

- **Thread replies whose parent is out of window are no longer dropped.**
  A sweep would report "N thread replies" in its header and render none
  of them: `ChannelDigest` is driven by top-level messages, so a channel
  whose only new content was replies to an older parent collapsed to ""
  under `WithOmitEmpty` and was skipped — after the counters had already
  counted it. This hides escalations specifically, since an escalation is
  usually a reply to a report filed hours earlier. Such replies now
  render as their own block, ordered by parent timestamp and labelled
  with the parent's time. `WithOmitEmpty` still drops a genuinely empty
  channel. See ADR 087.

## [1.39.0] - 2026-09-01

### Fixed

- **`read_canvas` resolves mentions.** It was the only read surface that
  did not, so a canvas came back as raw `@U…` ids — and directly
  contradicted the unread summary, which flags a canvas as *mentioning
  you* and then left no way to find where. Canvases download as HTML and
  the flattener strips tags, taking `<@U…>`'s angle brackets with them,
  so the new `format.RenderCanvasText` resolves the bare form too.
  Message rendering is unchanged: `RenderText` still ignores bare
  mentions, and a test holds that line. Unresolvable ids are left as-is
  rather than guessed. See ADR 086.

## [1.38.0] - 2026-09-01

### Fixed

- **The `pre-push` hook now scans the commits being pushed, not all of
  history.** Git hands a pre-push hook the exact range on stdin;
  `sweep.sh` gained `--range` to use it. Scanning all history meant the
  first deny-list pattern matching an already-published string blocked
  *every* subsequent push, for content the developer could not affect —
  leaving only `--no-verify` or a weaker deny-list as exits. `make
  sweep-history` still audits the whole object store, which is the right
  scope before publishing a repo or after a rewrite. Amends ADR 083;
  see ADR 085.

### Changed

- **A channel that cannot be resolved now names the closest matches.**
  `channel #orbit-relay not found` becomes `channel #orbit-relay not
  found — did you mean #orbit-relay-alerts, #orbit-relay-monitoring?`
  The lookup already walked and cached every channel in the workspace
  before failing, so the suggestions cost nothing extra. Ranking follows
  how people actually miss: shorthand prefixes first, then containment,
  then a bounded edit distance for typos. Unrelated input still gets a
  bare "not found". See ADR 084.

## [1.37.1] - 2026-08-31

### Added

- **`make hooks`** installs a tracked `pre-push` hook that runs the full
  sweep (`--history`) before every push. The deny-list is untracked by
  design, so CI can only run the shapes-only scan; putting the list in
  an Actions secret was rejected because this repo is public and the
  list's contents are themselves the sensitive part. The full scan now
  runs where the list already lives. `git push --no-verify` remains the
  visible override; no env-var bypass was added.

### Fixed

- **`scripts/sweep.sh --history` now scans reachable objects only.**
  `--batch-all-objects` also read unreachable ones, so staging a secret
  and then correctly unstaging it left a dangling blob that blocked
  every push until gc ran. A push publishes what is reachable from refs;
  that is now what gets scanned. Found by the new hook's own negative
  test before it shipped.

See ADR 083.

## [1.37.0] - 2026-08-31

### Fixed

- **`read_document` reads `.log`, `.conf` and other octet-stream
  attachments.** Classification gained a third tier — the filename —
  consulted only when the mimetype is generic. Slack serves anything
  outside its own extension table as `application/octet-stream` with
  `filetype: binary`, which is the normal shape of operational evidence,
  and both earlier tiers rejected it. An explicit `image/*`, `audio/*`,
  `video/*` or zip mimetype still wins over a misleading extension.
- **`list_only` no longer omits attachments it cannot read.** It
  filtered before rendering, so an inventory of a conversation looked
  complete while silently dropping every non-text file. All attachments
  are now listed, with the non-text ones marked and pointed at
  `view_image` / `transcribe_audio`. Reads still filter.

### Security

- Rendered documents pass through `export.Redact` before truncation, so
  key material in a newly-readable `.ovpn` or `.conf` never reaches the
  transcript. The number of redacted spans is reported, never silent.
- **Credential-shaped test fixtures are assembled at runtime** instead of
  written as literals. They were never usable secrets, but a scanner
  matches on shape, not validity, and this repository is public.
- **`scripts/sweep.sh` no longer honours `sweep:allow` in the working
  tree.** With the fixtures assembled, the exemption had no users, so a
  credential shape in a tracked file now always fails — the guard has no
  escape hatch left to reach for. The marker survives for `--history`
  only, where the old blobs are immutable; deny-list patterns still
  apply to marked lines even there.

See ADR 081 and ADR 082.

## [1.36.0] - 2026-08-25

### Added

- **`get_message`** — fetch ONE message verbatim: full text with no
  truncation, plus the metadata every preview drops (absolute time,
  edited flag, reactions with counts, files, thread position, rune
  count). The drill-in for any "(+N chars)" preview. Pass a permalink —
  the workspace is auto-detected from the link's host via the cached
  auth.test URL — or channel + ts. A thread reply resolves through its
  own thread_ts and shows the parent as one capped context line.
  Requested by the tool's second user. See ADR 080.

## [1.35.0] - 2026-08-19

### Changed

- **`scripts/sweep.sh` now fails closed.** A missing or empty
  `.sweep-patterns.local` exits 2 instead of scanning a subset and
  printing "clean" — the reduced scan is now the explicitly named
  `--shapes-only`. Adopts the established sweep contract:
  tracked `.sweep-patterns.example` template, `CS:` prefix for
  case-sensitive patterns, tracked-file count printed on success, and
  plain `grep` over `git ls-files` rather than `git grep`.

  The `sweep:allow` marker is now **partial** — it exempts a line from
  the credential-shape rules only, never from the deny-list.

### Added

- `--quiet` reports `file:line` without the matched text, for public CI
  logs that a history rewrite can never reach.
- A CI sweep job. With the `SWEEP_PATTERNS` secret it scans full history;
  without it, credential shapes only, and it announces which.

See ADR 079, which supersedes the CI consequence of ADR 076.

## [1.34.0] - 2026-08-18

### Fixed

- **Bot feeds no longer evict human channels under `max_chars`.**
  `RankUnread` based the rank on raw message volume plus an urgency
  score that rewards `error`/`failed`/`alert` — the two things a
  machine-driven channel is made of. A fifty-line alert feed outranked
  every low-volume human channel and pushed them into the omitted-by-cap
  footer.

  Adds `feedPenalty`, a rank tier below ordinary channels, symmetric to
  the existing DM tier above them. `IsBotFeed` reuses the log/git/
  low-signal detectors the renderer already applies, so the ranker and
  the renderer cannot disagree about what a feed is. `mentionBonus`
  still stacks: a ping inside a CI channel surfaces, it just ranks below
  a ping from a person. See ADR 078.

### Changed

- The `max_chars` footer lists each omitted channel with its unread
  count, so a drill-in can be chosen rather than guessed.

## [1.33.0] - 2026-08-18

### Added

- **`export_conversations`** — appends conversations to a local
  append-only JSONL corpus and returns the path. Capture is lossless:
  thread structure, reactions with their actors, edit flags, attachment
  refs, derived permalinks, and `reply_count` vs `replies_fetched`.
  Credential-shaped spans are replaced with a stable hash placeholder by
  default. Selection defaults to channels the operator posted in.
  Re-running over an overlapping window adds nothing. See ADR 077.

- `UnreadService.TeamURL` and `UnreadService.ParticipationChannels`.

## [1.32.0] - 2026-08-18

### Added

- **Canvas activity in `get_unread_summary`** — new `canvas_hours`
  parameter (default 24, 0 = off) reports canvases updated since the
  cursor and flags the ones that @-mention the operator.

  A canvas edit produces no channel message: Slack notifies whoever is
  tagged inside the document, but `conversations.history` has nothing to
  return and `search.messages` does not index canvas bodies. Every
  existing backstop reads messages, so a tag added inside a canvas was
  structurally invisible to the sweep.

- `CanvasService.RecentCanvases` — workspace-wide canvas delta over a raw
  `files.list` call. slack-go's `File` drops the `updated` field, which
  makes an *edited* canvas indistinguishable from an untouched one
  through the typed SDK; this decodes it directly. Requires the user
  token (a bot token only sees canvases in channels it joined).

### Notes

- The canvas section is emitted even when there are no unread messages —
  a canvas edit can be the only thing that happened.
- When `after=` is passed it wins over `canvas_hours`, so canvases follow
  the same delta as messages.
- Only the newest 6 changed canvases are downloaded to check for a
  mention; the rest are listed as `body not checked`.
- See ADR 075.

## [1.31.0] - 2026-08-12

### Added — `read_document` accepts PDFs
Two decks arrived in a channel as PDF and the tool answered "no matching
attachment", because it only accepted text types. A PDF is a document in
every sense that matters, and it is the format proposals and decks
actually circulate in. PDFs are now downloaded and returned as a local
path rather than flattened: parsing PDF in Go would mean a dependency and
a lossy extraction that drops layout, tables and figures, when the caller
already has a reader that renders them properly. Text documents are
unchanged, still rendered inline and deleted straight after. The strict
sign-in-page guard deliberately keeps applying to PDFs. See ADR 074.
619 → 621 tests.

## [1.30.0] - 2026-08-10

### Fixed — a thread you are actively watching no longer vanishes from the sweep
A delta pull reported "all caught up" while the incident thread being
followed had grown from 3 messages to 15. Cause: `Unread` pulls history
from `last_read`, and `fetchReplies` only walks thread parents found in
that result, so a thread whose parent is already read is structurally
invisible however active it is. Reading a channel permanently removed its
existing threads from the sweep, and the three earlier backstops (057,
062, 064) each worked around that rather than removing it.

History is now pulled from `min(last_read, now - 12h)` and the full page
is used as the parent list, while the unread message list keeps its exact
previous meaning. Pure `activeThreadParents` keeps only parents whose
`latest_reply` is newer than `last_read`, using a field Slack already
returns, so the wider window costs one larger page rather than extra
calls. See ADR 073. 618 → 619 tests.

## [1.29.0] - 2026-08-10

### Fixed — `read_document` can reach the document that is not the newest
First real use of 1.28.0 hit the next wall: two documents posted three
minutes apart, and latest-mode could only return the later one — the
earlier was unreachable without hunting down its message timestamp by
hand. `read_document` now takes `match` (case-insensitive filename
substring), `limit` (default 1), and `list_only`, matching the selector
shape `read_canvas` already uses. Selector mode engages only when one of
them is set and no permalink/timestamp was given; naming an exact message
still wins. A `match` that hits nothing errors with the needle quoted and
points at `list_only`, rather than silently falling back to the newest
file. Underneath, `RecentFileMessages` collects candidates from the top
level and recent threads, de-duplicates by timestamp and sorts
newest-first; `LatestFileMessage` keeps its one-call short-circuit.
See ADR 072. 614 → 618 tests.

## [1.28.0] - 2026-08-10

### Added — `read_document`: text attachments are finally readable
Pictures had `view_image`, sound had `transcribe_audio`, and documents —
the form decisions actually circulate in — had nothing, so a colleague's
"tell me what you think" about two exported HTML files could not be
answered from inside the session. `read_document` resolves an attachment
the same way the audio tools do (permalink, file URL, channel +
timestamp, or newest-in-conversation with an optional `from` filter) and
returns it inline: HTML flattened to plain text, everything else as-is.
Accepts `text/*`, textual `application/*`, and Slack's own `filetype` for
snippets that ship without a mimetype. Temp files are deleted before
returning. Truncation at `max_chars` (default 40000) is always reported,
never silent.

### Fixed — an HTML attachment is no longer reported as a missing scope
`downloadFiles` treated any HTML body as proof that the token lacks
`files:read`, since Slack serves its sign-in page with HTTP 200. Correct
for audio, video and images; wrong for an `.html` file, which would be
rejected for being what it is. For attachments expected to contain text
the check is now "looks like Slack's sign-in page" (HTML doctype plus a
login marker) instead of "looks like HTML"; binary attachments keep the
stricter rule. See ADR 071. 607 → 614 tests.

## [1.27.0] - 2026-07-31

### Fixed — "newest voice note" now looks inside threads
Latest-mode (`transcribe_audio`, `analyze_audio_tone`, `download_audio`
with a channel and no timestamp) answered "no recent message with a
matching attachment" for a note sitting in that very DM, because
`conversations.history` returns top-level messages only and the note was
a thread reply. Only the permalink path worked. When the top level has no
match, the recent threads are now walked (up to 12, newest-first) and the
newest qualifying reply wins, compared by timestamp rather than by first
hit; the `from` filter applies inside threads too. The common case still
costs one history call. See ADR 070. 604 → 607 tests.

## [1.26.0] - 2026-07-31

### Fixed — the actual cause of truncated transcripts: the `-nt` flag
1.24.0 and 1.25.0 each fixed a real failure mode, but neither was the
one biting: the clip carried a single audio stream at -22 dB mean, and
the silence guard never fired. Running the pipeline by hand showed
whisper finishing 87 seconds of audio in 1.0 second — dropping flags one
at a time pinned it on `-nt` / `--no-timestamps`, which in whisper.cpp
1.9.x collapses the decoder into a few repeated tokens and stops after
the first segment. The result is not an error but a short, confident,
well-formed string that reads like a transcript. `-nt` is gone; whisper's
timestamped segments are now converted to flowing text in Go, and a
regression test forbids the flag from returning. See ADR 069.
601 → 604 tests.

## [1.25.0] - 2026-07-31

### Fixed — transcription now mixes every audio stream
Follow-up to 1.24.0: the clip that "had no sound" did contain speech.
Screen recordings and huddles often carry two audio streams (system +
microphone), and the conversion let ffmpeg pick one, so a mic on the
non-default stream extracted as silence. The converter now counts audio
streams (ffprobe) and mixes them all
(`amix=inputs=N:duration=longest:normalize=0`); single-stream files keep
the previous command exactly. Also: `download_audio` now accepts video
attachments, so a huddle/clip permalink no longer resolves in
`transcribe_audio` but fails in `download_audio`. See ADR 068.
598 → 601 tests.

## [1.24.0] - 2026-07-31

### Fixed — silent recordings no longer return hallucinated transcripts
`transcribe_audio` answered a 1:27 clip with three repeated tokens and
presented them as speech; the recording had no microphone track, and
whisper hallucinates on silence. Every pipeline step "succeeded", so
nothing flagged the output as fabricated. The converted WAV is now
measured with ffmpeg `volumedetect` first: below -50 dBFS mean the call
fails with the measured level and the likely cause, and whisper never
runs. Fail-open by design — an unreadable measurement still transcribes.
See ADR 067. 595 → 598 tests.

## [1.23.0] - 2026-07-30

### Fixed — list_scheduled_messages no longer implies an empty queue
The tool reported "no scheduled messages" while the operator had 5
messages scheduled from the Slack client — a false negative.
`chat.scheduledMessages.list` only returns messages scheduled **via the
API**; UI-scheduled ones live in Slack's drafts store and are
unreachable with an xoxp token (same dead end as
`subscriptions.thread.*`). The empty case now says "no API-scheduled
messages" with the caveat and points to Slack → Drafts & sent, and the
tool description forbids reporting the queue as empty from this tool
alone. See ADR 066. 594 → 595 tests.

## [1.22.0] - 2026-07-29

### Changed — with_replies defaults per conversation kind
Reading a DM with `get_channel_digest` missed the counterpart's
substantive reply when it lived in a thread: `with_replies` defaulted to
false everywhere. It now defaults **ON for DMs** (a thread reply there
IS the conversation) and stays **OFF for channels** (fan-out cost); an
explicit argument always wins. `isDMRef` decides from the reference
shape alone — no API call. See ADR 065. 593 → 594 tests.

## [1.21.0] - 2026-07-29

### Fixed — answered-DM suppression treats threads as separate lanes
A counterpart's live question posted as a **thread reply** was invisible
to the answered-DM probe (`conversations.history` returns top-level
only), so a DM got hidden just because the operator's newest *top-level*
message — on an unrelated topic — was later in wall-clock time.
`isAnsweredDM` now checks every thread first via pure
`threadEndsWithLiveCounterpart`: any lane whose newest substantive
message is from the counterpart keeps the DM visible. Uses the
already-fetched replies — zero extra API calls. See ADR 064.
591 → 593 tests.

## [1.20.0] - 2026-07-27

### Fixed — DM bodies no longer truncated to "(+N chars)" in the sweep
get_unread_summary truncated every body to the 280-char preview — fine
for channels, wrong for DMs, where amounts/deadlines/asks live (a
billing DM showed "(+866 chars)", forcing a full_text re-fetch). DM
channels now render at a generous 1500-char cap (`dm_full_text`, default
true); channels stay compact. New `format.WithMessageLimit(n)` powers
it. Bounded on purpose — unbounded would risk a wall-of-text DM being
dropped by the budget cap entirely. See ADR 063. 589 → 591 tests.

## [1.19.0] - 2026-07-24

### Fixed — answered-DM detection sees through ack tails
Root cause of "sweep doesn't see my replies": for actively-answered DMs
the search-based backstops re-inject counterpart messages (search never
returns your own), and ADR 059's suppression missed the most common
ending — you answer, they close with "Спасибо! Прилетел". The probe now
reads a 5-message window and treats a DM as answered when your reply is
followed only by closing acks; shared `isClosingAckText` gains a narrow
two-word ack+tail tier (also used by drop_closing_acks), while
ack-plus-content ("спасибо за информацию, посмотрю") stays live. See
ADR 062. 588 → 589 tests.

## [1.18.0] - 2026-07-23

### Added — canvas selectors: date / match / list_only
Meeting notes live in per-meeting canvases titled with a date
("22.07.2026 Tech Meet"). `read_canvas` now takes `date` (YYYY-MM-DD,
matched against common title spellings incl. unpadded), `match` (title
substring) and `list_only`, applied over the channel's full canvas set
(shared files ∪ tab canvas). A miss returns "no canvas matching …;
available: <list>" as a normal answer — one call resolves "did the
meeting notes for day X land?" either way. See ADR 061. 585 → 588 tests.

## [1.17.0] - 2026-07-22

### Fixed/Added — canvas lookup cascade in read_canvas
"No canvas attached" on a channel that visibly held one: canvas
visibility on conversations.info differs between bot and user tokens,
and a "canvas in the channel" is often a standalone document shared as a
file — invisible to properties.canvas entirely. New CanvasService tries
both identities for the channel canvas tab, then falls back to
`files.list types=canvas` (user identity first), rendering the newest
shared canvas through the same download path. See ADR 060. 584 → 585
tests.

## [1.16.0] - 2026-07-22

### Added — answered-DM suppression in get_unread_summary
Slack advances `last_read` on client focus, not on send — a DM answered
from a notification stays "unread" server-side and re-surfaced the
counterpart's questions as pending after the operator had already
replied. The sweep now probes each DM's actual newest message
(`history limit=1`, immune to last_read lag) and **suppresses DMs where
the operator holds the last word** to a one-line note
(`N answered DM(s) hidden: @a — pass show_answered=true to include`).
Fail-open on probe errors; skipped when `dm_window_hours` explicitly
requests already-read DM recaps. See ADR 059. 581 → 584 tests.

## [1.15.0] - 2026-07-22

### Added — read_canvas: read a channel's canvas document
A Slack canvas is a file-backed document hung off a channel, not a
message, so every history-based tool was blind to it — teams' runbooks,
on-call rotations and process drafts live there. New **`read_canvas`**
resolves the channel (reusing ADR 054's `@handle`/`U…`/`#name`
resolution), reads `conversations.info` → `properties.canvas.file_id`,
then fetches the body like any Slack file (`files.info` → download
`url_private` via the audio pipeline's `DownloadFile`). Pure
`canvasToText` renders HTML canvases to text and passes markdown/plain
through, with a 200 KB cap. Read-only; no new client contracts. Needs
`files:read` (already required by audio/image). See ADR 058. 577 → 581
tests.

## [1.14.0] - 2026-07-21

### Added — with_replies: thread drill-in for get_channel_digest
`conversations.history` returns only top-level messages, so a channel
whose real content lives in threads (a huddle's discussion, a request
answered in replies) rendered as bare `(N replies)` counters — the
digest *said* there were replies but couldn't show them, and Slack
search lags on fresh thread replies so `get_user_messages` missed them
too. New **`with_replies`** (default false) fetches every thread in the
window and inlines the replies as `↳` lines (reuses the unread sweep's
render path); `thread_preview_replies` caps per-thread depth (default
10). Best-effort per thread; one `conversations.replies` call per thread
only when enabled. Multi-channel digest / morning recap stay reply-free
by design (fan-out cost) — drill into one channel to expand. See ADR
057. 574 → 577 tests.

## [1.13.0] - 2026-07-20

### Added — @handle / user-id conversation refs in digest & thread tools
Reading a DM by person required search→extract-D-id→digest (observed ~6×
in one day). `get_channel_digest` and `get_thread` now accept a DM as
**`@handle`** or a **bare `U…`/`W…` user id** — including the `#U…`
shape the unread summary's own DM headers print — via a shared, pure
`classifyConversationRef` + the same `@handle→OpenDM` path the audio
tools use (ADR 046). `resolveConversation`/`resolveAuthor` moved to
`conversation.go`; new `slack.IsUserID`. Additive: channel names and
canonical ids behave exactly as before. See ADR 054.

### Added — combined per-workspace delta cursor
Multi-workspace pulls emitted one cursor per workspace but `after` took
a single ts — the delta loop had to min() them by hand, re-showing
messages in the faster workspace. Output now ends with one trailing
`cursor: primary=<ts>;secondary=<ts>` token; `after` accepts that combined
shape (exact per-workspace filtering) **and** the old plain ts. Quiet /
errored workspaces carry their cursor forward (never regresses). See
ADR 055.

### Added — get_mentions summary mode
`summary: true` returns operational-load aggregates instead of the hit
list: total, DM/channel split, per-sender and per-channel counts
(top-10 + "+N more"), composing with `pending_only` and riding the
dm_history backstop for saner counts than raw Slack search. Built for
"how often was I pinged, by whom" reporting. See ADR 056.

567 → 574 tests across the three features.

## [1.12.0] - 2026-07-20

### Fixed — get_mentions no longer misses just-arrived DMs (search lag)
`get_mentions` found messages via Slack's `to:me` search, whose index
**lags on DMs** — a message the other party sent minutes ago was often
missing, so a fresh DM reply was silently dropped (history-based tools
saw it immediately). New **DM history backstop** (`dm_history`, default
true): after the search, `buildMentions` folds in recent DM history
(`RecentDMActivity`, real-time) as synthetic hits — from others only,
deduped by channel+ts (real hit wins), re-sorted newest-first. Synthetic
permalinks carry `?thread_ts` so `with_context`/reply-parsing behave
identically. `pending_only`/`strict_mention`/`with_context` unchanged.
`dm_history=false` restores search-only speed. Not an slk-mcp bug (it's
the search backend) but closes the reliability gap. See ADR 053.
564 → 567 tests.

## [1.11.0] - 2026-07-17

### Added — with_context for search_messages
A search hit is one isolated message — a `from:@user` search shows only
that user's lines, never the reply it answered, which makes a hit easy to
misread out of context. `search_messages` gains **`with_context`** (bool)
+ **`context_messages`** (int, default 3), reusing the `get_mentions`
machinery to inline a few messages before (`↳`) and after (`↪`) each hit.
Off by default (output unchanged); one/two `history` calls per hit only
when enabled. Not a bug fix — `search_messages` worked correctly — but it
closes the isolated-hit misread failure mode. See ADR 052.

## [1.10.0] - 2026-07-16

### Added — surface new replies in threads you started or replied in
`get_unread_summary` missed a class of unread: a colleague answering a
thread **you started** (or already replied in) **without @-mentioning
you**. Slack marks a channel unread only for new top-level messages;
`UnreadAll` only fetches replies for unread parents (yours is read); and
the `to:me` mention pass only catches @-mentions — so the reply fell
through every pass. New **own-thread backstop** (`own_thread_hours`,
default 24): `search from:me` finds the threads you're active in, then
surfaces replies from others **newer than your last message** in each
(pure `unseenAfterMine`). Merged via the existing thread-mention merge
(augment, never replace). Needs `Self()`; degrades to no-op without a
search backend. See ADR 051. 560 → 564 tests.

## [1.9.0] - 2026-07-15

### Added — list_scheduled_messages: see what you have queued to send
The digest shows what came in; nothing showed what you have queued to go
**out**. New read-only **`list_scheduled_messages`** over
`chat.scheduledMessages.list`: your pending scheduled messages with send
time, target channel, and a preview — you-global (empty `workspace` lists
across every configured workspace), soonest-first. Built on a per-identity
`ScheduledService` (user token; bot-only workspaces skipped). Not gated on
`SLACK_READ_ONLY` (reads nothing). Rune-safe previews (Cyrillic never
split). See ADR 050. Tool count 23 → 24. 554 → 560 tests.

### Note — thread-unfollow spike rejected
A prototype to silence reply notifications for a single thread was tried
and dropped: Slack's `subscriptions.thread.remove` returns
`not_allowed_token_type` for an OAuth (`xoxp`) token — it needs the
browser `xoxc` session token — so thread-level unfollow isn't viable
through the MCP. No `mute_thread` tool ships.

## [1.8.0] - 2026-07-15

### Added — set_dnd: pause/resume notifications (Do Not Disturb)
`set_status`/`set_presence` can *show* "do not disturb" but don't
actually silence notifications — that's Slack's DND snooze, a separate
surface. New **`set_dnd`** tool: `minutes>0` pauses notifications for
that long (`dnd.setSnooze`), `minutes=0` or `resume=true` ends the snooze
(`dnd.endSnooze`). Like status/presence it's you-global — an empty
`workspace` pauses notifications on **every** configured workspace in one
call. Built on the same user-token-only `DNDService` pattern (gated on a
user token; bot-only workspaces are skipped with a clear line). Needs the
**dnd:write** user scope; a token without it gets the scope-fix hint
instead of a bare `missing_scope`. See ADR 049. Tool count 22 → 23.
550 → 554 tests.

## [1.7.2] - 2026-07-15

### Added — reach a voice note posted as a thread reply
A voice note posted as a **thread reply** was unreachable from the thread
*root* permalink (the link you actually copy): the root message has no
attachment, and latest-mode can't see it either because
`conversations.history` excludes thread replies. Now when the message a
permalink/timestamp resolves to has no matching attachment,
`fetchFiles` falls back to scanning its **thread** (`conversations.replies`,
via the new `LatestFileInThread`) for the newest matching one — so
`transcribe_audio`/`download_audio`/`view_image`/`analyze_audio_tone`
read the reply straight from the thread-root permalink, no reply `ts`
needed. `from` stays ignored in permalink/timestamp mode. Purely additive
(a message that carries the attachment directly is unchanged; the scan
only runs where a hard error used to be). See ADR 048. 547 → 550 tests.

## [1.7.1] - 2026-07-14

### Fixed — workspace-aware scope diagnostics on the audio/image tools
A token missing **files:read** makes Slack serve its HTML sign-in page
(HTTP 200); a token missing **im:history / im:write / users:read** makes
latest-mode fail with `missing_scope`. Both surfaced as generic errors
that never said *which* workspace's token to fix — painful in a
multi-workspace setup (a voice note in a secondary-workspace DM failing
while the primary works). The file surface now decorates authorization failures with a
workspace-aware, actionable hint (mirrors `statusErrorHint`): the
HTML-guard returns a sentinel that `finishFetch` rewrites into a
`files:read` message naming the workspace, and Slack `missing_scope` /
bad-token errors get the exact scope list the pipeline needs. A narrow
classifier (`looksLikeScopeError`) ensures genuine not-found / transient
errors pass through verbatim — never reframed as a scope problem. No new
API calls (the failure is the cheapest scope probe) and no happy-path
change. See ADR 047. 542 → 547 tests.

## [1.7.0] - 2026-07-13

### Added — read the newest attachment straight from a conversation
`download_audio` / `transcribe_audio` / `view_image` /
`analyze_audio_tone` could resolve an attachment from a message
(permalink or channel+ts) or, since 1.6.0, a file URL — but the most
common ask is "read my last voice note in this DM," where you have
neither a ts nor a file link, only the conversation. `fetchFiles` gains a
**latest-mode**: pass a `channel` with no `permalink` and no `timestamp`
and it downloads the newest matching attachment in that conversation. A
`@handle` channel opens the DM (`OpenDM` via `conversations.open`); a new
`from` arg restricts by author — a `@handle`, or `"me"` for your own last
voice note (needs a user token). Newest-first selection over a 60-message
window (`LatestFileMessage`). One change, all four tools. The three
resolution paths (file URL, latest-mode, message) converge on a single
`finishFetch` tail. Selection and handle-matching extracted into pure,
unit-tested helpers (`selectLatestFileMessage`, `matchHandle`). Purely
additive — a `channel` + `timestamp` still hits the exact-message path.
See ADR 046. 536 → 542 tests.

## [1.6.0] - 2026-07-13

### Added — audio/image tools accept Slack file URLs
`download_audio` / `transcribe_audio` / `view_image` /
`analyze_audio_tone` resolved attachments only through a message
(permalink or channel+ts). But `search.messages` doesn't index an
empty-text voice memo, so the message ts can be unobtainable — the only
handle is the file's "Copy link" (`…/files/<user>/<F…>/name`).
`fetchFiles` now detects a file URL (`slack.ParseSlackFileURL`) and
resolves the attachment directly via `files.info`
(`MessageService.FileInfo`), skipping message lookup. One change, all
four tools — their `permalink` arg documents both shapes. Reuses the
confined-temp download (ADR 040); wrong-type links are reported, not
mishandled. ADR 045. 535 → 536 tests.

## [1.5.1] - 2026-07-10

### Changed — `analyze_audio_tone` pitch is now native Go (no aubio)
The optional aubio pitch path (ADR 043) turned out to pull ~1–2 GB of
Homebrew deps (the GCC toolchain + openblas + numpy) for one number.
Replaced with an in-process **YIN** f0 estimator over the PCM ffmpeg
already decodes — zero new system dependencies, and pitch is no longer
optional: it works wherever ffmpeg does. Reports mean f0, variability
(std — a second arousal signal), and voiced fraction. YIN is unit-tested
against synthetic tones (recovers 90/150/220/330 Hz within 2 Hz).
ADR 044. 532 → 535 tests.

## [1.5.0] - 2026-07-10

### Added — `analyze_audio_tone`: is the voice message calm or shouting?
`transcribe_audio` gives words, not delivery. `analyze_audio_tone`
measures vocal prosody so you can tell an even, controlled voice from an
agitated/shouting one — a signal a transcript can't carry. One ffmpeg
`astats,ebur128` pass yields the crest factor and the EBU R128 loudness
range (LRA); optional `aubiopitch` adds mean f0. The metric choice
matters: phone voice notes auto-normalize, so absolute loudness is
meaningless — LRA (loudness *spread*) and pitch survive normalization, so
those drive the read (low LRA + steady pitch = controlled; high LRA +
variable pitch = agitated). Reuses the download plumbing; ffmpeg-only
(independent of whisper), degrades to download when ffmpeg is missing;
ships the "proxy, not an emotion model" caveat in every result. ADR 043.
525 → 532 tests.

## [1.4.0] - 2026-07-09

### Added — `set_presence`: flip the dot without touching status
`set_status` can set presence too, but empty status text *clears* the
status — so "go away but keep my current status" meant re-issuing the
whole status with a hand-recomputed expiry (hit in real use: lunch
status up, then wanting the grey dot). `set_presence` (`away` bool,
default true; you-global like `set_status`) calls only
`users.setPresence` and leaves the status alone. `set_status` keeps its
combined AFK path; the two tools split cleanly — "change my status" vs
"just flip the dot." Shares gating with `set_status` (user token,
skipped under `SLACK_READ_ONLY`). ADR 042. 524 → 525 tests.

## [1.3.0] - 2026-07-09

### Added — `view_image`: see image attachments inline
The visual counterpart of `transcribe_audio`. Fetches a message's
`image/*` attachments (screenshots, photos, business cards) with the
server's token and returns them as **inline MCP image content** so the
model sees them directly — a follow-up to the `[🖼 …]` markers digests
already surface. Oversized images (> 6 MB) fall back to a local file
path instead of inlining; under the cap the temp file is removed once
its bytes are in the response. The result leads with a text summary
(count, sizes, skipped non-images) so it reads sensibly even before the
images render. Internally, the audio download plumbing was generalised
(`fetchFiles` / `downloadFiles` / `confinedTempPath` + a temp-filename
`prefix`) — audio filenames stay byte-identical. ADR 041.
520 → 524 tests.

## [1.2.1] - 2026-07-09

### Security (hardening) — confine `download_audio` write paths
Audit prompted by a sibling repo's path-traversal advisory
(yt-mcp GHSA-99mq-fjjc-6v9j). No exploitable equivalent here — the
download source is a Slack-resolved file object, not a caller URL, and
no tool reads-and-exfiltrates a local file. Closed one theoretical gap:
the temp write path sanitized the file name but interpolated the Slack
file ID raw. `confinedAudioPath` now sanitizes BOTH inputs and asserts
the result stays inside `os.TempDir()` (a `filepath.Rel` escape check),
so a write can never land outside the temp dir regardless of Slack's ID
format. Defence-in-depth, byte-identical filenames for real files, no
API change. ADR 040. 519 → 520 tests.

## [1.2.0] - 2026-07-08

### Added — `set_status`: custom status + presence (AFK)
Set/clear your Slack custom status (text + emoji + auto-expiry) and,
optionally, presence (away/auto). Three deliberate choices: (1) a
status is you-global, so empty `workspace` fans out to EVERY workspace
(the opposite of `post_message`) — you're away from all at once;
(2) the server owns the clock — `clear_after_minutes` computes the
expiry timestamp server-side so "AFK till tomorrow" doesn't depend on
the agent guessing wall-time; (3) presence is opt-in (`set_presence`)
and separable from status. Built on a user-token-only `StatusService`;
a bot-only workspace reports "skipped: no user token" instead of a
silent no-op. Registers only with a user token and outside
`SLACK_READ_ONLY`. ADR 039. 514 → 518 tests.

## [1.1.0] - 2026-07-07

### Fixed — `list_users` silently ignored `workspace`
The one reader missed by the ADR 027/029 workspace pass: it declared no
`workspace` argument, so MCP hosts passed the arg through and the tool
listed the PRIMARY workspace regardless. Now it fans out like
`list_channels` (empty = every workspace under `## [label]` headings,
named label = that workspace, unknown = error), and `with_activity`'s
per-user search runs against the correct workspace's index. Additive
argument ⇒ minor release under the ADR 037 contract. ADR 038.
513 → 514 tests.

## [1.0.0] - 2026-07-06

First stable release. **Compatibility contract (ADR 037):** SemVer
governs the machine surface — tool names, argument names/types/defaults,
call semantics, and env-var names. The **rendered output text is
expressly non-contractual** (it targets an LLM, not a parser) and will
keep evolving for density in minor/patch releases — do not regex the
body; use the typed args and structured tokens (permalinks, `cursor:`
ts, issue IDs). Folds in the unreleased 0.6.0 delta-cursor work.

### Added — workspace-aware `get_multi_channel_digest` / `get_morning_recap`
The last two read tools without a `workspace` argument now have one
(empty = every workspace, like the unread sweep). Single-workspace
output is byte-unchanged; multi-workspace nests each under a `## [label]`
heading, with channel resolution kept workspace-local. Closes the
surface asymmetry noted in ADR 034 so the 1.0 read surface is uniform.
ADR 036.

### Added — `get_unread_summary`: `after` delta cursor + `include_refs` gate
Token-effectiveness pass on the highest-traffic tool. Same-day re-pulls
re-emitted ~80% identical content and the always-on References block
(~100 IDs) cost tokens few callers used. Now:
- **`after`** (Slack ts) prunes messages/replies at or before it and
  drops emptied channels — but keeps a channel on a fresh reply to an
  old parent. Applied after the DM/thread-mention merges. Fail-open on
  unparseable ts.
- Each pull emits a `cursor: <newest ts>` header line; feed it back as
  `after` for a self-perpetuating delta loop (no wall-clock tracking).
- **`include_refs`** (default false) gates the trailing References
  block. `RenderReferences` stays one flag away for callers that chain
  into issue IDs.
Purely subtractive, defaults to the cheaper behaviour; existing output
changes only by the one-line `cursor:` header and the now-off refs
footer. ADR 035. 502 → 510 tests. (was staged as 0.6.0)

### Changed — internal: workspace scoping & permalink resolution consolidated
Architecture pass after the 0.5.x run. The single-target scoping triple
(`workspaceTarget → unknown-label check → withClient`, ~10 copies) is
now `scopedWorkspace()`, and the "explicit args win, permalink fills
the gaps" contract (3 copies, with already-drifted error text) is now
`resolveMessageRef()`. `delete_message` keeps its documented
permalink-overrides variant, now explicitly cross-referenced. No
schema or behaviour changes (one error-message normalization in
download/transcribe audio). Registration dual-style (table-driven
pilot vs raw AddTool) reviewed and blessed as cosmetic. ADR 034.
502 → 504 tests.

## [0.5.9] - 2026-07-03

### Added — `transcribe_audio` accepts video: recorded huddles & clips
A recorded huddle (or video clip) is a `video/mp4|webm` attachment on
the same files API — it was rejected only by the `audio/*` filter.
The download loop now takes an accept predicate: `download_audio`
keeps its literal audio-only contract, while `transcribe_audio` widens
to `audio/* + video/*` and passes `-vn` to ffmpeg so video inputs
contribute exactly their audio track. `detectSTT` also picks up
`ffprobe` when present and each transcript header gains the media
duration ("2:13", "1:02:03") so long-call cost is visible before the
text; a missing ffprobe silently omits the duration. Live unrecorded
huddles remain out of scope — no file ever exists. ADR 033.
495 → 502 tests.

## [0.5.8] - 2026-07-03

### Added — `transcribe_audio`: voice message → text in one call
`download_audio` (0.5.7) made the audio reachable but still left the
client to run the STT pipeline by hand. `transcribe_audio` (permalink or
channel + timestamp; `language`, default auto-detect) now runs the whole
chain server-side when a local toolchain is present: download → ffmpeg
(16 kHz mono WAV) → whisper.cpp → transcript. The toolchain is
host-provided and OPTIONAL — resolved via `SLACK_FFMPEG_BIN` /
`SLACK_WHISPER_BIN` / `SLACK_WHISPER_MODEL` with PATH +
`~/.cache/whisper/ggml-small.bin` defaults; when any piece is missing
the tool degrades to `download_audio` behaviour (paths + a setup hint)
instead of failing. stdout/stderr are captured separately so whisper's
model-loading noise can't corrupt the transcript. Transcribed audio
files are cleaned up; failed ones are kept for manual retry. ADR 032.
484 → 494 tests.

## [0.5.7] - 2026-07-03

### Added — `download_audio`: fetch voice-message attachments for transcription
Voice notes rendered as an opaque `[📎 file.m4a]` marker — the audio itself
was unreachable from the MCP client, and fetching it out-of-band would mean
handling the Slack token outside the server process. New `download_audio`
tool (permalink, or channel + timestamp; workspace-aware) resolves the
message, filters attachments to `audio/*`, and streams each into a local
temp file via the server's own token — only file paths cross back to the
client, never credentials. The client then transcribes locally (e.g.
whisper). Service layer: `MessageService.MessageAt` (point lookup with
thread-reply fallback) + `MessageService.DownloadFile`. Downloads are
sniffed for HTML: Slack answers 200 + a sign-in page when the token
lacks `files:read`, which surfaces as an actionable scope error instead
of corrupt "audio". ADR 031. 474 → 484 tests.

## [0.5.6] - 2026-06-30

### Added — `full_text` on `get_thread` + `get_channel_digest`
`MessageLine` truncates long bodies to a compact preview (`+N chars`) —
right for digests, wrong when you need the message verbatim (e.g. ingesting
a thread into a knowledge base, where the most substantive messages were
exactly the ones clipped). The only un-truncated path was
`search_messages full_text`, which can't fetch a specific thread.

Both tools now take `full_text` (bool, default false). Format layer:
`MessageLineFull` (the `MessageLine` logic minus the `MessageLineLimit`
truncation; both delegate to a shared `messageLineImpl`) and a
`WithFullText()` `DigestOption` that also un-truncates reply chains.
Default behaviour unchanged; `get_multi_channel_digest` / `get_morning_recap`
stay compact by design. ADR 030. 472 → 474 tests.

## [0.5.5] - 2026-06-30

### Added — workspace-aware reads + `post_message` dedup
ADR 027 made the writes multi-workspace but left the single-channel/search
**reads** primary-only — so you could *see* a secondary workspace in the
unread sweep but not drill into it. Now `get_channel_digest`,
`search_messages`, and `get_thread` take the optional `workspace` arg (same
`workspaceTarget` helper; empty → primary). Digests/threads/search finally
work against any configured workspace.

`post_message` gains **`skip_if_recent`** (minutes, default 0 = off): if you
already posted the identical text in that channel within the window, the
post is skipped instead of duplicated. Best-effort and fails **open** (needs
a user token to identify self; if it can't, it posts) — and runs per
workspace, so the guard covers non-primary channels too.

Deferred (noted in ADR 029): the channel-list *sweep* tools
(`get_multi_channel_digest`, `get_morning_recap`, `find_decisions`,
`get_user_messages`, `mark_read`, `get_list_items`) — `search_messages
workspace=…` covers the common cross-workspace lookup meanwhile. 471 → 472
tests.

## [0.5.4] - 2026-06-26

### Added — `delete_message` (new write tool, 15 → 16)
Wraps `chat.delete`. The write surface could post but not clean up — so a
couple of `post_message` calls that fired before a "don't post" instruction
left duplicates that had to be removed by hand. Now recoverable from the
server. ADR 028.

- **Smart targeting** — pass either a Slack **permalink** (resolves channel
  + ts in one paste, straight from search/digest output) or **channel +
  timestamp** (e.g. the `ts` returned by `post_message`).
- **Workspace-aware** (mirrors ADR 027): optional `workspace`, defaults to
  primary; confirmation gets the `[label]` suffix only when multi-workspace.
- **Write-gated** under `SLACK_READ_ONLY` alongside `post_message` /
  `add_reaction`. **Irreversible**, but bounded server-side: Slack only
  permits deleting messages this token's identity authored. `deleteErrorHint`
  turns `cant_delete_message` / `message_not_found` into actionable text.

Routing extracted to `runDeleteMessage` so validation + unknown-workspace
paths are unit-tested without a live server. 466 → 471 tests.

## [0.5.3] - 2026-06-24

### Added — channel tools are now workspace-addressable

ADR 023's multi-workspace support only reached the read sweeps; the
write/single-channel tools still hard-targeted the primary workspace, so
there was no way to `post_message` into a secondary one. Now every
channel-addressed tool takes an optional `workspace` argument:

- **`list_channels`** — empty `workspace` lists every workspace in its own
  `## [label]` section (multi only); a named one scopes to it. A
  single-workspace install renders the flat list exactly as before.
- **`post_message`, `add_reaction`, `get_channel_info`, `archive_channel`,
  `unarchive_channel`** — empty `workspace` resolves to the **primary**
  (backward-compatible); a named one routes the call there. Confirmations
  gain a `[label]` suffix only when multiple workspaces are configured.

The asymmetry is deliberate — reads fan out across all workspaces when
unscoped (`workspaceTargets`), writes default to the primary
(`workspaceTarget`): you sweep all inboxes, but you post to one. Routing
for `list_channels` / `post_message` was extracted to `runListChannels` /
`runPostMessage` so the unknown-workspace error paths are unit-tested
without a live server. See ADR 027.

## [0.5.2] - 2026-06-19

### Fixed — digest could overflow the result limit; huddle noise inflated channels

A weekend backlog made `get_unread_summary` render ~57k chars and
**overflow the MCP result-size limit** (spilling to a file). Two fixes:

- **Auto-cap `max_chars`.** Left to default, output is now bounded to a
  total budget (`DefaultTotalMaxChars` = 24000) split across workspaces, so
  a big backlog degrades to the existing "+N channels omitted" footer
  instead of overflowing. `max_chars=0` still means unlimited; a positive
  `N` is still a hard per-workspace cap. (The **absent** case changed from
  unlimited to auto-capped — pass `0` for the old behaviour.)
- **Aggregate huddle noise.** The v0.5.1 huddle fix turned busy standup
  channels into walls of `[huddle]` lines. Content-less huddle pings now
  collapse to a single `· N huddles` line per channel
  (`format.WithHuddleAggregation`); huddles **with replies** stay, and
  **DM** huddles keep rendering inline (the 1:1 call is the signal). A
  huddle-only channel is dropped from the sweep. See ADR 026.

## [0.5.1] - 2026-06-18

### Fixed — huddles rendered as a meaningless `[blocks: 1]`

A Slack **huddle** (audio session) arrives as a block-kit message with
empty text and subtype `huddle_thread`. The empty-body fallback collapsed
it to `[blocks: 1]`, so digests couldn't tell a call had happened — a
23-minute huddle was even reported as "call never connected". Now
`format.IsHuddle` detects the subtype, `renderHiddenPayloadMarker` returns
`[huddle]` (over the generic markers), and `HasContent` never filters a
huddle out. Duration/participants are not shown — slack-go drops the
`room` object (documented follow-up). See ADR 025.

### Tooling — `/mcp` dialog label sync

The `/mcp` dialog labels servers by their **config key** in
`~/.claude.json` (read at session start), not by the `serverInfo.name` the
server reports — so the `"slack v<version>"` from ADR 017 never reached the
dialog (it showed `slack`). Added `scripts/sync-mcp-label.py` + a
`Makefile`: `make install` builds and renames the slk-mcp config key to
`slack v<version>` (matched by binary path, version read from the binary,
idempotent, atomic, `.bak`). A **restart** is required for the dialog to
pick it up (a `/mcp` reconnect is not enough). Rejected hardcoding the
version in the key (goes stale on every bump). See ADR 024.

## [0.5.0] - 2026-06-11

### Added — multiple Slack workspaces in one server

A single Slack token only sees the workspace it was minted in. slk-mcp can
now serve several workspaces at once. Keep your existing `SLACK_TOKEN` /
`SLACK_USER_TOKEN` as the primary and add the rest through a new optional
`SLACK_WORKSPACES` JSON array:

```jsonc
SLACK_WORKSPACES=[{ "name": "secondary", "user_token": "xoxp-...", "bot_token": "xoxb-..." }]
```

- `get_unread_summary` and `get_mentions` now **merge every configured
  workspace automatically**, each under a `## [name]` heading, with a
  `# … — N workspaces` header. Both gained an optional `workspace`
  argument to scope the call to a single label.
- Workspace labels live in the JSON **values** — there are no
  per-workspace environment-variable keys. Adding a workspace never adds
  an env var named after it.
- The optional `SLACK_WORKSPACE_NAME` labels the primary workspace
  (default `primary`).
- Drill-in tools (`get_channel_digest`, `post_message`, `mark_read`, …)
  operate on the primary workspace; writes deliberately stay primary-only.

Single-workspace deployments are unaffected: with no `SLACK_WORKSPACES`
set, the registry collapses to one workspace and output is unchanged.

Internals: `config.WorkspaceViews()` derives a per-workspace `*Config`
sharing global scalars; `slack.NewRegistry` builds one client per
workspace; the `Hub` keeps `h.client` pointed at the primary and retargets
other workspaces through a shallow-copy `withClient` seam, so existing
handlers needed no changes. See ADR 023.

## [0.4.20] - 2026-06-05

### Fixed — bot-mention filter (v0.4.19 fix #2) missed the space-form handle

The v0.4.19 `filterBotSenders` matched automation handles by exact
underscore spelling (`google_calendar`). In production it still let
the Google Calendar ping through: `search.messages` returns that
bot's `Username` as `"google calendar"` — **with a space** — while
the conversations listing uses the underscore. The v0.4.19 unit test
encoded the same wrong assumption (used the underscore form), so it
passed while live behaviour didn't.

Now both the `automationSenders` set keys and the looked-up
`Username` are run through `normalizeSender` (lowercase, strip
` `/`_`/`-`), so every separator spelling folds to one key. The test
asserts the **space** form explicitly, plus title-case/hyphen
variants and a `TestNormalizeSender` table.

ADR 022 records the lesson: normalize external identifiers rather
than enumerate spellings, and test against the form the live API
returns.

## [0.4.19] - 2026-06-04

### Fixed — three digest-usability papercuts (from a week of dogfooding)

**1. DM drill-in was broken (real bug).** `IsChannelID` excluded
`D…` DM IDs, so `get_thread(permalink)` and
`get_channel_digest(channel="D…")` failed with "channel not found"
on any direct message — the permalink-derived DM ID got routed
through `ResolveID` as if it were a channel *name*. New
`IsConversationID` (`C`/`G`/`D`) now drives the `ResolveID`
short-circuit; `IsChannelID` keeps its `C`/`G` channel semantics.
DMs are now first-class drill-in targets.

**2. Automation senders polluted `get_mentions`.** A calendar bot's
"@you Today is …" ping and Slackbot invite notices showed up as
"pending mentions" every day — never actionable. `filterBotSenders`
now drops `google_calendar` / `google_drive` / `slackbot` /
`USLACKBOT` from every mentions sweep.

**3. Empty "(no activity)" stubs.** A channel with no top-level
messages (e.g. a DM pulled in by `dm_window_hours` with only stale
thread replies) rendered an empty stub block in the aggregate
digest. New `WithOmitEmpty` digest option suppresses it in the
unread sweep; single-channel `get_channel_digest` still returns the
informative "(no activity)".

### Notes

No public API or signature changes — `IsConversationID` and
`WithOmitEmpty` are additive, `IsChannelID` is unchanged. The
bot-sender filter is always on (no flag). Tests added for each fix;
full `-race` suite green.

ADR 021 documents all three and explicitly defers a `since`/delta
digest mode as separate future work.

## [0.4.18] - 2026-06-01

### Changed — DMs now outrank non-mention channels in `get_unread_summary`

A 1:1 DM without an explicit `<@you>` mention used to sit in the same
rank band as everything non-mention, ordered by urgency + volume. A
busy bot/log feed (200 messages, many with "error"/"failed" keywords)
could outrank a quiet personal DM and push it below the `max_chars`
cap into the omitted-channels footer.

Observed live: a substantive 1:1 DM was truncated into the footer
while log feeds stayed inlined — the content existed but never
surfaced, and a lone DM line in the footer has no context.

### Change

`RankUnread` gains a DM tier between mention and urgency/volume:

- `mentionBonus = 1_000_000` (explicit mention — unchanged, top)
- `dmBonus = 500_000` (1:1 / mpdm — **new**, above every non-mention channel)
- urgency + volume (the rest, realistically < ~100k)

A plain DM now always inlines ahead of log/git feeds; an explicit
mention still beats a plain DM; a DM that also mentions you stacks
both tiers. DM detection reuses the exported `slack.IsDirectMessage`
(promoted from the v0.4.12 detector), so the channel-ID-prefix
fallback covers DMs whose `IsIM` flag Slack omits — the ones most at
risk of being dropped.

### Tests

4 new ranker tests: DM outranks a 200-message keyword-heavy channel;
mention outranks a plain DM; DM+mention tops both; a flag-missing
`D…`-prefix DM still gets the tier. Full `-race` suite green.

ADR 020 documents the tier arithmetic and the detector reuse.

## [0.4.17] - 2026-05-29

### Fixed — `parent_test.go` flake, for real this time (deterministic ticker)

`TestWatchParent_NilLoggerSafe` flaked on the v0.4.16 Go 1.24 `-race`
CI job (5s deadline hit; same SHA passed on the main run). This is
the third flake in this family after ADR 012 (deadline 2s→5s) and
ADR 015 (interval 1ms→10ms). Both prior fixes tuned a real-time
constant against a real `time.NewTicker`; neither could survive a
CI runner that stalls a goroutine past any fixed deadline.

### Root cause(s)

Two bugs, one masking the other:

1. **Real-time dependence.** The tests asserted a wall-clock deadline
   against a real ticker under `-race`. Inherently flaky on a loaded
   shared runner.
2. **A latent harness race the timing noise hid.** `pidSource.get()`
   closed its `initialised` channel *before* reading the value, so
   `waitInitialised` could release the test to `Store` a new pid
   while the watcher's initial `Load` was still pending. If the store
   won, `initial` captured the new pid, the change was never
   detected, and `onLost` never fired. Reproduced ~1 in 50 `-race`
   runs once the ticker noise was removed.

### Change

- `parent.go`: added an unexported `tickerFunc` seam. Public
  `WatchParent` wraps `watchParent(..., newRealTicker)`; tests inject
  a manually-driven fake. **Public API and runtime behaviour
  unchanged**; `main.go` untouched.
- `parent_test.go`: all tests now advance the watcher via an
  unbuffered `tick()` (blocks until the poll is consumed) instead of
  racing the wall clock. `testDeadline` / `testPollInterval` remain
  only as a backstop / nominal value, no longer gating correctness.
- `pidSource.get()` now snapshots the value before signalling
  initialisation, closing the race in (2).
- Two assertions newly possible with the seam: the zero-interval
  default now asserts `DefaultParentPollInterval`, and a new
  `TestWatchParent_StopsTickerOnReturn` verifies ticker cleanup.

### Verification

- `go test -race -count=200 ./internal/lifecycle/...` — 1400/1400.
- `go test -race -count=1 ./...` ×3 — green.

ADR 019 documents the move from constant-tuning to deterministic
injection and supersedes the *approach* (not the constants) of
ADR 012 and ADR 015.

## [0.4.16] - 2026-05-29

### Added — `get_list_items` tool for Slack Lists

Slack Lists (the new structured-table feature surfaced under
`https://<workspace>.slack.com/lists/<team_id>/<F-id>`) was not
accessible from slk-mcp. List rows live behind the
`slackLists.items.list` endpoint, which slack-go v0.15.0 does not
wrap. This release adds a thin first-class surface for reading them.

### Change

- New `internal/slack/lists.go` with `ListService`. Speaks raw HTTP
  to `slackLists.items.list` (POST, JSON body, Bearer auth) because
  the underlying SDK has no helper. Configurable `BaseURL` /
  `Endpoint` make the service fully testable via `httptest`.
- New `internal/tools/lists.go` registering `get_list_items` via the
  table-driven shape. Gated on `RequiresUserToken` — `lists:read`
  is denied on bot tokens, so the tool refuses to register without
  a user token rather than failing with `missing_scope` at runtime.
- Defensive decoder: each Slack-side item is kept as a `map[string]any`
  alongside extracted fields, and a `bestEffortTitle` heuristic picks
  the most title-like cell so single-column lists render readably
  without the caller knowing the schema.
- 429 rate-limit responses are wrapped in `goslack.RateLimitedError`
  so a future `ratelimit.DoR` wrap retries transparently. Today the
  caller surfaces the error and re-issues — Lists API is low-volume,
  retry-in-loop would be over-engineered.

### Operator action required

Slack OAuth scope **`lists:read`** must be added to the app
installation backing `SLACK_USER_TOKEN`. After re-authorization, the
new xoxp- token replaces the old in `~/.claude.json` under
`mcpServers.slack.env.SLACK_USER_TOKEN`. Without the scope the tool
returns Slack's verbatim `missing_scope` error so the fix is
unambiguous.

### Tests

- 8 new tests in `internal/slack/lists_test.go` cover: HasToken
  guard, missing-token early return, missing list_id rejection,
  happy path (item parsing + cursor + title heuristic), pagination
  parameter forwarding, `missing_scope` surfacing, 429 →
  `RateLimitedError`, malformed-body fragment in error, table-driven
  `displayValue` + `bestEffortTitle` coverage, `parseRetryAfterSeconds`
  edge cases.
- Suite size 403 → 421 (`go test -race -count=1 ./...`).

ADR 018 documents the raw-HTTP decision and the scope-gating
contract.

## [0.4.15] - 2026-05-28

### Changed — self-reported server name embeds the version

The first argument to `server.NewMCPServer` is the server's
self-reported name, surfaced by MCP hosts (Claude Code's `/mcp`
listing, error banners, IDE tool-call prefixes). It was the bare
string `"slack"`, so the host had no way to show which version was
actually running without a separate probe — annoying after a rebuild
when verifying the new binary is the one the host reconnected to.

Now the name carries the version: `"slack v0.4.15"` (etc.). One
glance at `/mcp` reveals what's loaded. No new tools, no extra
calls, no host-side configuration.

### Caveat

If callers had been keying on the *self-reported* name (e.g. host
allow/deny lists that match `serverInfo.name`), they would need to
match a prefix (`slack v*`) instead of an exact `slack`. In practice
the keys MCP hosts maintain are the *config-side* IDs (the JSON key
under `mcpServers`), which are unaffected — no breakage observed.

ADR 017 documents the tradeoff.

## [0.4.14] - 2026-05-28

### Fixed — `get_mentions(pending_only=true)` thread-reply false positive

`pending_only` flagged a mention as pending even when the operator
had already replied — provided that reply landed inside a thread
rather than at the top level of the channel/DM. The detector used
`conversations.history` only, which returns top-level messages and
deliberately omits thread replies; an in-thread answer was therefore
invisible to it.

This shipped as a silent false positive: surfaced "open" items the
operator had already handled, and on a busy day pushed real
unanswered asks down the list.

### Root cause

`operatorReplied` ran a single `conversations.history` scan with
`Oldest = mention.ts` and looked for any newer message authored by
the operator. Two classes of in-thread replies fell through:

1. **Mention is itself a thread reply.** Its `permalink` carries
   `?thread_ts=<root>` and any operator follow-up lives in the same
   thread. `conversations.history` returns only the thread root, not
   the replies — so the operator's text answer is invisible to the
   scan.
2. **Mention is top-level and the operator answered by opening a
   thread on it.** Same omission, mirror direction.

### Change

- New helper `operatorRepliedSince(ctx, msgs, log, m, selfID)` runs a
  two-stage check: top-level `History` first (short-circuits on hit
  to avoid the extra call), then `ThreadReplies` against the
  thread root extracted from the mention's permalink. The root falls
  back to the mention's own timestamp, so the second pass also
  catches the "operator opened a thread on the mention" case.
- `Hub.operatorReplied` is now a one-line wrapper, keeping the
  filter-pipeline call sites unchanged.
- 8 new tests in `pending_reply_test.go` cover: top-level reply
  short-circuit, both in-thread cases, none-anywhere baseline, older
  reply chronology guard, empty-text reply guard, history-error
  fallthrough to thread sweep, and empty-selfID early exit.
- Worst-case API cost per mention is now 2 calls (history + replies)
  instead of 1. `pending_only` is already an opt-in expensive filter
  and the worker pool + ratelimit wrapper bound the throughput, so
  the extra call is well within budget.

ADR 016 documents the call shape and the reason for not gating the
thread sweep on permalink parsing alone.

## [0.4.13] - 2026-05-27

### Fixed — `parent_test.go` flake (deeper fix after v0.4.10)

v0.4.10 bumped `testDeadline` 2s → 5s thinking the deadline was too
tight. The flake came back on the next CI run anyway: the test
budget was a red herring — the real bottleneck was the **poll
interval**.

The watcher uses `time.NewTicker(interval)`; tests passed
`1 * time.Millisecond`. Under the race detector on a loaded CI
runner that interval is **below kernel scheduler granularity**
(~4ms typical under stress) AND amplified by the race detector's
goroutine-scheduling memory barriers. Net effect: the 1ms ticker
sometimes didn't fire at all within 5 seconds, and the deadline
bump just delayed the inevitable.

### Change
- New `testPollInterval = 10 * time.Millisecond` constant in
  `parent_test.go` with a long rationale comment.
- All 5 `1 * time.Millisecond` / `10*time.Millisecond` literals in
  the test file replaced with the constant.
- Production code (`WatchParent`, the lifecycle semantics) untouched.

### Effect
Happy-path latency unchanged in human terms (waitInitialised + 1
tick + onLost ≈ 30ms typical). With `testDeadline = 5s` the budget
now covers 500+ ticks of headroom — plenty for any real
ppid-change detection.

ADR 015 documents the lesson: **deadline budgets compensate for
slow ticks, not absent ticks. The interval is the lever that
matters under -race on stressed runners.**

## [0.4.12] - 2026-05-26

### Fixed — DM-window silent-miss bug

Observed in production: an outgoing message the operator just sent
to a DM (no incoming reply yet) didn't surface in
`get_unread_summary(dm_window_hours=12)` even though it was well
within the time window. Two cooperating root causes:

1. **`mergeDMOverride`** required `b.Channel.IsIM || b.Channel.IsMpIM`
   on the *base* entry before letting an override replace it. Slack's
   `users.conversations` doesn't always populate those flags for
   read-state-stale DMs (typical for outgoing-only) — so the
   conditional rejected a legitimate replacement and the truncated
   unread-only view persisted.
2. **`RecentDMActivity` worker filter** used the same brittle
   `ch.IsIM || ch.IsMpIM` check, so a DM with the flags missing was
   silently skipped before the history fetch could run.

### What changed

- Dropped the `IsIM/IsMpIM` conditional in `mergeDMOverride`. If the
  override has a matching channel ID, replace — the override side
  has already filtered to DMs via `isDirectMessage`.
- New `slack.isDirectMessage(ch)` helper. Trusts `IsIM`/`IsMpIM`
  when set; falls back to channel-ID prefix (`D…` for IM, `G…` +
  `mpdm-` name for MPIM). `G…` channels with non-mpdm names stay
  treated as private groups, not DMs.
- `RecentDMActivity` worker now calls `isDirectMessage(ch)` instead
  of inline boolean checks.

### Why
ADR 014 documents the rationale. The fix is purely a robustness
upgrade — no API contract change, no new parameters, no surface
growth.

## [0.4.11] - 2026-05-26

### Added — `archive_channel` and `unarchive_channel`

The workspace-audit flow from v0.4.9 (`list_channels(unjoined_only=true)`)
surfaces dead / orphan channels but had no follow-up to clean them
up — the operator had to switch to the Slack UI. Two new write
tools close that loop:

- **`archive_channel(channel)`** — wraps Slack's
  `conversations.archive`. Reversible; Slack hides the channel
  from active lists and rejects new messages but does not
  permanently delete it.
- **`unarchive_channel(channel)`** — symmetric restore via
  `conversations.unarchive`.

Both accept either a channel name (`#general`, `general`) or a
canonical channel ID (`C0ABC1234DE`) — they thread through
`ChannelService.ResolveID`, which already short-circuits on
canonical IDs (v0.4.6).

Permissions: the user token needs `channels:manage` for public
channels and `groups:write` for private ones.

### Why
Both tools are *write* operations and so are gated by
`SLACK_READ_ONLY` and `IsDisabled(name)` checks alongside
`post_message`, `add_reaction`, and `mark_read`. A read-only
deployment never sees them.

`ChannelClient` contract grows by `Archive` and `Unarchive` —
matching the established pattern. The compile-time assertion in
`contracts.go` continues to enforce that `*slack.ChannelService`
satisfies the broader interface.

ADR 013 documents the rationale.

## [0.4.10] - 2026-05-26

### Fixed — CI flake in `internal/lifecycle/parent_test.go`

`TestWatchParent_FiresWhenPpidChanges` flaked intermittently on Go
1.23 `-race` runs (same commit passed on the dev branch CI, failed
on main). Root cause: every async assertion in the file used a
hard-coded `2 * time.Second` deadline, which is tight when the race
detector adds ~5–10x goroutine scheduling overhead on a shared CI
runner.

- Extracted `testDeadline = 5 * time.Second` constant at the top
  of `parent_test.go` with a comment explaining the rationale.
- Replaced every `time.After(2 * time.Second)` (×7) and
  `time.After(time.Second)` (×1) with `time.After(testDeadline)`.
- Updated the one stale failure message that hardcoded "within
  2s" to read "within deadline".

### Why
Same SHA producing different CI results between dev and main was a
schedule artefact, not a code regression. The fix raises the
ceiling for a real hang to surface (5s is still a generous bound)
without changing any production logic. ADR 012 documents the
rationale.

## [0.4.9] - 2026-05-26

### Added — channel audit on `list_channels`

The previous `list_channels` output named channels and showed member
counts but gave no signal about whether the operator was already a
member — and no surface for "find me the channels I'm NOT in yet."
That broke the workspace-audit use case.

- New optional `unjoined_only: bool` (default `false`). When `true`,
  the result is filtered to channels where `IsMember == false` —
  the primary audit case.
- Each rendered line now marks `[NOT JOINED]` for non-member
  channels and `🔒` for private channels. Joined public channels
  stay quiet (loud-on-anomaly, silent-on-common-case).
- Context falls back from `Topic` → `Purpose` so a channel with no
  topic but a real purpose still carries a description.
- Tool description rewritten to call out the audit use case
  explicitly so LLM consumers reach for `unjoined_only=true` when
  asked "which channels haven't I joined."

### Why
ADR 011 documents the rationale. The fix exposes existing Slack
`conversations.list` fields (`IsMember`, `IsPrivate`, `Purpose`)
that the previous renderer dropped — no new API calls, no contract
break.

## [0.4.8] - 2026-05-25

### Fixed — thread-mention backstop on `get_unread_summary`

Silent-miss bug: when a teammate tagged the operator in a reply to a
thread whose parent was already read, Slack delivered the
notification but the unread sweep dropped the channel entirely.
Cause: `UnreadService.fetchReplies` only iterates new top-level
messages, so a reply to an *old* thread never enters `cu.Replies`,
and `ChannelMentions` returns false for the channel.

- New `UnreadService.UnreadThreadMentions(ctx, hours)` calls Slack's
  `search.messages` with `to:me after:<date>`, groups hits by
  channel, and parses each hit's `?thread_ts=` from its permalink
  to attach it under the right thread bucket. Filters hits to the
  exact time window (Slack's `after:` is date-granular only).
- New optional `thread_mention_hours: int` on `get_unread_summary`
  (default `24`). When `> 0`, the handler calls the backstop and
  merges the result via `mergeThreadMentions(base, mentions)`. New
  channels are appended; existing channels gain the mention reply
  in their `Replies[threadTS]` bucket. Dedup by message timestamp.

### Why
ADR 010 documents the rationale. The fix is at the service layer
(no new tool), so `mentions_only`, `get_unread_summary`, and
downstream urgency ranking all start surfacing thread-reply
mentions in the same call.

## [0.4.7] - 2026-05-21

### Added — DM time-window override on `get_unread_summary`

Daily recaps missed conversations the operator had themselves
participated in: any DM or multi-party DM read in the Slack UI no
longer surfaces in the unread sweep, even when the messages contain
decisions the user cares about (executive sync, side-chat handoffs).

- New optional `dm_window_hours: int` (default `0` = disabled,
  non-breaking). When `> 0`, the handler also calls a new
  `UnreadService.RecentDMActivity(ctx, hours, maxPerChannel)` and
  merges the result on top of `UnreadAll`. DM and multi-party-DM
  entries from the time-window fetch replace the unread-only
  versions; new DMs that weren't in `UnreadAll` (because they were
  already read) get appended.
- `RecentDMActivity` lists joined channels via the existing
  `JoinedChannels` helper (already configured for `im` + `mpim`),
  filters to DM types, and pulls `conversations.history` since
  `now − hours`. Reuses `fetchReplies` so the thread-reply contract
  matches `UnreadAll` exactly.
- Time source is a package-level `nowUnixFn` seam so tests can pin
  the cutoff deterministically without mocking the system clock.

### Why
ADR 009 documents the rationale: unread state is the wrong primitive
for end-of-day recaps when the operator is themselves a participant.
The new flag preserves the unread default for normal scans while
making DM-rich windows reachable with one parameter.

## [0.4.6] - 2026-05-21

### Fixed

- **`get_thread` and `mark_read` permalink callers no longer fail with
  "channel #C0... not found"**. `slack.ChannelService.ResolveID` now
  short-circuits when the input is already a canonical Slack channel
  ID (`C…` / `G…` per `IsChannelID`) and returns it verbatim. Callers
  that pass a permalink-derived `p.ChannelID` straight through the
  same code path are no longer rejected as if the ID were a channel
  *name*.
- **`MessageLine` no longer renders an effectively empty line for
  messages that carry only legacy `Attachments` or Block Kit
  `Blocks`**. When body text and `Files` are both empty, the
  renderer appends a short marker (`[attached: N]` /
  `[blocks: N]`) so the reader knows there is a non-text payload
  reachable via the permalink. URL-preview messages (text + an
  Attachment) stay clean — the branch only fires when body == "".

### Why

`get_thread(permalink=...)` failed in practice on this workspace
because Slack permalinks embed a channel ID, not a name, and
`ResolveID` treated every input as a name. The fix is at the
service layer so every caller — `get_thread`, `mark_read`, and any
future consumer — gets the right behaviour without per-handler
plumbing.

The `MessageLine` issue surfaced when a thread parent was posted
with content in `Attachments` only (forwarded message, integration
post) — the rendered line had a timestamp, an author, then nothing.
A reader couldn't tell whether the user actually posted an empty
message or whether the renderer dropped a payload. The new marker
makes the distinction explicit.

See ADR 008.

## [0.4.5] - 2026-05-21

### Added — `with_thread_context` on `get_user_messages`

LLM-consumer pain point: a search hit like `"ok"` or `"got it"` is
impossible to interpret without the parent it was replying to. Slack
search returns the hit body in isolation; there was no first-class
way to drill into the parent without an extra manual `get_thread`
call per hit.

- New optional `with_thread_context: bool` (default `false`,
  non-breaking). When set, the handler identifies every hit that is
  a thread reply (`thread_ts != ts`), batches one
  `conversations.replies` call per unique thread (deduped via the new
  `threadKey` helper), and inlines the parent on a continuation line
  beneath each hit:

  ```
  - #team-alpha 2026-05-20 11:47 (alice) got it, will do
      ↑ [10:11 bob] please ship the fix today
  ```

- New `format.ExtractThreadTS` (renamed from private
  `extractThreadTS`) and `format.ThreadContextLine` exported so the
  tools package can render the indented continuation line in the
  same style as the rest of the digest output.

### Why
Slack's `search.messages` doesn't include thread-parent context.
For private channels where the conversation IS the context (chats
between leads, back-and-forth in restricted channels), single-line
hits are nearly useless. The new flag turns one cheap opt-in into a
full-fidelity readout. See ADR 007.

## [0.4.4] - 2026-05-15

### Added — `get_unread_summary` output-size controls

LLM-consumer pain point: a workspace with ~45 unread channels produced
a 55K-char digest, blowing past per-tool token caps even though the
ranking pipeline already knew which channels mattered most. Three
additive parameters now let callers cap the output without losing the
ranking signal:

- **`max_chars`** (default `0` = unlimited) — soft cap on rendered
  body size. Channels are emitted in urgency order until the cap is
  reached; the rest are listed in a footer (`+ N channels omitted by
  max_chars cap: …`) so the caller can drill in via
  `get_channel_digest`. Iteration uses `continue`, not `break`, so a
  smaller lower-urgency channel can still fit after a larger one is
  rejected.
- **`skip_log_mode`** (default `false`) — omit `[LOG MODE]` channels
  entirely (alert / error feeds).
- **`skip_git_mode`** (default `false`) — omit `[GIT MODE]` channels
  entirely (CI / git-bot feeds).

### Changed

- `log_samples_per_band` default lowered from `3` → `1`. The samples
  for INFO bands rarely added signal and dominated long log
  channels. Callers who want the previous behaviour can pass
  `log_samples_per_band: 3` explicitly.

### Why
ADR 006 documents the rationale: the existing urgency ranking
already knew which channels mattered most, but downstream filtering
ignored it once size became the constraint. The new flags turn
ranking into a budget, not just an ordering signal.

## [0.4.3] - 2026-05-12

### Changed — handlers now consume the interface seam

- Every handler call against the Slack service layer was rewritten
  from `h.client.X.Method(...)` to `h.X().Method(...)` (33 sites).
  Production code now exercises the `UserClient` / `ChannelClient`
  / `MessageClient` / `SearchClient` / `UnreadClient` contracts
  declared in `contracts.go`, instead of the concrete services.
- `channelDisplayLabel` broadened from `*slack.UserService` to
  `UserClient`; `Name(ctx, id) string` added to `UserClient` to
  support that consumer.
- `registerSearchTools` migrated to the `Hub.register(s, toolDef{...})`
  table-driven shape; `handleSearchMessages` / `handleFindDecisions`
  extracted as named methods. Other register* methods continue in
  their current shape; `search.go` is the reference for incremental
  migration.
- `//nolint:unused` directives on `toolDef` / `register` / `wrap`
  were removed; the seam is now load-bearing.

### Fixed — sensitive-data hygiene

- `internal/format/format_test.go` swapped two real workspace
  channel names for synthetic placeholders (`team-alpha`,
  `team-bravo`). Behaviour identical; no token/hostname change.

### Why
ADR 005 documents the rationale: both the `Hub.X()` accessors and
the `toolDef` table seam shipped in v0.4.0/v0.4.1 as design intent
without a real consumer. Migration earns them their keep before they
silently rot.

## [0.4.2] - 2026-05-12

### Added

- `get_user_messages` now accepts optional `since` / `until` (YYYY-MM-DD)
  parameters that map straight to Slack's `after:` / `before:` search
  operators. One call answers "did user X post in channel Y between
  these dates?" deterministically — independent of the caller's
  unread / `last_read` state.
- Tool description spells out the preferred-over-`get_unread_summary`
  use case so deadline-style queries route to the right primitive.

### Why
Read-state-driven tools (`get_unread_summary`) silently omit posts
the caller already saw — leading to false "no post today" inferences
when the question is really "did the post exist." Absolute-time
scans are immune to that confusion. See ADR 004.

## [0.4.1] - 2026-05-12

### Added — infra, no behaviour change.

#### CI hardening (`.github/workflows/test.yml` + `.golangci.yml`)
- Build / vet / test now run on a `go: ['1.23', '1.24']` matrix.
  `fail-fast: false` so a regression on either version is visible.
- Tests run with `-race` — the channel/user caches are RW-locked and
  digest fan-out uses worker pools; the detector catches drift
  cheaply.
- New `lint` job runs `golangci-lint` with a deliberately narrow rule
  set: `errcheck`, `govet`, `staticcheck`, `ineffassign`, `unused`,
  `misspell`. Style-only linters are intentionally excluded — we
  block CI on correctness, not aesthetics.

#### Architecture Decision Records (`docs/adr/`)
Three retroactive ADRs capturing the non-obvious decisions behind
recent versions:
- **001** — GIT MODE prefers MR-iid over issue-id (v0.3.24).
- **002** — Unified id→name refs map for users and channels (v0.3.26).
- **003** — `Hub` receiver replaces `Deps` service-locator (v0.4.0).

Each ADR records the context, the rejected alternatives, and the
trade-offs. Format and "when to write one" guidance in `docs/adr/README.md`.

#### Interface seam at the tools ↔ slack boundary (`internal/tools/contracts.go`)
Narrow consumer-side interfaces — `UserClient`, `ChannelClient`,
`MessageClient`, `SearchClient`, `UnreadClient` — declared at the
tools package boundary. The concrete `*slack.XService` types satisfy
them implicitly; compile-time assertions enforce that drift breaks
the build with a clear `does not implement` diagnostic.

Hub gains accessor methods (`Users()`, `Channels()`, `Messages()`,
`Search()`, `Unread()`) that return these contracts. New handler
code SHOULD call `h.Users().X()` instead of `h.client.Users.X()` so
future tests can substitute fakes via a wrapper-Hub composition.
Existing handlers continue to work unchanged; migration is gradual,
not blocking.

### Quality
323 tests pass across 9 packages, race detector clean, vet clean,
sensitive-data scan clean.

## [0.4.0] - 2026-05-12

### Architecture refresh — no behaviour change, no tool-surface change.

Same MCP contract, same outputs. The internals were reshaped so the
package boundaries match what each layer is actually doing.

#### Package split (PR-1)
`internal/tools/` had drifted to 2948 LoC mixing MCP-handler wiring
with pure rendering and classification logic. Split:

- New `internal/digest/` package — pure helpers, no `mcp.*` types,
  no shared-state struct: `dedup`, `gitchannel`, `logchannel`,
  `lowsignal`, `refs`, `urgency`, `zabbix` (Slack-channel alert
  parser, despite the name), plus the `RankUnread` / `ChannelMentions`
  scoring previously buried in unread.go.
- `internal/slack/permalink.go` — `ParseSlackPermalink` belongs at
  the Slack-protocol boundary, not in the MCP wiring layer.
- `internal/tools/` is now 1797 LoC, exclusively MCP-handler concerns.

#### `Hub` receiver pattern (PR-2)
`tools.Deps`-as-service-locator replaced by a `tools.Hub` that owns
the slack client, config, and structured logger. main.go:

    tools.NewHub(client, cfg, log).RegisterAll(mcpServer)

All register* functions and their helpers (resolveTargetChannels,
resolveRefs, resolveRefsWithReplies, filterPendingMentions,
operatorReplied, fetchMentionContext, fetchLastPostDates,
channelDigest, channelDigestRange) are now methods on `*Hub`. Pure
helpers (parseChannelList, collectUserIDs, mergeRefs, detectDecisions,
matchDecision) stay as free functions.

Introduced `toolDef` + `(h *Hub).register(s, defs...)` + `wrap()`
middleware seam. Today the seam is a pass-through — the hook is
in place for future timing / panic recovery / structured logs
without touching individual handlers.

#### Generic retry (PR-3)
New `ratelimit.DoR[T any](ctx, log, fn func() (T, error)) (T, error)`
collapses the recurring three-line "var x; ratelimit.Do { x = r }"
glue to one line. Wired through every single-value Slack API call
in `slack/channels.go`, `messages.go`, `search.go`, `users.go`.
Multi-step / void-return paths keep `Do`.

#### File-size cap (≤ 600 LoC)
`internal/tools/unread.go` (was 641 LoC) split into:
- `unread.go` (275 LoC) — handler registration only.
- `unread_helpers.go` (340 LoC) — filter*, fetchMentionContext,
  channelDisplayLabel, resolveRefsWithReplies, collect*.

No source file in the repo now exceeds 600 LoC.

### Quality
323 tests pass across 9 packages, `go vet` clean, sensitive-data
scan clean.

## [0.3.26] - 2026-05-12

### Fixed
- **`<#CHANNELID>` references in message bodies are no longer rendered as raw `<#C0ABC1234DE>` markup.** `RenderText` now resolves channel references the same way it resolves user mentions: prefers the inline pipe label (`<#CID|name>` → `#name`); falls back to a reverse `id→name` lookup populated from the channel cache; emits `#CID` as a last resort instead of dropping the reference. Channel digests that quote `<#CID>` now render the resolved `#name` rather than the opaque ID.

### Added
- `slack.ChannelService.NamesForIDs(ctx, ids)` — batch reverse lookup, hits an internal `idCache` first (populated by every `ResolveID` / `List` / `Info` call) with `conversations.info` fallback for unseen IDs. Mirrors `UserService.NamesFor`.
- `slack.IsChannelID(string) bool` — detects canonical Slack channel IDs (`C…` public, `G…` private; `D…` DMs intentionally excluded).
- `format.CollectMentionedChannelIDs(messages)` — sibling of `CollectMentionedUserIDs`.
- `tools.resolveRefs(ctx, d, messages)` and `tools.resolveRefsWithReplies(ctx, d, cu)` — unified id→name builders that merge user and channel resolutions into a single map (Slack ID prefixes keep the namespaces disjoint).
- `get_channel_info` now accepts a Slack channel ID directly (`C0ABC1234DE`) alongside a channel name — handy for resolving a `<#CID>` reference surfaced by another tool without an intermediate lookup step.

### Changed
- `RenderText`'s second parameter is now semantically a merged id→name map for users **and** channels. The existing user-only call sites continue to work; channel resolution only kicks in for callers that pre-merge channel names (done internally by `resolveRefs` / `resolveRefsWithReplies`).

## [0.3.25] - 2026-05-07

### Added
- `get_thread` and `mark_read` accept a Slack `permalink` argument as an alternative to (channel + thread_ts / timestamp). Permalink-only callers no longer have to parse the URL themselves; explicit args still win when both are provided. Thread-reply permalinks correctly extract the thread root via the `thread_ts` query parameter for `get_thread`, and the message's own ts for `mark_read` — they are different intents.
- `internal/tools/permalink.go`: shared `parseSlackPermalink` helper. Returns `(channel_id, ts, thread_ts)` or `errNotASlackPermalink` for inputs that look like URLs but lack the channel / "p<ts>" segments. Empty input is a no-op so callers can treat "no permalink" as "no override".

### Fixed
- GIT MODE: `→ →` between deploy verbs ("deploy → → deploy ✓") collapsed to a single arrow. `joinVerbs` now elides the separator when the previous verb already ends with `→`.
- GIT MODE: trailing `— —` segment dropped when a workflow has no parseable actors (typical for deploy / pipeline events). Saves a few tokens and reads cleanly.

## [0.3.24] - 2026-05-07

### Fixed
- **GIT MODE: ticket misattribution.** The workflow grouper picked the first `XXX-NNN`-style ID it saw in a bot message, which often came from a branch name and disagreed with the MR title (e.g. an MR about ticket A delivered on a branch named after ticket B was labelled with ticket B). Workflow keys now prefer the MR-iid (`!1234`) when present, so the canonical identity matches the MR itself; ticket IDs in branches no longer override it.
- **GIT MODE: branch lifecycle events split from their MR.** "branch new" / "branch rm" events appeared as separate workflows from the merge they belonged to (e.g. a `localization` branch and `!937` showed up as two stories about the same change). Added a pre-pass that records branch ↔ MR-iid pairs observed in any single message, then collates branch-only events under the linked MR.
- **GIT MODE: author / reviewer / merger flattened into one actor list.** The renderer joined every actor with `/`, conflating the MR author with reviewers and the merger. Verbs now imply a role (`MR open` → author, `approved` → reviewer, `merged` → merger), and the rendered actor list tags structured roles inline (`alice(author/merger) bob(reviewer)`). Plain-actor verbs (push, branch ops, deploy, pipeline) stay un-tagged.

### Tests
- Added regressions for: MR-iid priority over issue ID; branch alias collation; role tracking when one actor wears two hats; MRs without any ticket prefix in title.

## [0.3.23] - 2026-05-05

### Fixed
- `search_messages` body was hard-truncated at 200 chars with no opt-out, swallowing issue IDs and URLs that landed at the end. Now there's a `full_text` flag (default false to preserve token-thrift) that disables truncation when callers know they need the tail.

### Added
- `search_messages` hits now carry a `thread_ts=… <permalink>` continuation line. For top-level messages thread_ts equals the message ts; for threaded replies it's parsed out of the Slack permalink. This lets the LLM chain straight into `get_thread` without re-searching.
- `get_channel_digest` accepts `after` / `before` (YYYY-MM-DD, UTC). When set, they override the relative `hours` window — useful for post-mortem reconstructions ("dump #team-alpha between 2026-04-30 and 2026-05-01") that fuzzy search semantics don't reliably cover.

## [0.3.22] - 2026-05-05

### Added
- `list_users` accepts `filter` (case-insensitive substring) — matches against handle, real name, display name, and job title. Lets the LLM narrow to "marketing" / "qa" / "devops" without rendering the full 80+ user dump.
- `list_users` now renders `profile.title` (job title) as a column. Slack stored it all along; we just weren't surfacing it. Critical for "who's on team X" queries when channel membership is fuzzy.

## [0.3.21] - 2026-05-05

### Fixed
- `get_channel_info` returned `members: 0` for every channel because Slack's `conversations.info` omits `num_members` unless you pass `include_num_members=true`. The wrapper now always sets it, matching what `list_channels` reports.

### Added
- `get_channel_info` accepts `include_members` (bool) and `members_limit` (int, default 50). When enabled, fetches the channel roster via `conversations.members` and renders display names — useful for "how many people on the X team" lookups without needing to read the channel.

## [0.3.20] - 2026-05-04

### Fixed
- `pending_only=true` now skips mentions whose body is empty. An empty message can't be "waiting for a reply" — there was nothing to reply to. Empty-body matches were a false-positive source.

### Added
- `strict_mention` (bool, default false) — when true, drops matches that don't literally contain `<@SELFID>` (or `<@SELFID|name>`) in the message body. Filters Slack-search false positives in shared channels where you're a member but were never directly tagged.
- `drop_closing_acks` (bool, default false) — when true, drops mentions whose body is a short closing acknowledgement (`thanks`, `спасибо`, `ok`, `+1`, `got it` and similar in en/ru). Useful with `pending_only=true` to avoid surfacing already-closed conversations.



### Added
- Message rendering now surfaces file attachments. Images get `[🖼 name (WxH)]`, other files get `[📎 name]`. Previously these were silently dropped, hiding screenshots and other attachment-only context from the digest.
- `format.HasContent` treats messages with attachments as content-ful (so a screenshot-only message no longer gets filtered out as empty).

## [0.3.18] - 2026-05-04

### Fixed
- `pending_only=true` now returns an error when `auth.test` failed (previously silently passed every match through).
- `classifyLogSeverity` no longer bins success reports as ERROR just because they contain the literal "Failed: 0". When the body has both a "Status: PASSED" / "Pass rate: 100%" marker AND a `failed: 0` line, classify as INFO. Cuts log-mode noise on healthy CI feeds.

### Changed
- `get_mentions(with_context=true)` deduplicates context messages across consecutive same-channel mentions: each (channel, ts) shown at most once. Saves ~30–40% on mention sections dominated by one chatty thread.
- Context messages with no signal (empty body, no reactions, no replies) are filtered out.
- Channels detected as "low-signal" (name keyword OR ≥5 messages with average body length under 16 chars and no thread replies) collapse to a single line: `## #name — N short status updates from M people (...)`.



### Added
- `get_mentions` gains `pending_only` (bool, default false). When true, each match is checked against `conversations.history` after the mention timestamp; only mentions where the operator hasn't posted a non-empty text reply are kept. Reactions and empty messages don't count as a reply, so emoji-only "acks" still surface as pending. One history call per match (4-worker pool).

## [0.3.16] - 2026-05-04

### Added
- `get_unread_summary` now ends with a `## References` footer that lists every issue ID, MR number, and branch name referenced anywhere in the digest, deduplicated and sorted. Designed as a hand-off to enrichment MCPs (issue trackers, code-review tools, dashboards) so the orchestrator can batch-call them without re-parsing prose. slk-mcp stays product-agnostic — the same footer works for any external system that takes one of those identifier shapes.

## [0.3.15] - 2026-05-04

### Added
- Zabbix-style alerts in log channels are parsed into a structured one-liner: `State: Host — Trigger (sev X) [opdata]`. Multi-line label/value payloads (Host, Severity, Opdata, Trigger description) collapse into a single readable line. Known opdata patterns are compacted (`Load averages(...): (a b c), # of CPUs: N` → `load5=b, CPUs=N`; `Space used: A of B (P %)` → `P% (A of B)`). Unknown opdata passes through truncated to ~80 chars.
- The structured output gives the LLM (and operator) enough host + metric context to decide whether to drill in via a separate Zabbix MCP / dashboard query — no cross-MCP coupling required.

## [0.3.14] - 2026-05-04

### Changed
- Slack markup is resolved when rendering message bodies: `<@USERID>` becomes `@Display Name` (or `@USERID` when the name is unknown), `<url|label>` collapses to `label`, and bare `<url>` is dropped. Saves ~50–100 tokens per release / MR / mention message.
- `tools.collectUserIDsWithReplies` now also pre-resolves `<@USERID>` users referenced inside message bodies, so the renderer has names available without extra API calls.
- New `format.RenderText(text, users)` and `format.CollectMentionedUserIDs(messages)` helpers; `MessageLine` accepts an optional users map (variadic) to enable in-body mention resolution.

## [0.3.13] - 2026-05-04

### Fixed (LOG MODE — monitoring channels)
- Recognise Zabbix-style `Severity Disaster/High/Average/Warning` labels and map them to FATAL/ERROR/ALERT/WARN bands. Previously every monitoring alert went to INFO.
- `canonicalSignature` strips `Problem:` and `Resolved in <duration>:` prefixes, so the same trigger flapping in/out of state collapses to one pattern with a count instead of N near-duplicates.

## [0.3.12] - 2026-05-04

### Fixed (GIT MODE)
- Slack `<url|label>` markup is stripped before workflow-key extraction. Previously the `branch` regex grabbed `https` from URL markup ahead of the real branch name, causing distinct repos and branches to merge into one nonsense `branch https` line.
- Workflow keys now include the **repo name** (extracted from `of REPO / SUB / NAME` patterns), so the same branch name (`pre-release`) across different repos no longer collapses.
- `Pipeline #N has passed/failed` is recognised as a verb (`pipeline ✓` / `pipeline ✗`).
- Commit subjects (from `<sha>: subject - author` push messages) are now captured and rendered as bullet sublines under each workflow, capped at 3 with `+N more commits` overflow.

## [0.3.11] - 2026-05-04

### Fixed
- `get_mentions(with_context=true)` now also returns messages **after** the mention timestamp, not just preceding ones. Previously, the operator's own subsequent replies were invisible to the digest, causing false "no answer" reports on conversations the operator had clearly responded to. Rendered as `↪` (after) alongside `↳` (before).

## [0.3.10] - 2026-05-04

### Changed
- README "Install in Claude Code" example now defaults to Setup A (user token only — recommended for personal use). Setup B (bot token) is a one-line addendum. Docker section and `docker-compose.yml` follow the same convention.

## [0.3.9] - 2026-05-04

### Changed
- Empty messages (Slackbot pings, webhooks with no body) are now filtered out before rendering. Channels left with no content after filtering are dropped from the digest entirely. Saves ~40% tokens on workspaces with many empty bot pings.
- `formatUserDisplay` is now case-insensitive when deciding whether to suppress the `(handle)` parenthetical: `Slackbot (slackbot)` collapses to `Slackbot`.
- `LogChannelDigest` skips per-band sample listings when every pattern in the band has empty content; the histogram still shows the count.

## [0.3.8] - 2026-05-04

### Added
- Git/CI channels (`#git-*`, `#ci-*`, names containing `deploy`) detected as a stricter sub-class of log channels and rendered in **GIT MODE**: events collated per workflow key (issue ID, MR number, branch name, or deploy target), with the action timeline and actors summarized on one line. Replaces the noisy per-event listing for git-bot feeds.

## [0.3.7] - 2026-05-04

### Added
- `get_mentions` gains `with_context` (bool, default false) and `context_messages` (int, default 3). When enabled, each mention is followed by N preceding messages from the same channel/DM rendered as indented `↳` lines, so short replies like "thanks" / "ok" / "спасибо" carry the prior context inline.

## [0.3.6] - 2026-04-30

### Changed
- `list_users` output now includes `profile_updated=YYYY-MM-DD`. New `with_activity` (bool, default false) opt-in fetches each user's last-message date via `search.messages from:@handle` (parallel, 4 workers) and appends `last_post=YYYY-MM-DD`. Slack does not expose account creation date through the API; profile-update + last-post are the closest seniority signals.

## [0.3.5] - 2026-04-30

### Added
- `list_users` tool — enumerate active workspace users with handle, real name, admin/owner/guest/bot flags. `include_bots` (bool, default false) opt-in for bot/integration accounts. Useful for auditing handle conventions and onboarding gaps.

## [0.3.4] - 2026-04-30

### Changed
- User names in digests render as `"Real Name (handle)"` so the LLM can correlate Slack handles with the human behind them. Falls through to whichever field is available; no parens when the two would be identical.

## [0.3.3] - 2026-04-30

### Fixed
- `Unread()` no longer short-circuits on `unread_count == 0`. Slack reports zero for muted and high-traffic channels even when messages newer than `last_read` exist; the digest now drives off `last_read` alone, surfacing those channels.

## [0.3.2] - 2026-04-30

### Fixed
- **`get_unread_summary` now covers direct messages and group DMs.** Previously, `JoinedChannels` only requested `public_channel` and `private_channel` types from `users.conversations`, silently dropping every DM. Operators saw "all caught up — 0 unread" while `get_mentions` showed dozens of hits in DMs. Types list now includes `im` and `mpim`. See `docs/adr/0009-include-direct-messages-in-unread-sweep.md`.

### Changed
- **Digest headers are now caller-prefixed.** `format.ChannelDigest` and `format.LogChannelDigest` previously hardcoded a `#` prefix in the heading (`## #channelname`). They now take a verbatim `channelLabel` so callers can pick the right prefix per channel kind: `#` for channels, `@peer` for IMs, `mpdm-...` for group DMs. New helper `tools.channelDisplayLabel(ctx, ch, users)` does the routing. LLM consumers that pattern-match on `## #` should relax to `## ` followed by the label.
- README and docker-compose example `SLACK_CHANNELS` switched to generic placeholders.

### Added
- 6 new unit tests in `internal/tools/unread_dm_test.go` covering each branch of `channelDisplayLabel` (regular channel, empty-name channel, mpim with name, mpim without name, im without user, im with user).

## [0.3.1] - 2026-04-30

### Changed
- **Log-mode rendering now dedupes near-identical messages.** A new `canonicalSignature` pass replaces URLs, IPv4 addresses, hex IDs (≥7 chars), and digit runs with placeholders, lowercases, and collapses whitespace. Messages sharing a signature group into a single `LogPattern` rendered as `"[hh:mm bot] body (×N similar)"`. `samplesPerBand` parameter now caps distinct patterns per band (still default 3); same name, sharper semantics. See `docs/adr/0008-log-pattern-dedup.md`.

### Added
- `format.LogPattern{Sample, Count, Signature}` — public type used by `LogBand.Patterns`.
- `LogBand.Patterns []LogPattern` — preferred field; renderer prefers it over the legacy `Samples` path. Existing callers that populate `Samples` keep getting per-message rendering (backwards compatible).
- 33 new unit tests in `internal/tools/dedup_test.go` covering each regex (URL > IP > hex > digit ordering), family-merge invariants, recency tiebreak in pattern sort, top-N + remainder math, and the renderer's pattern + legacy-fallback paths.

### Notes
- Conservative dedup: alerts that differ by alphabetic detail stay distinct (e.g. `"high cpu on dc1"` vs `"high cpu on dc-1"` — hyphen alone won't merge them). This is intentional — over-merging genuinely different incidents costs more than rendering two near-duplicate lines.

## [0.3.0] - 2026-04-30

### Added
- **Log-channel mode in `get_unread_summary`.** Bot-driven channels (monitoring, ci, registry, cloud, etc.) are auto-detected and rendered as a severity histogram (`FATAL=2 ERROR=12 WARN=3 INFO=8`) followed by sample messages per band, instead of the per-message digest used for human conversations. Saves ~70% of the tokens these channels used to consume. See `docs/adr/0007-log-channel-mode.md`.
- **Auto-detection heuristic** — channels are classified as logs when ≥50% of unread messages are bot-authored (`bot_id` set or `bot_message` subtype) OR when the channel name contains `log`, `alert`, `alarm`, `monitor`, `monitoring`, `metric`/`metrics`, `report`/`reports`, `cron`, or `incident`. Name fallback catches webhook-style integrations that post under real user accounts.
- **`log_mode` parameter** (`auto` | `off`, default `auto`) — escape hatch when auto-detection misclassifies.
- **`log_samples_per_band` parameter** (number, default `3`) — cap on the "recent X" sample list per severity band.
- New types: `format.LogBand`, `format.LogChannelDigest`, `tools.LogSeverity` with five bands (FATAL > ERROR > ALERT > WARN > INFO).

### Notes
- Log mode does NOT inline thread replies or mention markers in the rendered output. Bot channels rarely thread, and humans following up on an alert are low-volume; if needed, drop to `log_mode=off` for the full digest.
- Severity classification reuses the same English log-vocabulary as the v0.2.8 urgency keyword block, so a message that bumps urgency for channel ranking will also classify into the matching band.

## [0.2.8] - 2026-04-30

### Added
- **`urgency_weight` parameter on `get_unread_summary`** — multiplier on the urgency score before ranking (default `1.0`). Zero or negative values fall back to the default; pass `0.5` to dampen, `2.0` to amplify. See `docs/adr/0006-urgency-tuning-and-log-channel-keywords.md`.
- **`urgency_keywords` parameter on `get_unread_summary`** — comma-separated extra keywords additive to the built-in en/ru list. Useful for domain-specific terms like `"p0, prod down, internal-tool"` without redeploying.
- **English log-severity keywords in the built-in list** — `error`, `errors`, `failed`, `failure`, `fatal`, `alert`, `exception`, `panic`, `outage`, `timed out`, plus Russian `не отвечает`. Bot-driven channels (zabbix / gitlab / harbor / aws) now surface real failures above routine info without configuration.

### Notes
- Deliberately omitted from the built-in list: `down` (matches `downloaded`/`markdown`/`cooldown` — too noisy) and `fail` (superset of `failed` and `failure`, would double-score). Both can still be added via `urgency_keywords` on a per-call basis.

## [0.2.7] - 2026-04-30

### Changed
- **`get_unread_summary` now ranks channels by urgency, not just volume.** A new heuristic in `internal/tools/urgency.go` scores each unread channel from per-message signals: question marks (capped at 3 per message), urgency keywords in English and Russian (`urgent`/`срочно`/`сломалось`/...), urgency-suggesting reactions (`rotating_light`, `fire`, `warning`, ...), and recency (`<1h` and `<6h` bands). A single keyword outranks ~9 plain messages; mentions of the operator still dominate any non-mention channel. See `docs/adr/0005-urgency-heuristic-for-unread-ranking.md`.

### Added
- `internal/tools/urgency.go` + `internal/tools/urgency_test.go` (14 cases): per-signal tests, recency bands, ranking-interaction invariants (mention > urgency > volume), full-width `？` handling, keyword case-insensitivity in Cyrillic.

## [0.2.6] - 2026-04-30

### Added
- **`mentions_only` parameter on `get_unread_summary`** — when true, returns only channels containing at least one direct `<@U_OPERATOR>` mention (top-level or in a thread reply). Header switches to `# Unread summary (mentions only)` so callers can distinguish. See `docs/adr/0004-unread-summary-mentions-only-and-reply-cap.md`.
- **`thread_preview_replies` parameter on `get_unread_summary`** — overrides the per-thread inline reply cap (default 3). Plumbed through as `format.WithThreadPreviewReplies(n)`; non-positive values fall back to `format.ThreadPreviewReplies`.

### Changed
- Tool helpers in `internal/tools/unread.go` (`channelMentions`, `filterMentions`, `rankUnread`, `collectUserIDsWithReplies`) are now covered by `internal/tools/unread_helpers_test.go` — 16 new cases.

## [0.2.5] - 2026-04-30

### Added
- **Thread context in `get_unread_summary`.** Top-level unread messages that are thread parents now have their post-`last_read` replies fetched and rendered indented (`↳ ...`) under the parent. Capped at 3 replies per thread with a `+N more replies` collapse for the rest. See `docs/adr/0003-unread-summary-thread-context-and-mention-marker.md`.
- **Mention markers (`🏷️`) in the unread digest.** Messages whose body contains `<@U_OPERATOR>` are prefixed with a marker character so the LLM (and the human) can spot direct asks at a glance. The operator's user ID is resolved once via `auth.test` and cached.
- **Mention-aware channel ranking.** `get_unread_summary` now sorts channels with at least one direct mention ahead of busier-but-impersonal channels.
- `UnreadService.Self(ctx)` — cached self-user resolution for tools that need to know who "you" are (Slack-side).
- `format.WithMentionHighlight` / `format.WithThreadReplies` — variadic `DigestOption` API; existing `ChannelDigest` callers unchanged.

### Limits
- Replies on threads whose parent is *already* read are not surfaced by `get_unread_summary` (would require a per-channel `latest_reply > last_read` scan). Use `get_mentions` for that case — it hits `search.messages` and catches the mention regardless of thread state.

## [0.2.4] - 2026-04-30

### Fixed
- **stdio transport now exits when its parent MCP host process dies.** Previously, hosts that disconnected without closing stdin (e.g. some Claude Code reconnect paths) left orphan `slk-mcp` processes around, requiring manual `pkill`. The new `internal/lifecycle.WatchParent` polls `os.Getppid()` and exits when it changes (parent reparented to PID 1 / launchd). See `docs/adr/0002-parent-pid-watcher-for-stdio-orphans.md`.

### Added
- `internal/lifecycle` package with `WatchParent` plus 6 unit tests covering ppid-change detection, single-shot semantics, context-cancel exit, nil-logger safety, and zero-interval default behaviour.

## [0.2.3] - 2026-04-30

### Fixed
- **`get_unread_summary` no longer reports "0 unread" when channels have new messages.** `UnreadAll` was filtering channels using `unread_count` from `users.conversations`, which Slack does not populate on that endpoint. Filter is now driven by the per-channel `conversations.info` lookup (which already short-circuits when caught up). See `docs/adr/0001-unread-summary-trusts-conversations-info.md`.

### Added
- Unit tests for the unread service (`internal/slack/unread_test.go`) covering the regression, token gating, last-read boundary handling, pagination, and `mark_read`.

## [0.2.2] - 2026-04-30

### Added
- **Channel auto-discovery** — when no `channels` argument is passed and `SLACK_CHANNELS` is empty, the digest, recap, and decision tools fall back to every channel the active identity has joined (user token: `users.conversations`; bot token: bot's joined channels).
- New env var `SLACK_AUTODISCOVER_LIMIT` (default `50`) caps the auto-discovered list.
- `Client.JoinedChannelNames(ctx, limit)` — single entry point for the active identity's channels, sorted by member count, archived filtered.

### Changed
- `parseChannelList` no longer takes a defaults argument; channel resolution is now centralised in `resolveTargetChannels` (input → config → auto).
- Tools log the resolved channel count when auto-discovery runs.

## [0.2.1] - 2026-04-14

### Changed
- **Token model is now flexible** — at least one of `SLACK_TOKEN` (`xoxb-`) or `SLACK_USER_TOKEN` (`xoxp-`) is required, not both. A user-only setup is now fully supported and acts as the authenticated user for all API calls (posts appear under the user's name).
- `slack.Client` picks the primary API from `Config.PrimaryToken()`; when the user token is primary, the bot HTTP client pool is not allocated.
- Startup log now reports the active token mode (`bot-only`, `user-only`, `bot + user`).
- `ErrMissingBotToken` → `ErrMissingToken`.
- README: split "Create a Slack App" into user-only (Setup A) and bot (Setup B) recipes.

## [0.2.0] - 2026-04-14

### Added
- **`get_unread_summary`** — smart summary of every unread message across joined channels, grouped per channel. Requires `SLACK_USER_TOKEN`.
- **`get_mentions`** — direct mentions of the authenticated user over a time window.
- **`mark_read`** — mark a channel as read up to a given message timestamp.
- **User token support** (`SLACK_USER_TOKEN`, `xoxp-...`) alongside the bot token. Gates unread/mentions/mark_read tools.
- **Rate-limit handling** — `internal/slack/ratelimit` retries on `429` with the `Retry-After` value Slack returns, up to 5 attempts.
- **Context propagation** — every Slack API call uses the `*Context` variant, so tool cancellation and timeouts flow through.
- **Compact output formatter** (`SLACK_COMPACT=true` by default) — single-line messages with truncation markers (`+127 chars`) and per-channel caps (`+N more messages`) to reduce LLM token consumption.
- **Structured logging** with `log/slog` (JSON, stderr). Configurable via `-log-level` or `SLACK_LOG_LEVEL`.
- **Graceful shutdown** on SIGINT/SIGTERM with a 10 s timeout for HTTP transports.
- `-version` flag.
- Unit tests for config parsing and formatters.

### Changed
- **Architecture** — `slack.Client` now composes narrow services: `Channels`, `Messages`, `Users`, `Search`, `Unread`. Tool handlers depend on services they actually use.
- **User name resolution** — cached behind a `sync.RWMutex` and batched via `UserService.NamesFor`.
- **Search** now prefers the user token when configured (`search.messages` is gated on user tokens for newer Slack apps).
- Tool handlers now consistently return `NewToolResultError` for user-facing errors and use `errors.Is` / wrapped errors internally.
- `DISABLED_TOOLS` is checked per-tool at registration time instead of post-hoc in the `_tool_manager` map.

### Fixed
- Concurrent access to the channel/user caches is now safe.
- Whitespace collapsing in message bodies (multi-line messages no longer break single-line output).

## [0.1.0] - 2026-04-14

### Added
- Initial release
- 10 tools: list_channels, get_channel_info, get_channel_digest, get_multi_channel_digest, get_morning_recap, search_messages, find_decisions, get_thread, get_user_messages, post_message, add_reaction
- Morning recap with decision detection (keywords + reactions)
- Multi-channel digest in a single call
- Slack search syntax support (from:@user, in:#channel, has:link)
- Read-only mode (`SLACK_READ_ONLY=true`)
- Tool filtering via `DISABLED_TOOLS`
- Default channels via `SLACK_CHANNELS` env var
- Docker support (Alpine-based, ~15 MB image)
- SSE and streamable-http transports
