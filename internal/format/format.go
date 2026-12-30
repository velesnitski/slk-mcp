// Package format renders Slack data into compact, LLM-friendly text.
//
// Output is optimised for token efficiency:
//   - One message per line where possible.
//   - Truncation markers with exact counts ("+127 chars", "+5 more").
//   - Empty/zero fields omitted.
//   - Stable field order so cached prompts stay cached.
package format

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	goslack "github.com/slack-go/slack"
)

var (
	mentionRefRe = regexp.MustCompile(`<@([UW][A-Z0-9]+)(?:\|[^>]*)?>`)
	channelRefRe = regexp.MustCompile(`<#([CG][A-Z0-9]{6,})(?:\|([^>]*))?>`)
	linkRefRe    = regexp.MustCompile(`<(https?://[^|>]+)\|([^>]+)>`)
	bareLinkRe   = regexp.MustCompile(`<(https?://[^>]+)>`)

	// bareRefRe matches a mention that has lost Slack's angle brackets:
	// "@U0ABC1234DE" rather than "<@U0ABC1234DE>". Canvases arrive as
	// HTML, and flattening that HTML strips the brackets along with the
	// tags — so by the time the text is readable, the standard markup
	// the other renderers rely on is already gone.
	bareRefRe = regexp.MustCompile(`([@#])([UWCGD][A-Z0-9]{7,})\b`)
)

// CollectRefIDsInText returns every user and channel ID referenced in a
// plain string, in both Slack's angle-bracket markup and the bare form
// left behind when that markup has been stripped. Order is stable
// (first appearance) and IDs are deduped. Pure.
func CollectRefIDsInText(text string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(id string) {
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, re := range []*regexp.Regexp{mentionRefRe, channelRefRe} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if len(m) >= 2 {
				add(m[1])
			}
		}
	}
	for _, m := range bareRefRe.FindAllStringSubmatch(text, -1) {
		if len(m) >= 3 {
			add(m[2])
		}
	}
	return out
}

// RenderCanvasText is RenderText plus the bare-mention pass canvases
// need. Kept separate rather than folded into RenderText so message
// rendering — used on every read surface — keeps its current behaviour
// exactly. Pure.
func RenderCanvasText(text string, refs map[string]string) string {
	text = RenderText(text, refs)
	return bareRefRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := bareRefRe.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		if name, ok := refs[sub[2]]; ok && name != "" {
			return sub[1] + name
		}
		return m // unknown id: leave it, never invent a name
	})
}

// RenderText cleans Slack-flavoured markup in a message body for
// readable, token-efficient output:
//
//   - <@USERID>           → @Display Name (looked up in refs; falls
//     back to USERID when unknown)
//   - <#CHANNELID|name>   → #name (the inline pipe label, when present)
//   - <#CHANNELID>        → #channel-name (looked up in refs) or
//     #CHANNELID as a last-resort fallback — never
//     dropped, since the ID alone is correlatable
//   - <url|label>         → label, or the URL (scheme dropped) when the
//     label is only Slack's display of the URL itself — see linkText
//   - <url>               → (dropped — caller can re-add a [link]
//     marker if needed)
//
// refs may be nil and may mix user and channel display names; Slack ID
// prefixes (U/W vs C/G) keep the namespaces distinct so a single map is
// safe. Returns text unchanged if it contains no markup.
func RenderText(text string, refs map[string]string) string {
	if text == "" {
		return ""
	}
	text = mentionRefRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := mentionRefRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		uid := sub[1]
		if name, ok := refs[uid]; ok && name != "" {
			return "@" + name
		}
		return "@" + uid
	})
	text = channelRefRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := channelRefRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		// Inline pipe label wins — Slack already resolved the name for us.
		if len(sub) >= 3 && sub[2] != "" {
			return "#" + sub[2]
		}
		cid := sub[1]
		if name, ok := refs[cid]; ok && name != "" {
			return "#" + name
		}
		// Last resort: leave the ID visible so a downstream caller (or
		// the LLM) can still correlate it instead of dropping the ref.
		return "#" + cid
	})
	text = linkRefRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := linkRefRe.FindStringSubmatch(m)
		return linkText(sub[1], sub[2])
	})
	text = bareLinkRe.ReplaceAllString(text, "")
	return text
}

// linkText renders one <url|label>. A label that is only the URL's own
// display — what Slack writes when a link is pasted: the scheme dropped
// and, once the URL is long, its middle elided with "…" — stands for the
// URL and is replaced by it; otherwise a long document link reached the
// reader with its id cut out and could not be opened. A label that is
// real text is kept as written. Pure.
func linkText(url, label string) string {
	bare := strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://")
	shown := strings.TrimSpace(label)
	shown = strings.TrimPrefix(strings.TrimPrefix(shown, "https://"), "http://")
	if shown == bare {
		return bare
	}
	if i := strings.Index(shown, "…"); i > 0 {
		head, tail := shown[:i], shown[i+len("…"):]
		if strings.HasPrefix(bare, head) && strings.HasSuffix(bare, tail) && len(bare) > len(head)+len(tail) {
			return bare
		}
	}
	return label
}

