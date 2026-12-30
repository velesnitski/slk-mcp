# slk-mcp

[![Tests](https://github.com/velesnitski/slk-mcp/actions/workflows/test.yml/badge.svg)](https://github.com/velesnitski/slk-mcp/actions/workflows/test.yml)
[![Go](https://img.shields.io/badge/go-1.26%2B-00ADD8.svg?logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)
[![Release](https://img.shields.io/github/v/release/velesnitski/slk-mcp)](https://github.com/velesnitski/slk-mcp/releases)
[![Tools](https://img.shields.io/badge/tools-37-purple.svg)](#tools)
[![Stars](https://img.shields.io/github/stars/velesnitski/slk-mcp?style=social)](https://github.com/velesnitski/slk-mcp/stargazers)

Slack MCP server for [Claude Code](https://claude.com/claude-code), [GitHub Copilot](https://github.com/features/copilot), [Cursor](https://cursor.com), [JetBrains IDEs](https://www.jetbrains.com/help/idea/mcp.html), and any MCP-compatible client.

**What it does:** smart unread summaries across one or several workspaces, your open commitments with their deadlines, morning recaps, mentions tracking, decision detection, voice-note and huddle transcription, message search, thread reading, and posting.

**Written in Go** — single ~10 MB binary, ~15 MB Docker image, no runtime, no zombie processes.

## Quick start

> **Claude Desktop or Cowork (macOS / Windows)?** Install the desktop
> extension: download `slk-mcp-<version>.mcpb` from the
> [latest release](https://github.com/velesnitski/slk-mcp/releases/latest),
> open it, and paste your token into the form the app shows. See
> [docs/INSTALL.md](docs/INSTALL.md#claude-desktop-and-cowork-macos-and-windows).
> Or let Claude walk you through it: paste the prompt from
> [Cowork or Claude Desktop: ask Claude to set it up](docs/INSTALL.md#cowork-or-claude-desktop-ask-claude-to-set-it-up)
> into a Cowork task.
>
> **Installing with a coding agent?** Give it this repo and point it at
> **[docs/INSTALL.md](docs/INSTALL.md)**: a from-scratch guide that says
> which steps the agent runs and which happen in your browser, generates a
> one-click "create Slack app" link, and keeps the token out of the chat.

### 1. Create a Slack App

Pick **one** of the setups below depending on how you want slk-mcp to act.

#### Setup A — user token only (recommended for personal use)

Use this if you want slk-mcp to act as **you**: posts appear under your name,
DMs and private channels work out of the box, full unread/mentions support.
You don't need to invite anything to channels.

Create the app from a manifest, so every scope is set in one step:
[api.slack.com/apps](https://api.slack.com/apps) → **Create New App** →
**From a manifest** → paste
[`slack-app-manifest.yaml`](slack-app-manifest.yaml) (full tool set) or
[`slack-app-manifest.readonly.yaml`](slack-app-manifest.readonly.yaml)
(nothing that writes; pair with `SLACK_READ_ONLY=true`). `make manifest-url`
prints a link with the manifest pre-filled. A test keeps the full manifest
in step with every scope the code uses.

**Install to Workspace**, copy the **User OAuth Token** (`xoxp-...`) → `SLACK_USER_TOKEN`.

#### Setup B — bot token (shared team use)

Use this if you want slk-mcp to act as a **bot**: posts appear as the bot,
the bot must be invited to channels. Unread/mentions tools stay hidden
unless you also add a user token.

Under **OAuth & Permissions → Bot Token Scopes**, add:

- `channels:history`, `channels:read`
- `groups:history`, `groups:read`
- `users:read`
- `chat:write` (optional — for `post_message`)
- `reactions:write` (optional — for `add_reaction`)
- `reactions:read` (optional — completes long reactor lists in `get_message reactors=true`)

Optional — add **User Token Scopes** to unlock `get_unread_summary`, `get_mentions`, `mark_read`:

- `channels:history`, `groups:history`, `im:history`, `mpim:history`
- `users.profile:read`, `search:read`

**Install to Workspace**, copy:

- `xoxb-...` — Bot User OAuth Token → `SLACK_TOKEN`
- `xoxp-...` — User OAuth Token → `SLACK_USER_TOKEN` (optional)

Invite the bot to channels: `/invite @your-bot`.

### 2. Install in Claude Code

Build the binary (Go 1.26+):

```bash
go install github.com/velesnitski/slk-mcp@latest   # → $(go env GOPATH)/bin/slk-mcp
```

**Setup A (user token only — recommended).** `read -s` keeps the token out
of the screen and shell history:

```bash
read -rs SLACK_USER_TOKEN && \
claude mcp add slack --scope user \
  -e SLACK_USER_TOKEN="$SLACK_USER_TOKEN" \
  -- "$(go env GOPATH)/bin/slk-mcp" -transport stdio; \
unset SLACK_USER_TOKEN
```

Or via config file (`~/.claude.json`):

```json
{
  "mcpServers": {
    "slack": {
      "command": "/absolute/path/to/slk-mcp",
      "args": ["-transport", "stdio"],
      "env": {
        "SLACK_USER_TOKEN": "xoxp-your-user-token"
      }
    }
  }
}
```

Restart Claude Code afterwards; it reads the server list at session start.

**Setup B (bot token):** add `-e SLACK_TOKEN=xoxb-...` instead of (or alongside) the user token. Bot must be invited to each channel; unread/mentions/DM tools stay hidden unless a user token is also set.

### 3. Try it

- *"Summarise my unread messages"*
- *"What happened in #general overnight?"*
- *"Morning recap"*
- *"Any mentions of me in the last 24 hours?"*
- *"What decisions were made this week across my channels?"*
- *"Search for messages about database migration"*
- *"What did alex say about the deployment?"*
- *"What do I owe today, and whom should I ping?"*
- *"Transcribe the latest voice note from @alex"*

## Tools

### Without user token (bot-token only)

| Tool | Description |
|---|---|
| `list_channels` | List channels the bot can see, ordered by member count |
| `get_channel_info` | Topic, purpose, member count, created date |
| `get_channel_digest` | Compact digest of one channel — or a DM, addressed as `@handle` or a bare `U…` user id; `with_replies=true` inlines thread discussions |
| `read_canvas` | Read a canvas by link or `F…` id, or canvases in a channel/DM (tab + shared); `date`/`match` select per-meeting notes, `list_only` lists them |
| `get_multi_channel_digest` | Digest across multiple channels |
| `get_morning_recap` | Decisions + activity across channels |
| `search_messages` | Workspace search (Slack syntax); a forwarded message shows the original's author and text |
| `find_decisions` | Messages that look like decisions (keywords + reactions) |
| `get_thread` | Full thread replies |
| `get_message` | One message verbatim with metadata; `reactors=true` names who reacted, per emoji and as one roster |
| `get_user_messages` | Recent messages from a specific user |
| `list_users` | Active workspace users with Slack ID, handle, real name, title and role flags; `with_email` adds emails, `email_domain` filters by domain; `filter` also matches a whole Slack ID |
| `sync_slack_prefs` | Try to read your Slack VIP list and starred conversations and keep them locally (IDs only); Slack refuses most apps, and the tool says so – `SLACK_VIP_USERS` and `SLACK_STARRED_CHANNELS` set the same by hand |
| `list_usergroups` | User groups (the `@handle` that tags a team at once) with their members |
| `manage_usergroup` | Create a user group or set, add or remove its members by handle or name (disabled in `SLACK_READ_ONLY`) |
| `post_message` | Post a message; `@handle`, `@Full Name` or `@group` becomes a real mention (disabled in `SLACK_READ_ONLY`) |
| `add_reaction` | Add an emoji reaction (disabled in `SLACK_READ_ONLY`) |
| `edit_message` | Replace the text of a message by permalink or channel+ts — only ones this token posted (disabled in `SLACK_READ_ONLY`) |
| `delete_message` | Delete a message by permalink or channel+ts — only ones this token posted (disabled in `SLACK_READ_ONLY`) |
| `set_status` | Set/clear your custom status (text + emoji + auto-expiry) and optional presence; you-global by default (disabled in `SLACK_READ_ONLY`, needs user token) |
| `set_presence` | Flip presence away/auto WITHOUT touching your status; you-global by default (disabled in `SLACK_READ_ONLY`, needs user token) |
| `set_dnd` | Pause/resume notifications — Do Not Disturb snooze (actually silences, unlike a status); you-global by default (disabled in `SLACK_READ_ONLY`, needs user token + `dnd:write`) |
| `download_audio` | Download audio attachments (voice messages) to local temp files for transcription |
| `view_image` | Fetch image attachments (screenshots, photos, cards) and return them inline so the model can see them |
| `read_document` | Read text attachments (HTML, Markdown, TXT, CSV, JSON, source) inline; HTML is flattened to plain text, keeping embedded JSON/Markdown payloads. PDFs are text-extracted, with pages that are only pictures named so they can be read visually; `keep_file` returns any attachment as a raw local file |
| `transcribe_audio` | Voice message, audio/video clip, or recorded huddle → text via a local whisper.cpp install; degrades to `download_audio` behaviour when the toolchain is missing |
| `analyze_audio_tone` | Vocal tone of a voice message — loudness range (LRA) + native pitch (f0 mean/variability) — to gauge calm vs agitated/shouting; needs only ffmpeg |

### With user token (`SLACK_USER_TOKEN`)

| Tool | Description |
|---|---|
| `get_unread_summary` | Unread messages across all joined channels and every configured workspace, most urgent first with DMs on top; returns a delta cursor so the next call shows only what is new, and skips conversations idle since you last read them; channels cut by the size cap come with a ready next-page call (`channels=`) |
| `get_mentions` | Messages that mention you, each with its link; `pending_only=true` keeps the unanswered ones and shows your own reaction; `summary=true` returns load stats (by sender / channel, DM split) instead of the list |
| `get_my_actions` | Your open commitments: what you promised, what others asked of you, and what you asked of others — with the deadline each names ("until tomorrow" said yesterday is due today), judged open or done from what followed (a delivery like "deployed" or a posted task id closes it; an urgency word alone such as "горит" is a remark, not an ask); `due=today` (default) also lists what needs a ping; with `SLACK_MEETING_ITEMS_CMD` set, also what you promised on calls, marked when Slack already holds it or a later DM seems to deliver it; open items stay listed past the search window until settled (up to 31 days) |
| `mark_read` | Mark a channel read through a given timestamp |
| `edit_canvas` | Edit a canvas as you: append/prepend, insert before/after, replace or delete a section found by its text, replace the whole canvas, rename; `dry_run` previews (disabled in `SLACK_READ_ONLY`, needs `canvases:write`) |
| `get_list_items` | Read the items of a Slack List by its `list_id` (needs `lists:read`) |
| `list_scheduled_messages` | Your pending scheduled (queued-to-send) messages with send time + channel; you-global by default |
| `export_conversations` | Append conversations to a local append-only JSONL corpus, losslessly: threads, reactions with their actors, edit flags, attachments, permalinks — for knowledge bases and audits |
| `archive_channel` | Archive a channel; reversible (disabled in `SLACK_READ_ONLY`, needs `channels:manage` or `groups:write`) |
| `unarchive_channel` | Restore an archived channel (disabled in `SLACK_READ_ONLY`) |

## How-to: transcribe voice messages

Slack voice notes are `audio/mp4` (.m4a) attachments, fetched with the
server's own token (the token never leaves the server process; requires
the **`files:read`** scope, or Slack answers with its sign-in page and
the tool reports a scope error).

A permalink to a thread's root also reaches a voice note posted as a
**reply**: if the linked message carries no audio, the thread is scanned
for the newest matching attachment — so you can copy the link on the
parent message and still transcribe the reply.

Scopes per resolution mode: a permalink or file URL needs only
**`files:read`**; **latest-mode** (`channel` with no timestamp) also
needs **`im:history`** to read the DM, plus **`users:read`** and
**`im:write`** when the channel is an `@handle`. On a missing scope the
tool now names the workspace and the exact scope to add — so in a
multi-workspace setup you can tell which app to reinstall.

**One call** — `transcribe_audio` runs the whole pipeline under the
hood when [whisper.cpp](https://github.com/ggerganov/whisper.cpp) is
installed:

```bash
# one-time setup (same as below); then:
# transcribe_audio { "permalink": "https://<workspace>.slack.com/archives/D.../p...", "language": "ru" }
# → transcript text. Missing toolchain? The tool falls back to
#   download_audio behaviour: local file path + a setup hint.
#
# No permalink and no ts? Point at the conversation and get its newest
# voice note (latest-mode) — ideal for empty-text memos search can't find:
# transcribe_audio { "channel": "@teammate", "from": "me", "language": "ru" }
#   channel: a DM as @handle, or a #name / C·G·D id. from: @handle or "me".
```

Optional overrides: `SLACK_FFMPEG_BIN`, `SLACK_WHISPER_BIN` (defaults:
PATH lookup of `ffmpeg` / `whisper-cli`) and `SLACK_WHISPER_MODEL`
(default: `~/.cache/whisper/ggml-small.bin`).

If whisper's GPU backend fails on your build (some whisper.cpp releases
abort on Metal while loading the model), the run is retried on the CPU
and later files go straight to the CPU for the rest of the session — no
setting needed. See ADR 134.

**Manual** — `download_audio` just fetches the file; pair it with any
local speech-to-text engine:

```bash
# one-time setup
brew install whisper-cpp ffmpeg
mkdir -p ~/.cache/whisper
curl -L -o ~/.cache/whisper/ggml-small.bin \
  "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-small.bin"
```

```bash
# 1. download the voice note (MCP call — returns a local temp path)
#    download_audio { "permalink": "https://<workspace>.slack.com/archives/D.../p..." }

# 2. convert to 16 kHz mono WAV and transcribe (pick your language via -l)
ffmpeg -y -i /tmp/slk-audio-<id>-<name>.m4a -ar 16000 -ac 1 /tmp/voice.wav
whisper-cli -m ~/.cache/whisper/ggml-small.bin -l ru -np /tmp/voice.wav
```

Model sizes trade accuracy for speed: `ggml-base.bin` (142 MB, fast),
`ggml-small.bin` (466 MB, good multilingual balance), `ggml-medium.bin`
(1.5 GB), `ggml-large-v3.bin` (3 GB, best). For typical voice notes,
`small` is enough. An MCP client (e.g. Claude Code) can run the whole
chain from a single message permalink.

## Headless mode (scripts and schedulers)

The same binary runs any tool once from the command line, for cron,
launchd, CI jobs or another bot. It calls the MCP server in-process, so
the tools, their output and the `SLACK_READ_ONLY` / `DISABLED_TOOLS`
gating are exactly what an MCP client gets.

```bash
slk-mcp tools                      # what is available (--json: full schemas)
slk-mcp run get_my_actions due=today
slk-mcp run get_unread_summary after="$CURSOR" --json   # .cursor feeds the next run
slk-mcp run transcribe_audio permalink=https://<workspace>.slack.com/archives/D…/p… language=ru
echo '{"channel":"#general","hours":4}' | slk-mcp run get_channel_digest --args -
slk-mcp run get_my_actions due=today drafts=true --post @me   # morning digest in your own DM
```

- `--post @me` (or `--post '#channel'`) also sends the result to Slack
  through `post_message`, with mentions left as text so a digest pings
  no one. An all-clear result is not posted unless `--post-empty` is
  given; a result longer than a Slack message is cut at a line break.
  A morning digest from launchd or cron needs the same environment the
  MCP server gets (tokens, `SLACK_VIP_USERS`, `SLACK_MEETING_ITEMS_CMD`):
  keep it in a file only you can read and source it in the job.

- Arguments are `key=value`, typed by the tool's schema; unknown keys are
  refused with the list of valid ones. `--args` takes a JSON object
  (or `-` for stdin); pairs override it.
- `--json` prints one object: `tool`, `args`, `ok`, `text`, `cursor`
  (the delta token from a trailing `cursor:` line), `images` (base64).
- Exit codes: `0` success, `1` the tool reported an error, `2` a usage
  error (unknown tool, bad argument, missing token).
- Logs go to stderr at `warn` by default, so stdout carries only the
  result. `--timeout` (default `5m`) bounds the call.
- For scheduled reads, set `SLACK_READ_ONLY=true`: write tools then do
  not exist at all.

## Environment variables

| Variable | Required | Description |
|---|---|---|
| `SLACK_TOKEN` | one of | Bot User OAuth Token (`xoxb-...`). |
| `SLACK_CLIENT_ID` | one of | Client ID of an app created from a **Sign in with Slack** manifest (`slack-app-manifest.signin*.yaml`). No token to copy: on first use slk-mcp opens Slack's consent page, and the token is kept in the system credential store (macOS Keychain, Windows Credential Manager) and renewed automatically. `slk-mcp login` / `logout` from a terminal. Primary workspace only. ADR 159. |
| `SLACK_USER_TOKEN` | one of | User OAuth Token (`xoxp-...`). Required for unread/mentions. At least one of `SLACK_TOKEN` / `SLACK_USER_TOKEN` must be set. |
| `SLACK_WORKSPACE_NAME` | No | Cosmetic label for the primary workspace, shown in merged digests (default: `primary`). |
| `SLACK_WORKSPACES` | No | JSON array of *additional* workspaces. Each entry: `{"name","bot_token","user_token","channels","priority_channels","date_order","locale"}` (all but at least one token optional). Tokens are workspace-scoped, so each extra Slack space needs its own token pair. Labels live in the JSON values — no per-workspace env keys. See [Multiple workspaces](#multiple-workspaces). |
| `SLACK_CHANNELS` | No | Default channels for digest/recap (comma-separated). If unset, tools auto-discover the channels you've joined. |
| `SLACK_PRIORITY_CHANNELS` | No | Channels (names or IDs, comma-separated) that `get_unread_summary` always shows for its window, even when you have already read them — first in the output, marked `★`, with `· read` when nothing in them is new to you. Window: `priority_hours` (default 24) or everything after the `after` cursor. Channels it cannot find are named in the output. Per extra workspace: `priority_channels`. ADR 112. |
| `SLACK_AUTODISCOVER_LIMIT` | No | Cap on auto-discovered channel count when `SLACK_CHANNELS` is unset (default: `50`) |
| `SLACK_READ_ONLY` | No | `true` to disable `post_message`, `edit_message`, `add_reaction`, `delete_message`, `mark_read`, `manage_usergroup`, `edit_canvas`, `set_status`, `set_presence`, `set_dnd`, `archive_channel`, `unarchive_channel` |
| `SLACK_FFMPEG_BIN` | No | ffmpeg binary for `transcribe_audio` (default: `ffmpeg` from PATH) |
| `SLACK_WHISPER_BIN` | No | whisper.cpp binary for `transcribe_audio` (default: `whisper-cli` from PATH) |
| `SLACK_WHISPER_MODEL` | No | ggml model file for `transcribe_audio` (default: `~/.cache/whisper/ggml-small.bin`) |
| `SLACK_VIP_USERS` | No | Names or handles whose messages come first, as in Slack's VIP list (which has no API): their conversations lead `get_unread_summary`, their asks lead `get_my_actions` and are listed for a reply at once, e.g. `Pat Novak,sam.lee` |
| `SLACK_STARRED_CHANNELS` | No | Channels (names or IDs) that come right after VIP conversations in `get_unread_summary`, marked `☆` – Slack does not give its own starred list to apps |
| `SLACK_STATE_DIR` | No | Where slk-mcp keeps your Slack VIP list and starred conversations between runs (default: the user cache directory + `/slk-mcp`; `off` disables it) |
| `SLACK_MEETING_ITEMS_CMD` | No | Command printing your meeting commitments as JSON for `get_my_actions`, run without a shell with `since=<days>d` appended, e.g. `/path/to/wispr-mcp run list_action_items owner=me format=json --json` |
| `SLACK_LOCALE` | No | A locale such as `en-US`, `en-GB`, `ru-RU` (`en_US.UTF-8` also accepted). Sets defaults only: `en-US` means month-first dates and a 12-hour clock; `en-GB`/`ru-RU` day-first and 24-hour; `en-AU`/`en-CA`/`en-IN` day-first and 12-hour. `SLACK_DATE_ORDER` and `SLACK_CLOCK` override each part. The machine's `LANG` is deliberately not read. Per extra workspace: `locale` (date order only). ADR 154. |
| `SLACK_AUTHOR_DATE_ORDER` | No | `true` (default) reads each message's numeric dates in its **author's** order when their Slack profile makes it clear: a month-first locale (en-US) **and** a US time zone means month-first; any other deliberately chosen locale (en-GB, ru-RU, uk-UA…) means day-first. Slack's default locale is en-US, so en-US outside the US says nothing and the workspace order applies. `false` reads every message in the workspace order. ADR 155. |
| `SLACK_CLOCK` | No | `24h` (default) or `12h`: how every tool prints times (`15:04` or `3:04 PM`). Default comes from `SLACK_LOCALE`. |
| `SLACK_DATE_ORDER` | No | How `get_my_actions` reads and prints numeric dates: `dmy` (default; "by 12/3" is 12 March, shown as `Fri 27.11`) or `mdy` (US; "by 12/3" is December 3, shown as `Fri 11/27`). `en-US` is accepted as `mdy`. Dotted dates (`12.11`) stay day-first, and a date that exists only one way ("12/25") is read that way in either order. Per extra workspace: `date_order`. ADR 152. |
| `SLACK_DIGEST_HOURS` | No | Default digest lookback (default: `24`) |
| `SLACK_MAX_MESSAGES` | No | Cap on messages fetched per channel per call (default: `200`) |
| `SLACK_SWEEP_TIMEOUT` | No | Seconds `get_unread_summary` / `get_mentions` may spend fetching before returning what they have, naming what they skipped (default: `100`; `0` = no limit). A workspace that did not finish keeps its delta cursor |
| `SLACK_SWEEP_EXCLUDE` | No | Comma-separated workspace labels that `get_unread_summary` / `get_mentions` skip unless asked by name; the output names them and keeps their delta cursor |
| `SLACK_LOG_FILE` | No | Also append logs to this file (created `0600`, `~/` expanded, rotated to `.1` past 10 MB at startup). Per-phase sweep timings land here, since MCP hosts don't keep a server's stderr |
| `SLACK_COMPACT` | No | `false` to disable compact output (default: `true`) |
| `SLACK_LOG_LEVEL` | No | `debug`, `info`, `warn`, `error` (default: `info`) |
| `DISABLED_TOOLS` | No | Comma-separated list of tool names to hide |

## Multiple workspaces

A single Slack token only sees the workspace it was minted in. To read more
than one workspace, keep your existing `SLACK_TOKEN` / `SLACK_USER_TOKEN` as
the **primary** and add the rest through `SLACK_WORKSPACES`, a JSON array:

```jsonc
SLACK_WORKSPACES=[
  { "name": "secondary", "user_token": "xoxp-...", "bot_token": "xoxb-..." }
]
```

- `name` is a label only — it appears as a `[name]` heading in merged
  output and is never used as a credential key. Workspace names live in the
  JSON **values**, so adding a workspace never introduces a new env var.
- Each entry needs at least one token (`user_token` for unread/mentions).
  `channels` is an optional comma-separated allow-list, same as
  `SLACK_CHANNELS`; `priority_channels` is the per-workspace
  `SLACK_PRIORITY_CHANNELS`; `date_order` (`dmy`/`mdy`) is the
  per-workspace `SLACK_DATE_ORDER`, for a US workspace next to a European one.

With more than one workspace configured, `get_unread_summary` and
`get_mentions` merge every workspace automatically, each under its own
`## [name]` heading. Pass `workspace: "<name>"` to either tool to scope the
call to one workspace. Drill-in tools (`get_channel_digest`, `get_thread`,
`post_message`, …) take the same `workspace` argument and default to the
primary; a permalink picks its workspace by itself.

## Docker

No image is published to a registry; build it from this repo:

```bash
docker build -t slk-mcp .
docker run -d --name slack-mcp \
  -e SLACK_USER_TOKEN=xoxp-your-user-token \
  -p 127.0.0.1:8001:8000 \
  slk-mcp
```

The port is bound to `127.0.0.1`: the server holds your token, so it should
not listen on other interfaces.

Add `-e SLACK_TOKEN=xoxb-...` alongside if you also want a bot token (Setup B).

Connect Claude Code over the network:

```json
{
  "mcpServers": {
    "slack": {
      "type": "url",
      "url": "http://localhost:8001/sse"
    }
  }
}
```

## Architecture

```
slk-mcp/
├── main.go                          # Entry, flags, transport, graceful shutdown
├── internal/
│   ├── config/                      # Env-driven configuration + validation
│   ├── logger/                      # slog JSON logger (stderr)
│   ├── format/                      # Compact LLM-friendly output
│   ├── slack/
│   │   ├── client.go                # Composition root
│   │   ├── channels.go              # ChannelService — list, resolve, info
│   │   ├── messages.go              # MessageService — history, threads, post
│   │   ├── users.go                 # UserService — cached name resolution
│   │   ├── search.go                # SearchService — workspace search
│   │   ├── unread.go                # UnreadService — user-token-only
│   │   └── ratelimit/               # 429 retry with Retry-After
│   └── tools/                       # MCP tool handlers (one file per domain)
└── Dockerfile                       # Multi-stage, non-root, Alpine
```

Services are composed on `slack.Client`; each tool handler depends only on what it needs. Rate-limiting wraps every API call. `context.Context` propagates from tool handlers to the Slack SDK.

## Languages

`get_my_actions` finds commitments by phrase rules in **Russian and
English (US)**, both always on, since one workspace and often one message
mix them. Each language is one table in `internal/actions` (`lexicon_ru.go`,
`lexicon_en.go`) covering promises, requests, follow-up nudges ("any
update?", "ETA?"), completion and acknowledgement words, time off, thanks,
urgency (asap, P0, blocker) and redirects ("ask the ops team"). Deadlines
include EOD/COB, "by 5pm", "Friday EOD", "in a couple of days" and ordinal
dates; numeric dates follow `SLACK_DATE_ORDER`. For a US setup,
`SLACK_LOCALE=en-US` switches dates to `11/27` and times to `3:04 PM`. In a
bilingual workspace, an American's "by 12/3" (December 3) and a European
colleague's (12 March) are each read their own way, from the author's
Slack locale and time zone (`SLACK_AUTHOR_DATE_ORDER`). Golden-phrase tests pin
every category per language, and a new language must fill every category.
ADR 153.

## Decision detection

`find_decisions` and `get_morning_recap` detect decisions by:

**Keywords in text:** "decided", "approved", "let's go with", "agreed", "confirmed", "moving forward", "final answer"

**Reactions on messages:** :white_check_mark:, :heavy_check_mark:, :eyes:, :thumbsup:

## Security

- Tokens passed via environment variables — never hardcoded.
- Stdio transport has zero network exposure.
- Read-only mode available (`SLACK_READ_ONLY=true`).
- Bot only sees channels it's invited to.
- User token only needed for personal workflow features (unread/mentions) — bot token covers everything else.
- No message content is logged, only tool names, channel names, and timings.

## Development

```bash
go build -o slk-mcp .
go test ./...
go vet ./...
```

A `Makefile` wraps the common flows: `make build` (version-stamped), `make test`,
and `make install` (build + sync the `/mcp` dialog label to `slack v<version>`).
The `/mcp` listing shows each server by its **config key** in `~/.claude.json`
(read at session start), not the server-reported name — `make sync-label`
keeps that key current so the dialog never displays a stale version. After
`make install`, **restart** Claude Code (a `/mcp` reconnect isn't enough). ADR 024.

Beyond `go test`: `make fuzz` (FUZZTIME per target, default 30s) explores the
fuzz targets for every parser of untrusted input, and `make mutate` runs
mutation testing with gremlins and fails if any mutant survives. ADR 118.

## Compatibility (1.0)

SemVer applies to the **machine surface**: tool names, argument
names/types/defaults, call semantics, and environment-variable names. A
breaking change to any of these bumps the major version.

The **rendered output text is not contractual** — digests, summaries,
headers, and section labels target an LLM and will keep changing for
density in minor/patch releases. Do not regex the human-readable body;
integrate against the typed arguments and the structured tokens the
tools emit (permalinks, the `cursor:` timestamp, issue IDs under
`include_refs`). See ADR 037.

## License

MIT