// CollectMentionedUserIDs returns the unique set of <@USERID> tokens
// referenced inside the bodies of the given messages — useful for
// pre-resolving names before calling RenderText.
func CollectMentionedUserIDs(messages []goslack.Message) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, m := range messages {
		for _, match := range mentionRefRe.FindAllStringSubmatch(m.Text, -1) {
			if len(match) < 2 {
				continue
			}
			id := match[1]
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

// CollectMentionedChannelIDs returns the unique set of <#CHANNELID>
// references found in message bodies — mirrors CollectMentionedUserIDs
// and is meant to feed Channels.NamesForIDs so RenderText can resolve
// `<#CID>` to `#channel-name`.
//
// Inline-label refs (`<#CID|name>`) are still collected, even though
// RenderText doesn't need the lookup for them — callers may want to
// pre-warm the channel cache for downstream tools.
func CollectMentionedChannelIDs(messages []goslack.Message) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, m := range messages {
		for _, match := range channelRefRe.FindAllStringSubmatch(m.Text, -1) {
			if len(match) < 2 {
				continue
			}
			id := match[1]
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

// MessageLineLimit caps a single message body before truncation.
const MessageLineLimit = 280

// LogPattern is a deduped group of similar messages from one
// severity band. Sample is the most-recent representative of the
// group; Count is the total membership including Sample. Signature
// is the canonical form used for grouping (kept on the struct mostly
// so tests can assert on it).
type LogPattern struct {
	Sample    goslack.Message
	Count     int
	Signature string
}

// Body limits for the one-line renderers, in RUNES rather than bytes.
// A byte cap splits a multi-byte character when the cut lands mid-rune,
// and the reader sees U+FFFD instead of the text — which for non-Latin
// channels is most messages that reach the cap.
const (
	decisionBodyLimit = 160
	searchBodyLimit   = 200
)

// LogBand is one severity slice rendered by LogChannelDigest. Two
// modes:
//
//   - Patterns is preferred — populated by callers that pre-deduped
//     the band. Each pattern renders one line with a "(×N similar)"
//     suffix when Count > 1.
//   - Samples is the legacy field used by callers that haven't
//     deduped. Renders one line per message. Used when Patterns is
//     empty.
//
// Total is the full membership of the band, used for the histogram
// header and overflow ("+N other") lines.
type LogBand struct {
	Label    string
	Total    int
	Samples  []goslack.Message
	Patterns []LogPattern
}

// LogChannelDigest renders a bot-driven log / alert channel as a
// severity histogram followed by per-band sample listings, in
// dominance order (caller-chosen). Empty bands are omitted from
// both the histogram and the body.
//
// channelLabel is used as the heading verbatim — caller is
// responsible for any "#"/"@" prefix. Total is the full unread
// count (so the header reflects the entire channel even when most
// messages are histogram-only). Pass an empty users map if user
// resolution failed — the underlying MessageLine renderer falls
// back to user IDs.
func LogChannelDigest(channelLabel string, total int, bands []LogBand, users map[string]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s [LOG MODE — %d msgs]\n", channelLabel, total)

	var hist []string
	for _, band := range bands {
		if band.Total == 0 {
			continue
		}
		hist = append(hist, fmt.Sprintf("%s=%d", band.Label, band.Total))
	}
	if len(hist) == 0 {
		b.WriteString("severity: (no classified messages)\n")
	} else {
		fmt.Fprintf(&b, "severity: %s\n", strings.Join(hist, " "))
	}

	for _, band := range bands {
		switch {
		case len(band.Patterns) > 0:
			// Filter into a fresh slice, not `band.Patterns[:0]`: that
			// idiom shares the caller's backing array, so rendering —
			// a read — would overwrite the bands it was handed.
			nonEmpty := make([]LogPattern, 0, len(band.Patterns))
			for _, p := range band.Patterns {
				if HasContent(p.Sample) {
					nonEmpty = append(nonEmpty, p)
				}
			}
			if len(nonEmpty) == 0 {
				continue
			}
			fmt.Fprintf(&b, "\nrecent %s:\n", band.Label)
			rendered := 0
			for _, p := range nonEmpty {
				b.WriteString("  ")
				b.WriteString(MessageLine(p.Sample, users[p.Sample.User], users))
				if p.Count > 1 {
					fmt.Fprintf(&b, " (×%d similar)", p.Count)
				}
				b.WriteByte('\n')
				rendered += p.Count
			}
			if hidden := band.Total - rendered; hidden > 0 {
				fmt.Fprintf(&b, "  ... +%d other\n", hidden)
			}

		case len(band.Samples) > 0:
			fmt.Fprintf(&b, "\nrecent %s:\n", band.Label)
			for _, m := range band.Samples {
				b.WriteString("  ")
				b.WriteString(MessageLine(m, users[m.User], users))
				b.WriteByte('\n')
			}
			if hidden := band.Total - len(band.Samples); hidden > 0 {
				fmt.Fprintf(&b, "  ... +%d more\n", hidden)
			}
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// ThreadPreviewReplies is the max replies we inline in a digest.
const ThreadPreviewReplies = 3

// MentionMarker prefixes messages that mention the authenticated user
// in a channel digest. Chosen to be conspicuous to LLMs without
// disturbing humans skim-reading the output.
const MentionMarker = "🏷️ "

// ReplyIndent prefixes inlined thread replies under their parent.
const ReplyIndent = "    ↳ "

// digestOpts holds optional behaviour for ChannelDigest, populated via
// DigestOption functions so existing callers stay source-compatible.
type digestOpts struct {
	selfID           string
	replies          map[string][]goslack.Message
	threadPreviewCap int  // 0 means use ThreadPreviewReplies default
	omitEmpty        bool // return "" instead of a "(no activity)" line
	aggregateHuddles bool // collapse content-less huddle pings into a count
	fullText         bool // render bodies without the MessageLineLimit truncation
	msgLimit         int  // per-call body truncation cap; 0 = MessageLineLimit default
	showTS           bool // append the message ts so each line is addressable
	followUps        map[string]string
	truncationHint   string
	ownThreads       map[string]bool // thread roots the operator takes part in
	addressedLimit   int             // body cap for replies addressed to the operator; 0 = msgLimit
}

// WithAddressedReplies renders replies addressed to the operator at a
// fuller body cap: a reply in a thread the operator started or posted in
// (ownThreads, or any message of theirs in the rendered thread), and a
// reply that @-mentions them. Those are the replies the sweep surfaces so
// the operator can act on them, and the 280-char preview cut them to
// "(+N chars)" — which forced a second read of the same thread (ADR 130).
// Other replies keep the compact cap.
func WithAddressedReplies(ownThreads map[string]bool, limit int) DigestOption {
	return func(o *digestOpts) {
		o.ownThreads = ownThreads
		o.addressedLimit = limit
	}
}

// WithTruncationHint names, on the line that reports messages cut by the
// per-channel cap, how to read them. Cut messages are the oldest, so the
// line says so: in a conversation they are its beginning (ADR 128).
func WithTruncationHint(hint string) DigestOption {
	return func(o *digestOpts) { o.truncationHint = hint }
}

// WithFollowUps marks top-level messages the operator posted after in the
// same channel: followUps maps a message ts to the operator's later post
// ts, and each such message gets a "you posted here after it" line under
// it. A channel post may or may not answer the message, so this informs
// the reader rather than hiding anything (ADR 127).
func WithFollowUps(followUps map[string]string) DigestOption {
	return func(o *digestOpts) { o.followUps = followUps }
}

// TruncationLine reports the older messages a cap left out. Pure.
func TruncationLine(hidden int, hint string) string {
	line := fmt.Sprintf("... +%d older messages not shown", hidden)
	if hint != "" {
		line += " — " + hint
	}
	return line
}

// FollowUpLine is the annotation WithFollowUps adds. Pure.
func FollowUpLine(ownTS string) string {
	label := ""
	if t := ParseTS(ownTS); !t.IsZero() {
		label = " (" + ClockLabel(t) + ")"
	}
	return ReplyIndent + "you posted in this channel after it" + label + " — check whether that answered it"
}

// WithMessageTimestamps appends " ts=<ts>" to every top-level digest
// line. A digest line otherwise carries no key at all: the reader can
// see a message but cannot cite it, fetch it, or link to it without
// searching the text back out of the workspace — and a body that is
// truncated or duplicated elsewhere may not be findable that way. The
// ts plus the channel is exactly what get_message takes, so this turns
// every rendered line into something addressable. Off by default: the
// suffix costs ~18 chars per line, which matters in a wide sweep and
// not at all in a single-channel read.
func WithMessageTimestamps() DigestOption {
	return func(o *digestOpts) { o.showTS = true }
}

// WithMessageLimit overrides the per-message body truncation length for
// this render (0 = the MessageLineLimit default). Lets a caller render
// high-signal, low-volume channels (DMs) more fully without going
// unbounded (which risks a single wall-of-text blowing the budget and
// being dropped entirely). Ignored when WithFullText is also set.
func WithMessageLimit(n int) DigestOption {
	return func(o *digestOpts) { o.msgLimit = n }
}

// DigestOption configures ChannelDigest output.
type DigestOption func(*digestOpts)

// WithMentionHighlight prepends MentionMarker to messages whose body
// contains "<@selfID>". Pass an empty string to disable.
func WithMentionHighlight(selfID string) DigestOption {
	return func(o *digestOpts) { o.selfID = selfID }
}

// WithThreadReplies attaches reply chains to the digest, keyed by
// thread_ts of the parent message. Replies are rendered indented
// beneath their parent. Up to ThreadPreviewReplies are shown per
// thread by default (see WithThreadPreviewReplies to override); the
// rest collapse to "+N more replies".
func WithThreadReplies(replies map[string][]goslack.Message) DigestOption {
	return func(o *digestOpts) { o.replies = replies }
}

// WithThreadPreviewReplies overrides the per-thread inline-reply cap
// for this call. Pass <= 0 to fall back to the ThreadPreviewReplies
// default.
func WithThreadPreviewReplies(n int) DigestOption {
	return func(o *digestOpts) { o.threadPreviewCap = n }
}

// WithOmitEmpty makes ChannelDigest return "" instead of a
// "## label\n(no activity)" block when a channel has no displayable
// top-level messages. Callers that aggregate many channels (the
// unread sweep) pass this so a content-less channel — e.g. a DM
// pulled in by dm_window_hours with only stale thread replies — is
// dropped rather than rendered as an empty stub. Single-channel
// callers (get_channel_digest) omit it, keeping "(no activity)" as a
// useful "you asked, there's nothing here" answer. See ADR 021.
func WithOmitEmpty() DigestOption {
	return func(o *digestOpts) { o.omitEmpty = true }
}

// WithHuddleAggregation collapses content-less huddle pings (a huddle
// with no thread replies) into a single "· N huddles" line instead of
// rendering each as its own "[huddle]" message. Busy channels (standups,
// ad-hoc calls) otherwise produce a wall of huddle lines that inflate the
// digest. Huddles that carry a reply chain are kept (the reply is the
// signal). Callers pass this for channels and omit it for DMs, where the
// huddle itself is the point. See ADR 026.
func WithHuddleAggregation() DigestOption {
	return func(o *digestOpts) { o.aggregateHuddles = true }
}

// WithFullText renders message (and reply) bodies without the
// MessageLineLimit truncation — for callers that need the complete text,
// e.g. ingesting a thread/channel into a knowledge base. See ADR 030.
func WithFullText() DigestOption {
	return func(o *digestOpts) { o.fullText = true }
}

// huddleNote renders the aggregated-huddle summary fragment.
func huddleNote(n int) string {
	if n == 1 {
		return "· 1 huddle"
	}
	return fmt.Sprintf("· %d huddles", n)
}

// MentionsUser reports whether msg.Text contains a Slack-style
// "<@userID>" mention of userID. Returns false for empty userID.
func MentionsUser(msg goslack.Message, userID string) bool {
	if userID == "" {
		return false
	}
	return strings.Contains(msg.Text, "<@"+userID+">")
}

// HasContent reports whether a message carries any signal worth
// rendering — non-empty body, any reaction, any thread reply, file
// attachment, Block Kit content, or legacy rich attachment. Used to
// filter out empty Slackbot / webhook pings.
//
// Block Kit and Attachments matter here because some Slack clients
// (mobile, integrations) post structured content with an empty Text
// field — dropping those would silently hide a real message.
func HasContent(msg goslack.Message) bool {
	// Huddles carry no text and sometimes no blocks — keep them anyway,
	// otherwise a call silently vanishes from the digest.
	if IsHuddle(msg) {
		return true
	}
	if collapseWhitespace(msg.Text) != "" {
		return true
	}
	if len(msg.Reactions) > 0 {
		return true
	}
	if msg.ReplyCount > 0 {
		return true
	}
	if len(msg.Files) > 0 {
		return true
	}
	if len(msg.Attachments) > 0 {
		return true
	}
	if len(msg.Blocks.BlockSet) > 0 {
		return true
	}
	return false
}

// HiddenPayloadLimit caps the text lifted out of a non-text payload so
// one verbose bot attachment cannot dominate a digest line. It bounds
// digest rendering only — get_message asks for the payload untruncated,
// because it is the drill-in a truncated preview points at.
const HiddenPayloadLimit = 220

// truncateRunes cuts body to at most limit runes, returning the cut
// text and how many runes were dropped. limit <= 0 means no limit.
//
// Slicing a Go string by byte index splits a multi-byte rune, so any
// non-ASCII body — Cyrillic, emoji — truncated by byte index ends in a
// broken character the reader sees as a replacement glyph. Counting in
// runes also makes the "(+N chars)" suffix honest: measured in bytes it
// roughly doubles for Cyrillic, so a line reported "+4086 chars" was
// really about half that.
func truncateRunes(body string, limit int) (string, int) {
	if limit <= 0 {
		return body, 0
	}
	r := []rune(body)
	if len(r) <= limit {
		return body, 0
	}
	return string(r[:limit]), len(r) - limit
}

// blocksText extracts the human-readable strings from a Block Kit
// block set, in document order. Only the blocks bots actually use for
// prose are walked — section, header, context; layout-only blocks
// (divider, image, actions) carry no text worth surfacing. Unknown
// block types are skipped rather than guessed at. Pure.
func blocksText(bs goslack.Blocks) []string {
	var out []string
	for _, blk := range bs.BlockSet {
		switch v := blk.(type) {
		case *goslack.SectionBlock:
			if v.Text != nil {
				out = append(out, v.Text.Text)
			}
			for _, f := range v.Fields {
				if f != nil {
					out = append(out, f.Text)
				}
			}
		case *goslack.HeaderBlock:
			if v.Text != nil {
				out = append(out, v.Text.Text)
			}
		case *goslack.ContextBlock:
			if v.ContextElements.Elements == nil {
				continue
			}
			for _, el := range v.ContextElements.Elements {
				if t, ok := el.(*goslack.TextBlockObject); ok {
					out = append(out, t.Text)
				}
			}
		case *goslack.RichTextBlock:
			// Slackbot reminders, workflow posts and most app messages
			// carry their whole body here. Unhandled, they rendered as
			// "[blocks: 1]" — the line said a message existed and nothing
			// about what it said.
			for _, el := range v.Elements {
				if s := richTextElementText(el); s != "" {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// richTextElementText flattens one rich_text element (section, list,
// quote, preformatted) to plain text. Mentions are emitted in Slack's
// own markup (<@U…>, <#C…>) so the caller's user/channel resolution
// renders them like any other message body. Pure.
func richTextElementText(el goslack.RichTextElement) string {
	switch v := el.(type) {
	case *goslack.RichTextSection:
		return richTextSectionText(v.Elements)
	case *goslack.RichTextQuote:
		return richTextSectionText(v.Elements)
	case *goslack.RichTextPreformatted:
		return richTextSectionText(v.Elements)
	case *goslack.RichTextList:
		var items []string
		for _, item := range v.Elements {
			if s := richTextElementText(item); s != "" {
				items = append(items, "• "+s)
			}
		}
		return strings.Join(items, " ")
	}
	return ""
}

// richTextSectionText joins the inline elements of one rich_text
// section. Pure.
func richTextSectionText(els []goslack.RichTextSectionElement) string {
	var b strings.Builder
	for _, e := range els {
		switch v := e.(type) {
		case *goslack.RichTextSectionTextElement:
			b.WriteString(v.Text)
		case *goslack.RichTextSectionLinkElement:
			if v.Text != "" {
				b.WriteString(v.Text)
			} else {
				b.WriteString(v.URL)
			}
		case *goslack.RichTextSectionUserElement:
			b.WriteString("<@" + v.UserID + ">")
		case *goslack.RichTextSectionChannelElement:
			b.WriteString("<#" + v.ChannelID + ">")
		case *goslack.RichTextSectionUserGroupElement:
			b.WriteString("<!subteam^" + v.UsergroupID + ">")
		case *goslack.RichTextSectionBroadcastElement:
			b.WriteString("@" + v.Range)
		case *goslack.RichTextSectionEmojiElement:
			b.WriteString(":" + v.Name + ":")
		case *goslack.RichTextSectionDateElement:
			if v.Fallback != nil && *v.Fallback != "" {
				b.WriteString(*v.Fallback)
			} else {
				b.WriteString(time.Unix(int64(v.Timestamp), 0).Format("2006-01-02 15:04"))
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// attachmentText returns the readable prose carried by one legacy
// attachment, richest field first. Fallback is consulted only when the
// structured fields yield nothing: it is Slack's own plain-text
// rendering, set by well-behaved bots precisely so a client that cannot
// draw the rich form still shows something true — but it duplicates the
// title when both are present, so it is a last resort, not a first
// choice. Pure.
func attachmentText(a goslack.Attachment) []string {
	var out []string
	out = append(out, a.Pretext, a.Title, a.Text)
	for _, f := range a.Fields {
		out = append(out, strings.TrimSpace(f.Title+" "+f.Value))
	}
	out = append(out, blocksText(a.Blocks)...)
	if !anyNonEmpty(out) {
		return []string{a.Fallback}
	}
	return out
}

// IsForwardedAttachment reports whether a carries a Slack message shared
// into this one — a forward, or the unfurl of a pasted message link —
// rather than a bot card or a URL preview. Slack points those at the
// original with a from_url permalink under /archives/ and stamps the
// original's ts; a bot card may set ts or author_name, but not a
// permalink. Slack also flags a shared message is_share (or
// is_msg_unfurl) – the only mark a share from a conversation the reader
// cannot open may carry, since it can come without a permalink (ADR 162).
// Pure.
func IsForwardedAttachment(a goslack.Attachment) bool {
	if a.IsShare || a.IsMsgUnfurl {
		return true
	}
	return strings.TrimSpace(a.Ts.String()) != "" && strings.Contains(a.FromURL, "/archives/")
}

// forwardLabel names the author of a forwarded message: the id resolved
// through users first, then the name Slack copied into the attachment.
func forwardLabel(a goslack.Attachment, users map[string]string) string {
	name := users[a.AuthorID]
	if name == "" {
		name = a.AuthorName
	}
	if name == "" {
		name = a.AuthorSubname
	}
	if name == "" {
		return "↪ forwarded: "
	}
	return "↪ " + name + ": "
}

// forwardedText is the forwarded message's own text, its mentions and
// links resolved. Slack also puts it in fallback, prefixed with a date
// and the author, so fallback is used only when the text is empty.
func forwardedText(a goslack.Attachment, users map[string]string) string {
	if strings.TrimSpace(a.Text) != "" {
		return RenderText(a.Text, users)
	}
	return a.Fallback
}

// renderForwards renders the forwarded messages a message carries next
// to its own text, each labelled with its author, or "" when it carries
// none. limit caps each forwarded text in runes; limit <= 0 renders it
// whole.
func renderForwards(msg goslack.Message, users map[string]string, limit int) string {
	return renderForwardAttachments(msg.Attachments, users, limit)
}

// renderForwardAttachments is renderForwards over a bare attachment list,
// shared with search hits, whose type carries the same attachments.
func renderForwardAttachments(atts []goslack.Attachment, users map[string]string, limit int) string {
	var parts []string
	for _, a := range atts {
		if !IsForwardedAttachment(a) {
			continue
		}
		text := collapseWhitespace(forwardedText(a, users))
		if text == "" {
			continue
		}
		if cut, over := truncateRunes(text, limit); over > 0 {
			text = cut + fmt.Sprintf(" (+%d chars)", over)
		}
		parts = append(parts, forwardLabel(a, users)+text)
	}
	return strings.Join(parts, " · ")
}

// dedupKey is the form two payload strings are compared in: Slack
// renders the same text with and without skin-tone modifiers in
// different fields of one message, so ":ok_hand::skin-tone-2:" and
// ":ok_hand:" must count as one. Pure.
func dedupKey(s string) string {
	return skinTone.ReplaceAllString(s, "")
}

var skinTone = regexp.MustCompile(`:skin-tone-[2-6]:`)

// anyNonEmpty reports whether any string has non-space content. Pure.
func anyNonEmpty(ss []string) bool {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return true
		}
	}
	return false
}

// HiddenPayload exposes the attachment/block prose of a message to
// callers outside the digest. A message whose `text` is empty is not an
// empty message: bot feeds and forwarded messages carry everything in
// attachments, and a renderer that reports only `chars: 0` tells the
// reader the opposite of the truth. Returns "" when there is genuinely
// nothing but text.
// It renders the payload in full: get_message promises "full text, no
// truncation" and is documented as the drill-in for any "(+N chars)"
// preview, so truncating here made the one tool that exists to reveal
// a clipped body clip it again — and for a message whose text field is
// empty, the payload is the entire message.
func HiddenPayload(msg goslack.Message) string {
	return renderHiddenPayloadMarker(msg, nil, 0)
}

// ForwardedOrigin returns the timestamp of the message this one shares,
// and "" when it shares nothing.
//
// Slack renders a forward as an attachment carrying the original's ts,
// author and fallback text — but slack-go's Attachment has no Files
// field at all, so a file that came in through a forward is not
// reachable from the forwarding message by any amount of digging. That
// is worth detecting precisely: the honest answer is "the file lives on
// the original, here is its timestamp", not "there is no attachment",
// which is what a file-list-only search reports and which reads as
// "nothing was ever attached".
func ForwardedOrigin(msg goslack.Message) string {
	if len(msg.Files) > 0 {
		return ""
	}
	for _, a := range msg.Attachments {
		if ts := strings.TrimSpace(a.Ts.String()); ts != "" {
			return ts
		}
	}
	return ""
}

// renderHiddenPayloadMarker describes the non-text payload (legacy
// Attachments or Block Kit Blocks) of a message whose body and file
// list are both empty. Callers gate on that emptiness — otherwise this
// would add noise to every URL-preview message.
//
// Bot-driven channels (alert feeds, scanner reports, billing notices)
// post exclusively this way: the text field is empty and everything
// the human reads lives in an attachment. Rendering only a count made
// those channels unreadable through this server — the reader saw
// "[attached: 1]" and had to open Slack. So the text is lifted out
// when there is text, and the count remains only as the honest answer
// when there genuinely isn't one. See ADR 092.
// limit caps the lifted text in runes; limit <= 0 renders it whole.
// users resolves a forward's author id to a name; it may be nil.
func renderHiddenPayloadMarker(msg goslack.Message, users map[string]string, limit int) string {
	// A huddle (audio room) arrives as a block-kit message with empty
	// text — without this it would render as a meaningless "[blocks: 1]"
	// and a real call would be invisible in the digest. slack-go's typed
	// Message drops the `room` object, so duration/participants aren't
	// recoverable here; we surface the event itself. See ADR 025.
	if IsHuddle(msg) {
		return "[huddle]"
	}

	var parts []string
	seen := map[string]struct{}{}
	add := func(label, raw string) {
		s := collapseWhitespace(raw)
		if s == "" {
			return
		}
		key := dedupKey(s)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		parts = append(parts, label+s)
	}
	for _, a := range msg.Attachments {
		if IsForwardedAttachment(a) {
			// A forward is someone else's words: without the author the
			// line reads as the forwarder saying them (ADR 132).
			add(forwardLabel(a, users), forwardedText(a, users))
			continue
		}
		for _, s := range attachmentText(a) {
			add("", s)
		}
	}
	for _, s := range blocksText(msg.Blocks) {
		add("", s)
	}

	if len(parts) > 0 {
		body := strings.Join(parts, " · ")
		if cut, over := truncateRunes(body, limit); over > 0 {
			body = cut + fmt.Sprintf(" (+%d chars)", over)
		}
		return body
	}

	// No prose anywhere: keep the count so the line is never silently
	// empty and the reader knows to follow the permalink.
	var counts []string
	if n := len(msg.Attachments); n > 0 {
		counts = append(counts, fmt.Sprintf("[attached: %d]", n))
	}
	if n := len(msg.Blocks.BlockSet); n > 0 {
		counts = append(counts, fmt.Sprintf("[blocks: %d]", n))
	}
	return strings.Join(counts, " ")
}

// HuddleSubtype is the message subtype Slack assigns to huddle (audio
// room) events. slack-go has no constant for it.
const HuddleSubtype = "huddle_thread"

// IsHuddle reports whether msg is a Slack huddle event. These arrive as
// block-kit messages with empty text; detecting the subtype lets the
// renderer surface "[huddle]" instead of an opaque "[blocks: 1]".
func IsHuddle(msg goslack.Message) bool {
	return msg.SubType == HuddleSubtype
}

// TimeZoneNote names the zone every rendered clock time is in.
//
// Slack timestamps are epoch seconds; this server renders them in the
// host's local zone. That is the right default — the operator reads
// them against their own clock — but the zone is invisible in a bare
// "15:04", and a reader correlating those against UTC log lines or a
// provider's CET timestamps has no way to know the offset. Naming it
// once per report costs a few tokens and removes a whole class of
// silent off-by-hours. See ADR 095.
func TimeZoneNote() string {
	name, offset := time.Now().Zone()
	sign := "+"
	if offset < 0 {
		sign, offset = "-", -offset
	}
	return fmt.Sprintf("times: %s (UTC%s%02d:%02d)", name, sign, offset/3600, (offset%3600)/60)
}

// clock12 prints times as "3:04 PM" (SLACK_CLOCK=12h or a 12-hour
// SLACK_LOCALE); set once at startup by SetClock12. ADR 154.
var clock12 bool

// SetClock12 chooses the 12-hour clock for every rendered time.
func SetClock12(on bool) { clock12 = on }

// monthFirst prints digest days as "11/26" instead of "26.11"
// (SLACK_DATE_ORDER=mdy or a month-first SLACK_LOCALE for the primary
// workspace). get_my_actions applies each workspace's own order.
var monthFirst bool

// SetMonthFirst chooses the month-first day for digest timestamps.
func SetMonthFirst(on bool) { monthFirst = on }

// Day renders a calendar day in the configured order: "26.11" or "11/26".
func Day(t time.Time) string {
	if monthFirst {
		return t.Format("01/02")
	}
	return t.Format("02.01")
}

// Clock renders a time of day in the configured clock: "15:04" or "3:04 PM".
func Clock(t time.Time) string {
	if clock12 {
		return t.Format("3:04 PM")
	}
	return t.Format("15:04")
}

// clockNow is the reference "now" for ClockLabel; a var so tests pin it.
var clockNow = time.Now

// ClockLabel renders a message time for a digest line: "15:04" for
// today, "02.01 15:04" for any other day. A multi-day window rendered
// bare clock times, so a message from last week and one from this
// morning looked alike and a stale item read as fresh. Today keeps the
// short form, so the common same-day sweep costs nothing extra. Pure
// apart from the clock.
func ClockLabel(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	now := clockNow()
	ty, tm, td := t.Date()
	ny, nm, nd := now.In(t.Location()).Date()
	if ty == ny && tm == nm && td == nd {
		return Clock(t)
	}
	return Day(t) + " " + Clock(t)
}

// ParseTS converts a Slack "1234567890.123456" timestamp to time.Time.
func ParseTS(ts string) time.Time {
	if ts == "" {
		return time.Time{}
	}
	// Strip sub-second precision; Slack formats as "<sec>.<usec>".
	parts := strings.SplitN(ts, ".", 2)
	sec, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(sec, 0)
}

// MessageLine renders one message as a single compact line:
//
//	[HH:MM alex] message body (+127 chars) :thumbsup:(3) (5 replies)
//
// allUsers is optional; when present, <@USERID> mentions and Slack
// link markup inside the body are resolved to readable form.
func MessageLine(msg goslack.Message, userName string, allUsers ...map[string]string) string {
	return messageLineImpl(msg, userName, firstUsers(allUsers), false, 0)
}

// MessageLineFull is MessageLine without the MessageLineLimit body
// truncation — for callers that need the complete text (get_thread /
// get_channel_digest with full_text). See ADR 030.
func MessageLineFull(msg goslack.Message, userName string, allUsers ...map[string]string) string {
	return messageLineImpl(msg, userName, firstUsers(allUsers), true, 0)
}

func firstUsers(allUsers []map[string]string) map[string]string {
	if len(allUsers) > 0 {
		return allUsers[0]
	}
	return nil
}

func messageLineImpl(msg goslack.Message, userName string, users map[string]string, fullText bool, limit int) string {
	var b strings.Builder
	b.Grow(64 + len(msg.Text))

	t := ParseTS(msg.Timestamp)
	b.WriteByte('[')
	if !t.IsZero() {
		b.WriteString(ClockLabel(t))
		b.WriteByte(' ')
	}
	b.WriteString(displayName(userName, msg.User))
	b.WriteString("] ")

	body := collapseWhitespace(RenderText(msg.Text, users))
	effLimit := MessageLineLimit
	if limit > 0 {
		effLimit = limit
	}
	if cut, over := truncateRunes(body, effLimit); !fullText && over > 0 {
		b.WriteString(cut)
		fmt.Fprintf(&b, " (+%d chars)", over)
	} else {
		b.WriteString(body)
	}

	if files := renderFiles(msg.Files); files != "" {
		b.WriteByte(' ')
		b.WriteString(files)
	} else if body == "" {
		// Body has no text AND no file uploads — flag any remaining
		// non-text payload (Block Kit, legacy Attachments) so the
		// line isn't silently empty. URL-preview messages with text
		// stay clean because this branch only fires when body == "".
		if marker := renderHiddenPayloadMarker(msg, users, HiddenPayloadLimit); marker != "" {
			b.WriteString(marker)
		}
	} else if fwd := renderForwards(msg, users, HiddenPayloadLimit); fwd != "" {
		// A forward with a comment: the comment is the body, and the
		// forwarded message used to be dropped from the line entirely.
		b.WriteByte(' ')
		b.WriteString(fwd)
	}
	if rs := renderReactions(msg.Reactions); rs != "" {
		b.WriteByte(' ')
		b.WriteString(rs)
	}
	if msg.ReplyCount > 0 {
		fmt.Fprintf(&b, " (%d replies)", msg.ReplyCount)
	}
	return b.String()
}

// renderFiles emits compact attachment markers for any files
// attached to the message. Image files use 🖼, everything else uses
// 📎. Includes filename and (for images) original dimensions when
// available.
func renderFiles(files []goslack.File) string {
	if len(files) == 0 {
		return ""
	}
	var parts []string
	for _, f := range files {
		marker := "📎"
		if strings.HasPrefix(f.Mimetype, "image/") {
			marker = "🖼"
		}
		name := f.Name
		if name == "" {
			name = f.Title
		}
		if name == "" {
			name = "file"
		}
		piece := marker + " " + name
		if f.OriginalW > 0 && f.OriginalH > 0 {
			piece += fmt.Sprintf(" (%dx%d)", f.OriginalW, f.OriginalH)
		}
		parts = append(parts, "["+piece+"]")
	}
	return strings.Join(parts, " ")
}

// ChannelDigest renders all messages for a channel with a header.
//
// channelLabel is the heading verbatim — caller picks the prefix
// ("#general" for channels, "@alex" for DMs, "mpdm-..." for group
// DMs). Reserves maxShow messages for detailed rendering; extras
// collapse to "+N more". Optional behaviour (mention highlighting,
// thread replies) is configured via DigestOption.
func ChannelDigest(channelLabel string, messages []goslack.Message, users map[string]string, maxShow int, opts ...DigestOption) string {
	cfg := digestOpts{}
	for _, opt := range opts {
		opt(&cfg)
	}

	filtered := messages[:0]
	for _, m := range messages {
		if HasContent(m) {
			filtered = append(filtered, m)
		}
	}
	messages = filtered

	// Collapse content-less huddle pings into a count so a channel that
	// huddles heavily doesn't bury the digest. Huddles with a reply chain
	// stay in the message list (rendered normally) — the reply is content.
	var huddleCount int
	if cfg.aggregateHuddles {
		kept := messages[:0]
		for _, m := range messages {
			if IsHuddle(m) && m.ReplyCount == 0 && len(cfg.replies[m.Timestamp]) == 0 {
				huddleCount++
				continue
			}
			kept = append(kept, m)
		}
		messages = kept
	}

	if len(messages) == 0 && len(cfg.replies) == 0 {
		// A sweep drops a quiet channel; a direct call must not. An empty
		// string reaches the caller as a blank result, which is
		// indistinguishable from a failed call — the reader cannot tell
		// "nothing happened here" from "the tool broke".
		if cfg.omitEmpty {
			return ""
		}
		if huddleCount > 0 {
			return fmt.Sprintf("## %s\n%s", channelLabel, huddleNote(huddleCount))
		}
		return fmt.Sprintf("## %s\n(no activity)", channelLabel)
	}
	if len(messages) == 0 {
		// Replies with no top-level message: the thread parent is older
		// than this window, so nothing anchors them — but the replies
		// themselves are new and are usually where the substance is. An
		// escalation lands as a reply to a report filed hours earlier;
		// dropping the channel because its parent is stale hides exactly
		// the message that mattered, while the caller's own counters have
		// already counted it. Render them on their own.
		if n := countReplies(cfg.replies); n > 0 {
			return renderOrphanReplies(channelLabel, cfg, users, n)
		}
		if cfg.omitEmpty {
			return ""
		}
		return fmt.Sprintf("## %s\n(no activity)", channelLabel)
	}
	if maxShow <= 0 {
		maxShow = len(messages)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "## %s (%d msgs)\n", channelLabel, len(messages))

	show := messages
	var hidden int
	if len(show) > maxShow {
		hidden = len(show) - maxShow
		show = show[:maxShow]
	}
	cfg.replies = withoutShown(cfg.replies, show)
	for _, m := range show {
		if MentionsUser(m, cfg.selfID) {
			b.WriteString(MentionMarker)
		}
		b.WriteString(messageLineImpl(m, users[m.User], users, cfg.fullText, cfg.msgLimit))
		if m.SubType == "thread_broadcast" && m.ThreadTimestamp != "" {
			b.WriteString(" (reply in the thread from " + ClockLabel(ParseTS(m.ThreadTimestamp)) + ", also sent here)")
		}
		if cfg.showTS && strings.TrimSpace(m.Timestamp) != "" {
			b.WriteString(" ts=")
			b.WriteString(m.Timestamp)
		}
		b.WriteByte('\n')
		if own, ok := cfg.followUps[m.Timestamp]; ok {
			b.WriteString(FollowUpLine(own))
			b.WriteByte('\n')
		}

		if replies, ok := cfg.replies[m.Timestamp]; ok && len(replies) > 0 {
			writeReplies(&b, replies, users, cfg, cfg.threadOwned(m.Timestamp, m.User, replies))
		}
	}
	if hidden > 0 {
		b.WriteString(TruncationLine(hidden, cfg.truncationHint))
		b.WriteByte('\n')
	}
	// Replies whose parent is not in this window. The empty-window branch
	// above already renders them; here the window also has top-level
	// messages, and the replies used to be dropped — fetched, counted,
	// never shown. A reply to an older thread is often the message that
	// matters (an answer to a question filed yesterday), so it gets its
	// own block after the window. ADR 111.
	orphans := orphanReplies(messages, cfg.replies)
	if n := countReplies(orphans); n > 0 {
		noun := "replies"
		if n == 1 {
			noun = "reply"
		}
		fmt.Fprintf(&b, "+ %d %s in earlier threads:\n", n, noun)
		writeThreadsByParent(&b, orphans, cfg, users)
	}
	if huddleCount > 0 {
		b.WriteString(huddleNote(huddleCount))
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

// withoutShown drops the replies that are already listed as top-level
// messages. A thread reply also sent to the conversation comes back both
// ways and used to be printed twice (ADR 171). The input is not modified.
// Pure.
func withoutShown(replies map[string][]goslack.Message, show []goslack.Message) map[string][]goslack.Message {
	shown := map[string]bool{}
	for _, m := range show {
		if m.ThreadTimestamp != "" && m.ThreadTimestamp != m.Timestamp {
			shown[m.Timestamp] = true
		}
	}
	if len(shown) == 0 || len(replies) == 0 {
		return replies
	}
	out := make(map[string][]goslack.Message, len(replies))
	for root, rs := range replies {
		var kept []goslack.Message
		for _, r := range rs {
			if !shown[r.Timestamp] {
				kept = append(kept, r)
			}
		}
		if len(kept) > 0 {
			out[root] = kept
		}
	}
	return out
}

// orphanReplies returns the reply chains whose parent is not among
// messages — threads started before the window that moved inside it.
// Pure.
func orphanReplies(messages []goslack.Message, replies map[string][]goslack.Message) map[string][]goslack.Message {
	if len(replies) == 0 {
		return nil
	}
	inWindow := make(map[string]struct{}, len(messages))
	for _, m := range messages {
		inWindow[m.Timestamp] = struct{}{}
	}
	var out map[string][]goslack.Message
	for ts, rs := range replies {
		if _, ok := inWindow[ts]; ok || len(rs) == 0 {
			continue
		}
		if out == nil {
			out = map[string][]goslack.Message{}
		}
		out[ts] = rs
	}
	return out
}

// countReplies totals the replies across every thread. Pure.
func countReplies(replies map[string][]goslack.Message) int {
	n := 0
	for _, rs := range replies {
		n += len(rs)
	}
	return n
}

// ThreadRepliesBlock renders reply chains as the "+ N replies in earlier
// threads:" block, each thread labelled with its parent's time. It exists
// for the channel renderers that summarise top-level messages instead of
// listing them — log, git and low-signal channels — which used to drop
// every reply, including a human answer in a thread the operator was in
// (ADR 123). Empty when there are no replies. Pure.
func ThreadRepliesBlock(replies map[string][]goslack.Message, users map[string]string, opts ...DigestOption) string {
	n := countReplies(replies)
	if n == 0 {
		return ""
	}
	cfg := digestOpts{}
	for _, opt := range opts {
		opt(&cfg)
	}
	var b strings.Builder
	noun := "replies"
	if n == 1 {
		noun = "reply"
	}
	fmt.Fprintf(&b, "+ %d %s in earlier threads:\n", n, noun)
	writeThreadsByParent(&b, replies, cfg, users)
	return strings.TrimRight(b.String(), "\n")
}

// renderOrphanReplies renders reply chains whose parent falls outside
// the window. Threads are ordered by their parent timestamp so the
// output reads chronologically, and each is labelled with the parent's
// time — the one handle the reader has for finding the thread, since
// the parent message itself is not in this result. Pure.
func renderOrphanReplies(channelLabel string, cfg digestOpts, users map[string]string, total int) string {
	var b strings.Builder
	noun := "replies"
	if total == 1 {
		noun = "reply"
	}
	fmt.Fprintf(&b, "## %s (%d %s in earlier threads)\n", channelLabel, total, noun)
	writeThreadsByParent(&b, cfg.replies, cfg, users)
	return strings.TrimRight(b.String(), "\n")
}

// writeThreadsByParent writes reply chains in parent-timestamp order, each
// labelled with its parent's time — the one handle the reader has for
// finding a thread whose parent is not in the output.
func writeThreadsByParent(b *strings.Builder, threads map[string][]goslack.Message, cfg digestOpts, users map[string]string) {
	parents := make([]string, 0, len(threads))
	for ts := range threads {
		parents = append(parents, ts)
	}
	sort.Slice(parents, func(i, j int) bool { return parents[i] < parents[j] })
	for _, ts := range parents {
		replies := threads[ts]
		if len(replies) == 0 {
			continue
		}
		if when := ParseTS(ts); !when.IsZero() {
			fmt.Fprintf(b, "thread from %s:\n", ClockLabel(when))
		} else {
			b.WriteString("thread:\n")
		}
		writeReplies(b, replies, users, cfg, cfg.threadOwned(ts, "", replies))
	}
}

// threadOwned reports whether the operator takes part in a thread: the
// backstop marked it, they wrote the parent, or a reply in it is theirs.
func (o digestOpts) threadOwned(root, parentUser string, replies []goslack.Message) bool {
	if o.selfID == "" {
		return o.ownThreads[root]
	}
	if o.ownThreads[root] || parentUser == o.selfID {
		return true
	}
	for _, r := range replies {
		if r.User == o.selfID {
			return true
		}
	}
	return false
}

// writeReplies renders replies indented under the thread parent, up
// to a cap (cap <= 0 means use ThreadPreviewReplies default). Mentions
// are highlighted using selfID just like the parent message.
func writeReplies(b *strings.Builder, replies []goslack.Message, users map[string]string, cfg digestOpts, owned bool) {
	selfID, cap, fullText, limit := cfg.selfID, cfg.threadPreviewCap, cfg.fullText, cfg.msgLimit
	if cap <= 0 {
		cap = ThreadPreviewReplies
	}
	show := replies
	var hidden int
	if len(show) > cap {
		hidden = len(show) - cap
		show = show[:cap]
	}
	for _, r := range show {
		b.WriteString(ReplyIndent)
		if MentionsUser(r, selfID) {
			b.WriteString(MentionMarker)
		}
		replyLimit := limit
		if cfg.addressedLimit > 0 && (owned || MentionsUser(r, selfID)) {
			replyLimit = cfg.addressedLimit
		}
		b.WriteString(messageLineImpl(r, users[r.User], users, fullText, replyLimit))
		b.WriteByte('\n')
	}
	if hidden > 0 {
		fmt.Fprintf(b, "%s+%d more replies\n", ReplyIndent, hidden)
	}
}

// DecisionLine renders a single decision entry for a recap.
//
//   - #dev 2026-04-14 14:30 (alex) [approved] body preview
func DecisionLine(msg goslack.Message, channel, user, reason string) string {
	body := collapseWhitespace(msg.Text)
	if cut, dropped := truncateRunes(body, decisionBodyLimit); dropped > 0 {
		body = cut + "..."
	}
	t := ParseTS(msg.Timestamp)
	when := ""
	if !t.IsZero() {
		when = t.Format("2006-01-02 15:04")
	}
	return fmt.Sprintf("- #%s %s (%s) [%s] %s", channel, when, user, reason, body)
}

// SearchResult renders a single search hit as a compact line. Body
// is collapsed to single-space and truncated to 200 chars.
func SearchResult(m goslack.SearchMessage) string {
	return searchResultLine(m, false, nil)
}

// SearchResultExt renders a search hit with a permalink + thread_ts
// appended on a tab-indented continuation line. When fullText is true
// the body is not truncated. The continuation line lets the LLM chain
// to get_thread without re-searching. `names` resolves DM counterpart
// IDs to handles for the channel label; a nil map falls back to the
// bare ID.
func SearchResultExt(m goslack.SearchMessage, fullText bool, names map[string]string) string {
	line := searchResultLine(m, fullText, names)
	threadTS := ExtractThreadTS(m)
	if threadTS == "" || m.Permalink == "" {
		return line
	}
	return line + "\n\tthread_ts=" + threadTS + " " + m.Permalink
}

// ThreadContextLine renders one indented context line shown beneath
// a search hit (parent or surrounding reply). Kept in format/ so the
// look-and-feel matches sibling renderers (ChannelDigest, MessageLine).
//
// `marker` is the bullet glyph: "↑" for the parent, "↳" for a
// preceding reply, "↪" for a following one. Body is collapsed and
// truncated identically to SearchResult.
func ThreadContextLine(marker string, m goslack.Message, displayName string) string {
	body := collapseWhitespace(m.Text)
	if len(body) > 200 {
		body = body[:200] + "..."
	}
	name := displayName
	if name == "" {
		name = m.User
	}
	t := ParseTS(m.Timestamp)
	when := ""
	if !t.IsZero() {
		when = ClockLabel(t)
	}
	return "\t" + marker + " [" + when + " " + name + "] " + body
}

func searchResultLine(m goslack.SearchMessage, fullText bool, names map[string]string) string {
	body := collapseWhitespace(m.Text)
	// A forwarded message carries its text in an attachment; without it
	// the hit printed an empty body. Only an empty body is filled, so a
	// message that also unfurls a pasted link reads as before.
	if body == "" {
		body = renderForwardAttachments(m.Attachments, names, 0)
	}
	if !fullText {
		if cut, dropped := truncateRunes(body, searchBodyLimit); dropped > 0 {
			body = cut + "..."
		}
	}
	t := ParseTS(m.Timestamp)
	when := ""
	if !t.IsZero() {
		when = t.Format("2006-01-02 15:04")
	}
	author := m.Username
	if author == "" {
		// A DM message read from history has no username, only an ID.
		author = names[m.User]
	}
	if author == "" {
		author = m.User
	}
	return fmt.Sprintf("- %s %s (%s) %s", SearchChannelLabel(m.Channel, names), when, author, body)
}

// SearchResultNamed is SearchResult with user IDs resolved to names, for
// the author and for a DM's counterpart (ADR 161).
func SearchResultNamed(m goslack.SearchMessage, names map[string]string) string {
	return searchResultLine(m, false, names)
}

// SearchChannelLabel names the conversation a hit came from. Slack
// returns no channel name for a DM — it puts the counterpart's user ID
// in the name field — so labelling every hit "#<name>" printed a fake
// channel whose name was a raw user ID. DM ids start with "D", mpim
// with "G": those get an "@" and, when `names` can resolve the ID, the
// handle instead.
func SearchChannelLabel(ch goslack.CtxChannel, names map[string]string) string {
	name := strings.TrimSpace(ch.Name)
	if !strings.HasPrefix(ch.ID, "D") && !ch.IsMPIM {
		if name == "" {
			name = ch.ID
		}
		return "#" + name
	}
	if name == "" {
		name = ch.ID
	}
	if resolved := strings.TrimSpace(names[name]); resolved != "" {
		name = resolved
	}
	return "@" + name
}

// ExtractThreadTS pulls thread_ts from a Slack permalink, falling
// back to the message's own timestamp (which is correct for
// top-level messages: thread_ts == ts when the message is the parent).
//
// Callers can compare the result against m.Timestamp to decide
// whether the hit is a thread reply (differs) or a top-level message
// / thread parent (equals).
func ExtractThreadTS(m goslack.SearchMessage) string {
	if i := strings.Index(m.Permalink, "thread_ts="); i >= 0 {
		rest := m.Permalink[i+len("thread_ts="):]
		if amp := strings.IndexByte(rest, '&'); amp >= 0 {
			return rest[:amp]
		}
		return rest
	}
	return m.Timestamp
}

func displayName(name, fallback string) string {
	if name != "" {
		return name
	}
	if fallback != "" {
		return fallback
	}
	return "?"
}

func collapseWhitespace(s string) string {
	s = strings.TrimSpace(s)
	if !strings.ContainsAny(s, "\n\t  ") {
		return s
	}
	// Replace all whitespace runs with single spaces.
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range s {
		if r == '\n' || r == '\t' || r == '\r' {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if r == ' ' {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		prevSpace = false
		b.WriteRune(r)
	}
	return b.String()
}

func renderReactions(rs []goslack.ItemReaction) string {
	if len(rs) == 0 {
		return ""
	}
	var parts []string
	for _, r := range rs {
		parts = append(parts, fmt.Sprintf(":%s:(%d)", r.Name, r.Count))
	}
	return strings.Join(parts, " ")
}
