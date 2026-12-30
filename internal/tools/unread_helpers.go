// Package tools — unread helpers split out of unread.go to keep that
// file focused on MCP handler registration. These functions are all
// internal to the package and exercised via the handlers above.
package tools

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	goslack "github.com/slack-go/slack"
	"github.com/velesnitski/slk-mcp/internal/digest"
	"github.com/velesnitski/slk-mcp/internal/export"
	"github.com/velesnitski/slk-mcp/internal/format"
	"github.com/velesnitski/slk-mcp/internal/slack"
)

// parseAfterCursor splits get_unread_summary's `after` argument into
// per-workspace cursors. Two accepted shapes:
//
//	"1784012484.471999"                → plain: one ts applied to every
//	                                     workspace (the historical form)
//	"primary=1784012484.4;secondary=1784011290.7" → combined: exact per-workspace
//	                                     cursors, as emitted by the
//	                                     "cursor:" line of a multi-workspace
//	                                     pull
//
// Combined pairs are split on ';' (',' tolerated), keys matched
// case-insensitively; malformed pairs are skipped rather than failing the
// sweep. Returns (nil, plain) for the plain shape.
func parseAfterCursor(after string) (perWS map[string]string, plain string) {
	after = strings.TrimSpace(after)
	if after == "" {
		return nil, ""
	}
	if !strings.Contains(after, "=") {
		return nil, after
	}
	perWS = make(map[string]string)
	for _, part := range strings.FieldsFunc(after, func(r rune) bool { return r == ';' || r == ',' }) {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 || strings.TrimSpace(kv[0]) == "" || strings.TrimSpace(kv[1]) == "" {
			continue
		}
		perWS[strings.ToLower(strings.TrimSpace(kv[0]))] = strings.TrimSpace(kv[1])
	}
	return perWS, ""
}

// cursorForWorkspace resolves the effective `after` cursor for one
// workspace from a parsed parseAfterCursor result.
func cursorForWorkspace(perWS map[string]string, plain, wsName string) string {
	if perWS == nil {
		return plain
	}
	return perWS[strings.ToLower(wsName)]
}

// combinedCursor renders per-workspace cursors as the single
// "ws=ts;ws2=ts2" token parseAfterCursor round-trips, in the given
// workspace order (registry order → deterministic, primary first).
// Workspaces with no cursor are skipped; an empty result means no
// workspace produced one.
func combinedCursor(order []string, cursors map[string]string) string {
	parts := make([]string, 0, len(order))
	for _, name := range order {
		if ts := cursors[name]; ts != "" {
			parts = append(parts, name+"="+ts)
		}
	}
	return strings.Join(parts, ";")
}

// isAnsweredDM decides whether a DM conversation is "answered", given a
// window of the channel's newest messages (newest first, fetched
// independently of last_read — Slack updates that lazily, and the
// search-based backstops re-inject counterpart messages even for
// fully-read DMs). Answered means: the operator has spoken in the
// window, and everything the counterpart said AFTER the operator's last
// message is a closing acknowledgement ("Спасибо! Прилетел") — i.e. the
// conversation is over, whether or not the operator literally holds the
// last word. Pure; empty window or selfID → not answered.
func isAnsweredDM(cu *slack.ChannelUnread, window []goslack.Message, selfID string) bool {
	if cu == nil || len(window) == 0 || selfID == "" {
		return false
	}
	if !slack.IsDirectMessage(cu.Channel) {
		return false
	}
	// Threads are SEPARATE conversation lanes. conversations.history —
	// the window — returns only top-level messages, so a DM where the
	// counterpart's live question sits in a thread reply would look
	// "answered" merely because the operator posted a newer top-level
	// message about something else. Check every thread first: a thread
	// whose newest message is live counterpart content keeps the DM
	// visible, regardless of wall-clock order.
	for _, reps := range cu.Replies {
		if threadEndsWithLiveCounterpart(reps, selfID) {
			return false
		}
	}
	// window is newest-first: walk from the top; every counterpart
	// message seen before reaching an operator message must be a
	// closing ack.
	for _, m := range window {
		if m.User == selfID {
			return true // operator's reply reached — tail above was all acks
		}
		if !isClosingAckText(m.Text) {
			return false // live counterpart content newer than any reply
		}
	}
	return false // operator absent from the window entirely
}

// threadEndsWithLiveCounterpart reports whether a thread's newest
// message is substantive content from someone other than the operator —
// i.e. a question still waiting on them in that lane. Replies arrive
// oldest-first (conversations.replies order), so the tail is newest.
// Trailing closing acks are skipped: a thread ending in "Спасибо!" is
// closed, not pending.
func threadEndsWithLiveCounterpart(replies []goslack.Message, selfID string) bool {
	if selfID == "" {
		return false
	}
	for i := len(replies) - 1; i >= 0; i-- {
		m := replies[i]
		if m.User == selfID {
			return false // operator spoke last in this lane
		}
		if !isClosingAckText(m.Text) {
			return true // live counterpart content, unanswered
		}
	}
	return false // thread is all acks / empty
}

// answeredDMWindow is how many newest messages the answered-DM probe
// inspects. Enough to look past a short ack tail, small enough to stay
// one cheap history call.
const answeredDMWindow = 5

// dropAnsweredDMs splits the sweep results into kept channels and
// answered DMs. recentFn fetches a channel's newest messages
// (newest-first, answeredDMWindow deep); it runs once per DM in the
// result set — a handful of tiny calls. Fail-open: if the probe errors,
// the channel is kept (better to over-show than to hide a live
// question). Non-DM channels pass through untouched.
func dropAnsweredDMs(ctx context.Context, recentFn func(ctx context.Context, channelID string) ([]goslack.Message, error), selfID string, results []*slack.ChannelUnread) (kept, answered []*slack.ChannelUnread) {
	for _, cu := range results {
		if cu == nil {
			continue
		}
		if !slack.IsDirectMessage(cu.Channel) || selfID == "" {
			kept = append(kept, cu)
			continue
		}
		window, err := recentFn(ctx, cu.Channel.ID)
		if err != nil || !isAnsweredDM(cu, window, selfID) {
			kept = append(kept, cu)
			continue
		}
		answered = append(answered, cu)
	}
	return kept, answered
}

// summarizeMentions renders aggregate stats over a mentions match set —
// the operational-load view ("how often was I pinged, by whom, where")
// that previously required hand-counting the hit list. Pure and
// deterministic: counts sorted desc, ties broken by name asc, lists
// capped with a "+N more" tail so a wide sender set can't blow the
// output.
func summarizeMentions(matches []goslack.SearchMessage, hours int, pendingOnly bool) string {
	const topN = 10
	senders := map[string]int{}
	channels := map[string]int{}
	dm, channel := 0, 0
	for _, m := range matches {
		name := m.Username
		if name == "" {
			name = m.User
		}
		if name == "" {
			name = "(unknown)"
		}
		senders[name]++
		if strings.HasPrefix(m.Channel.ID, "D") {
			dm++
			continue
		}
		channel++
		ch := m.Channel.Name
		if ch == "" {
			ch = m.Channel.ID
		}
		channels["#"+ch]++
	}

	var b strings.Builder
	header := fmt.Sprintf("%d mentions (last %dh)", len(matches), hours)
	if pendingOnly {
		header += " — pending only"
	}
	fmt.Fprintf(&b, "%s — summary\n", header)
	fmt.Fprintf(&b, "split: %d DM / %d channel · %d unique senders\n", dm, channel, len(senders))
	if line := topCounts("senders", senders, topN); line != "" {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if line := topCounts("channels", channels, topN); line != "" {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

// topCounts renders "label: a×3, b×2, … (+N more)" from a count map,
// sorted by count desc then key asc. Empty map → "".
func topCounts(label string, counts map[string]int, topN int) string {
	if len(counts) == 0 {
		return ""
	}
	type kv struct {
		k string
		n int
	}
	items := make([]kv, 0, len(counts))
	for k, n := range counts {
		items = append(items, kv{k, n})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].n != items[j].n {
			return items[i].n > items[j].n
		}
		return items[i].k < items[j].k
	})
	shown := items
	extra := 0
	if len(items) > topN {
		shown = items[:topN]
		extra = len(items) - topN
	}
	parts := make([]string, 0, len(shown))
	for _, it := range shown {
		parts = append(parts, fmt.Sprintf("%s×%d", it.k, it.n))
	}
	out := label + ": " + strings.Join(parts, ", ")
	if extra > 0 {
		out += fmt.Sprintf(" (+%d more)", extra)
	}
	return out
}

// dmActivityToHits flattens RecentDMActivity results into search-hit
// shape so fresh DM messages — which Slack's search index lags on, often
// by minutes — flow through the exact same mentions pipeline as real
// `to:me` hits. Only messages from OTHERS are kept: a DM counts as
// "directed at you" only when the other party sent it, never your own
// line. Synthetic permalinks (with ?thread_ts for replies) let the
// reply-parsing and context rendering behave identically to a real hit.
func dmActivityToHits(cus []*slack.ChannelUnread, selfID, teamURL string) []goslack.SearchMessage {
	if selfID == "" {
		// Without our id we can't exclude our own messages, so we'd
		// surface our own DMs as "mentions". Refuse rather than guess.
		return nil
	}
	var out []goslack.SearchMessage
	add := func(ch goslack.Channel, m goslack.Message, threadRoot string) {
		if m.User == "" || m.User == selfID {
			return
		}
		out = append(out, dmHit(ch, m, threadRoot, teamURL))
	}
	for _, cu := range cus {
		if cu == nil || cu.Channel.ID == "" {
			continue
		}
		for _, m := range cu.Messages {
			add(cu.Channel, m, "")
		}
		for root, reps := range cu.Replies {
			for _, r := range reps {
				add(cu.Channel, r, root)
			}
		}
	}
	return out
}

// dmHit builds one search-hit from a DM history message. threadRoot is
// non-empty for a reply, so the permalink carries ?thread_ts and
// downstream treats it as a thread reply (matching real search hits).
func dmHit(ch goslack.Channel, m goslack.Message, threadRoot, teamURL string) goslack.SearchMessage {
	var hit goslack.SearchMessage
	hit.User = m.User
	hit.Username = m.Username
	hit.Text = m.Text
	hit.Timestamp = m.Timestamp
	hit.Channel.ID = ch.ID
	hit.Channel.Name = ch.Name
	if hit.Channel.Name == "" && ch.IsIM {
		// Search names a DM by its counterpart's user ID; do the same so
		// the label resolves to the person (ADR 161).
		hit.Channel.Name = ch.User
	}
	if teamURL == "" {
		teamURL = "https://slack.com"
	}
	hit.Permalink = export.Permalink(teamURL, ch.ID, m.Timestamp, threadRoot)
	return hit
}

// mergeSearchHits folds `extra` into `base`, dropping any (channel, ts)
// already present (a real search hit wins over its history twin — it
// carries the canonical permalink), then sorts newest-first so the
// merged list renders in the same order a pure search would. Slack
// timestamps are fixed-width `sec.usec`, so string compare orders them
// numerically.
func mergeSearchHits(base, extra []goslack.SearchMessage) []goslack.SearchMessage {
	seen := make(map[string]struct{}, len(base)+len(extra))
	for _, m := range base {
		seen[hitKey(m)] = struct{}{}
	}
	for _, m := range extra {
		k := hitKey(m)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		base = append(base, m)
	}
	sort.SliceStable(base, func(i, j int) bool { return base[i].Timestamp > base[j].Timestamp })
	return base
}

func filterEmptyMentions(matches []goslack.SearchMessage) []goslack.SearchMessage {
	out := matches[:0]
	for _, m := range matches {
		if strings.TrimSpace(m.Text) != "" {
			out = append(out, m)
		}
	}
	return out
}

// closingAckRe matches short conversation-closing acknowledgements
// in en + ru. Anchored to whole-trimmed-body so partial matches in
// longer messages are not affected.
var closingAckRe = regexp.MustCompile(`(?i)^(?:thanks|thank you|thx|ok|okay|got it|yes|yep|sure|spasibo|spasiba|спасибо|спасиб|пасиб|ок|окей|да|ага|понял|поняла|принял|приняла|ладно|хорошо|\+1|👍|:thumbsup:|:\+1:|np|nice|great|ack|done)[!.)\s]*$`)

// reactionOnlyRe matches a body that is nothing but emoji shortcodes —
// a reaction typed as a message (":flushed:"), never an ask.
var reactionOnlyRe = regexp.MustCompile(`^(?::[a-z0-9_+'-]+:\s*)+$`)

// slackJoinNoticeRe matches Slack's own conversation notices: "X has
// joined Slack – take a second to say hello", and the rename stamps
// ("named the conversation …", "renamed the channel from …"). Search
// attributes them to the person who triggered them, so they surfaced as
// pending mentions addressed to the operator. None of them asks anything.
var slackJoinNoticeRe = regexp.MustCompile(`(?i)(?:has joined slack\s*[–—-]\s*take a second to say hello\.?$|^named the conversation\s+"[^"]*"\.?$|^has renamed the (?:channel|conversation) from\s+"[^"]*"\s+to\s+"[^"]*"\.?$)`)

// isClosingAckText reports whether a message body is a conversation-
// closing acknowledgement. Two tiers: the exact-match regex ("спасибо",
// "ok", "+1"…), plus a narrow heuristic for ack-with-one-tail-word
// messages like "Спасибо! Прилетел" or "Ок, принял" — exactly two
// words, no question mark, FIRST word is an ack token. Anything longer
// ("спасибо за информацию, посмотрю") carries real content — an ack
// followed by a promise of action is a live message, not a closer.
func isClosingAckText(s string) bool {
	s = strings.TrimSpace(s)
	if closingAckRe.MatchString(s) || reactionOnlyRe.MatchString(s) || slackJoinNoticeRe.MatchString(s) {
		return true
	}
	if strings.ContainsAny(s, "?？") {
		return false
	}
	words := strings.Fields(s)
	if len(words) != 2 {
		return false
	}
	return closingAckRe.MatchString(strings.Trim(words[0], "!,.)("))
}

func filterClosingAcks(matches []goslack.SearchMessage) []goslack.SearchMessage {
	out := matches[:0]
	for _, m := range matches {
		if !isClosingAckText(m.Text) {
			out = append(out, m)
		}
	}
	return out
}

// automationSenders are bot/integration identities whose "@-mentions"
// of the operator are never actionable items — a calendar posting
// "@you Today is …" or Slackbot posting an invite-request notice is
// noise in a pending-mentions sweep.
//
// Keys are stored in NORMALIZED form (see normalizeSender): lowercase
// with spaces/underscores/hyphens stripped. This matters because the
// same bot surfaces under different handle spellings depending on the
// API — search.messages returns the calendar bot's Username as
// "google calendar" (space) while the DM listing shows
// "google_calendar" (underscore). v0.4.19 matched only the underscore
// form and missed the space form in live use; normalizing both sides
// closes that gap. See ADR 021 / ADR 022.
var automationSenders = map[string]struct{}{
	"googlecalendar": {},
	"googledrive":    {},
	"slackbot":       {},
	"uslackbot":      {},
}

// normalizeSender folds a Slack handle/display name to the canonical
// form used as automationSenders keys: lowercase, with the
// separators that vary between API surfaces (' ', '_', '-') removed.
func normalizeSender(s string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "_", "", "-", "").Replace(s))
}

// filterBotSenders drops mentions authored by automation identities
// (see automationSenders). Always applied to get_mentions output —
// these senders cannot be "replied to" in any meaningful sense, so
// they only ever pollute the list (and double as false positives
// under pending_only). Human and real-integration mentions pass
// through untouched.
func filterBotSenders(matches []goslack.SearchMessage) []goslack.SearchMessage {
	out := matches[:0]
	for _, m := range matches {
		if _, isBot := automationSenders[normalizeSender(m.Username)]; isBot {
			continue
		}
		if strings.EqualFold(m.User, "USLACKBOT") {
			continue
		}
		out = append(out, m)
	}
	return out
}

// filterOwnMessages drops matches the operator wrote themselves. The
// handle-based mention query matches their own messages too — their
// handle is attached to everything they post — and a message of yours
// is not a mention of you. An empty selfID leaves the set untouched:
// without an id we cannot tell whose message is whose, and dropping
// nothing is safer than dropping the wrong thing.
func filterOwnMessages(matches []goslack.SearchMessage, selfID string) []goslack.SearchMessage {
	if selfID == "" {
		return matches
	}
	out := matches[:0]
	for _, m := range matches {
		if m.User == selfID {
			continue
		}
		out = append(out, m)
	}
	return out
}

// filterStrictMentions removes matches that don't literally tag the
// operator via <@SELFID> in the body. Slack's `to:me` search
// occasionally surfaces channel-wide messages where you're a member
// but were never directly mentioned; this filter rejects those.
func filterStrictMentions(matches []goslack.SearchMessage, selfID string) []goslack.SearchMessage {
	needle := "<@" + selfID + ">"
	prefixed := "<@" + selfID + "|"
	out := matches[:0]
	for _, m := range matches {
		if strings.Contains(m.Text, needle) || strings.Contains(m.Text, prefixed) {
			out = append(out, m)
		}
	}
	return out
}

// writeContextLines renders prior/subsequent context messages with
// two filters: (1) skip messages already shown for this channel
// (dedup across consecutive same-channel mentions), and (2) skip
// messages with no signal (HasContent == false) so empty Slackbot
// pings and reaction-only entries don't waste tokens.
func writeContextLines(b *strings.Builder, prefix string, msgs []goslack.Message, users map[string]string, channelID string, shown map[string]struct{}) {
	for _, p := range msgs {
		key := channelID + "|" + p.Timestamp
		if _, ok := shown[key]; ok {
			continue
		}
		shown[key] = struct{}{}
		if !format.HasContent(p) {
			continue
		}
		b.WriteString(prefix)
		b.WriteString(format.MessageLine(p, users[p.User], users))
		b.WriteByte('\n')
	}
}

// filterPendingMentions keeps only mentions where the operator
// (selfID) hasn't posted a text reply in the same channel after the
// mention timestamp. Reactions and empty messages do NOT count as
// replies, but the operator's own reactions on a kept mention are
// returned, keyed by hitKey, so the list can show them (ADR 171). One
// conversations.history call per match (4-worker pool).
func (h *Hub) filterPendingMentions(ctx context.Context, matches []goslack.SearchMessage, selfID string) ([]goslack.SearchMessage, map[string][]string) {
	const workers = 4
	type job struct {
		idx   int
		match goslack.SearchMessage
	}
	type result struct {
		idx     int
		pending bool
		reacted []string
	}

	jobs := make(chan job, len(matches))
	results := make(chan result, len(matches))
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				replied, reacted := operatorResponse(ctx, h.Messages(), h.log, j.match, selfID)
				results <- result{idx: j.idx, pending: !replied, reacted: reacted}
			}
		}()
	}
	for i, m := range matches {
		jobs <- job{idx: i, match: m}
	}
	close(jobs)
	wg.Wait()
	close(results)

	keep := make([]bool, len(matches))
	reacted := map[string][]string{}
	for r := range results {
		keep[r.idx] = r.pending
		if r.pending && len(r.reacted) > 0 {
			reacted[hitKey(matches[r.idx])] = r.reacted
		}
	}
	out := matches[:0]
	for i, m := range matches {
		if keep[i] {
			out = append(out, m)
		}
	}
	return out, reacted
}

// hitKey identifies a search hit within one workspace.
func hitKey(m goslack.SearchMessage) string { return m.Channel.ID + "|" + m.Timestamp }

// ownReactions names the reactions selfID put on the message at ts. Pure.
func ownReactions(msgs []goslack.Message, ts, selfID string) []string {
	var out []string
	for _, m := range msgs {
		if m.Timestamp != ts {
			continue
		}
		for _, r := range m.Reactions {
			if slices.Contains(r.Users, selfID) {
				out = append(out, r.Name)
			}
		}
	}
	return out
}

// operatorRepliedSince is operatorResponse without the reactions.
func operatorRepliedSince(ctx context.Context, msgs MessageClient, log *slog.Logger, m goslack.SearchMessage, selfID string) bool {
	replied, _ := operatorResponse(ctx, msgs, log, m, selfID)
	return replied
}

// operatorResponse reports whether selfID posted a non-empty text
// message in the same conversation after `m.Timestamp`. It looks in
// two places — both are needed because conversations.history alone
// misses thread replies:
//
//  1. Top-level channel/DM history newer than the mention. Catches the
//     common case: peer pings you, you respond at the top level.
//  2. Thread replies for the relevant root. Catches two cases the
//     history sweep cannot see:
//     a. The mention is itself a thread reply, and the operator
//     replied later in the same thread (e.g. continuing a DM
//     thread). conversations.history will not return either side
//     of that exchange.
//     b. The mention is a top-level message that spawned a thread,
//     and the operator's reply landed inside that thread. Again
//     conversations.history skips the in-thread reply.
//
// The thread root is taken from the mention's permalink (`thread_ts=`)
// when available, falling back to the mention's own timestamp — the
// latter is a no-op fetch for a non-threaded top-level message
// (conversations.replies returns the parent alone), so the worst case
// is one extra API call per scanned mention. Acceptable since
// pending_only is an opt-in expensive filter already.
//
// The thread read returns the mention itself too, so the reactions the
// operator put on an unanswered one come at no extra call.
func operatorResponse(
	ctx context.Context,
	msgs MessageClient,
	log *slog.Logger,
	m goslack.SearchMessage,
	selfID string,
) (replied bool, reacted []string) {
	pivot, _ := strconv.ParseFloat(m.Timestamp, 64)
	channelID := m.Channel.ID
	if pivot <= 0 || channelID == "" || selfID == "" {
		return false, nil
	}

	hist, err := msgs.History(ctx, slack.HistoryParams{
		ChannelID: channelID,
		OldestTS:  pivot,
		Limit:     20,
	})
	if err != nil {
		log.Debug("operator-reply history check failed", "channel", channelID, "err", err)
	} else if hasOperatorTextSince(hist, m.Timestamp, selfID) {
		return true, nil
	}

	threadTS := format.ExtractThreadTS(m)
	if threadTS == "" {
		return false, nil
	}
	replies, err := msgs.ThreadReplies(ctx, channelID, threadTS)
	if err != nil {
		log.Debug("operator-reply thread check failed",
			"channel", channelID, "thread_ts", threadTS, "err", err)
		return false, nil
	}
	if hasOperatorTextSince(replies, m.Timestamp, selfID) {
		return true, nil
	}
	return false, ownReactions(replies, m.Timestamp, selfID)
}

func hasOperatorTextSince(msgs []goslack.Message, mentionTS, selfID string) bool {
	for _, m := range msgs {
		if m.Timestamp <= mentionTS {
			continue
		}
		if m.User != selfID {
			continue
		}
		if collapseTextEmpty(m.Text) {
			continue
		}
		return true
	}
	return false
}

func collapseTextEmpty(s string) bool {
	return strings.TrimSpace(s) == ""
}

// fetchMentionContext returns up to n messages on each side of
// `pivotTS` in `channelID`, ordered oldest → newest. Both lists are
// best-effort and may be empty on error.
func (h *Hub) fetchMentionContext(ctx context.Context, channelID, pivotTS string, n int) (before, after []goslack.Message) {
	if n <= 0 {
		n = 3
	}
	hist, err := h.Messages().History(ctx, slack.HistoryParams{
		ChannelID: channelID,
		Limit:     n + 1,
	})
	if err != nil {
		h.log.Debug("fetch mention context (before) failed", "channel", channelID, "err", err)
	} else {
		for _, m := range hist {
			if m.Timestamp >= pivotTS {
				continue
			}
			before = append(before, m)
			if len(before) >= n {
				break
			}
		}
	}

	pivot, _ := strconv.ParseFloat(pivotTS, 64)
	if pivot > 0 {
		hist, err := h.Messages().History(ctx, slack.HistoryParams{
			ChannelID: channelID,
			OldestTS:  pivot,
			Limit:     n + 1,
		})
		if err != nil {
			h.log.Debug("fetch mention context (after) failed", "channel", channelID, "err", err)
		} else {
			for _, m := range hist {
				if m.Timestamp <= pivotTS {
					continue
				}
				after = append(after, m)
				if len(after) >= n {
					break
				}
			}
		}
	}

	for i, j := 0, len(before)-1; i < j; i, j = i+1, j-1 {
		before[i], before[j] = before[j], before[i]
	}
	for i, j := 0, len(after)-1; i < j; i, j = i+1, j-1 {
		after[i], after[j] = after[j], after[i]
	}
	return before, after
}

// channelDisplayLabel returns the human-friendly heading used in
// digest output:
//
//   - "#name" for public/private channels.
//   - "@peer" for direct messages (1:1) — peer ID resolved via
//     UserService for a friendly handle.
//   - the raw channel name (typically "mpdm-a--b--c-1") for
//     multi-party DMs, since Slack's mpim names already convey
//     who's in the conversation.
//
// Falls back to "#?" when nothing usable is available.
func channelDisplayLabel(ctx context.Context, ch goslack.Channel, users UserClient) string {
	switch {
	case ch.IsIM:
		if ch.User != "" {
			return "@" + users.Name(ctx, ch.User)
		}
		return "@?"
	case ch.IsMpIM:
		if ch.Name != "" {
			return ch.Name
		}
		return "mpdm-?"
	default:
		// Some paths build a DM from a search hit, where the flags are
		// absent and the "name" is the peer's user ID. Rendered as a
		// channel it read "#U0…" — a label nobody can act on.
		if ch.Name != "" && userIDRe.MatchString(ch.Name) {
			return "@" + users.Name(ctx, ch.Name)
		}
		if ch.Name != "" {
			return "#" + ch.Name
		}
		return "#?"
	}
}

// userIDRe matches a bare Slack user ID (U… or W… for Enterprise Grid).
var userIDRe = regexp.MustCompile(`^[UW][A-Z0-9]{8,}$`)

// rankUnread / channelMentions moved to internal/digest (rank.go).

// filterMentions returns only ChannelUnread entries addressed to selfID:
// DMs, and channels with at least one direct mention of selfID in
// either a top-level message or a thread reply. selfID must be non-empty; pass through unchanged
// if filtering should be a no-op.
func filterMentions(results []*slack.ChannelUnread, selfID string) []*slack.ChannelUnread {
	if selfID == "" {
		return results
	}
	out := results[:0]
	for _, r := range results {
		// A DM is addressed to the operator by being one: nobody writes
		// @you to the person they are writing to, so a mention test alone
		// dropped every DM from a mentions_only sweep (ADR 132).
		if slack.IsDirectMessage(r.Channel) || digest.ChannelMentions(r, selfID) {
			out = append(out, r)
		}
	}
	return out
}

// newestTS returns the maximum Slack timestamp across every message
// and thread reply in results, or "" when there is nothing to place in
// time. It is the cursor a caller feeds back as `after` on the next
// pull to get only what arrived since — so the delta loop is
// self-perpetuating without the caller tracking wall-clock time.
func newestTS(results []*slack.ChannelUnread) string {
	var maxTS string
	var maxVal float64
	consider := func(ts string) {
		v, err := strconv.ParseFloat(ts, 64)
		if err != nil {
			return
		}
		if maxTS == "" || v > maxVal {
			maxTS, maxVal = ts, v
		}
	}
	for _, r := range results {
		for _, m := range r.Messages {
			consider(m.Timestamp)
		}
		for _, replies := range r.Replies {
			for _, rep := range replies {
				consider(rep.Timestamp)
			}
		}
	}
	return maxTS
}

// omittedCount is the volume a channel cut by the max_chars cap is
// listed with: its messages and thread replies. Counting only top-level
// messages listed a channel whose news was all in threads as "(0)".
func omittedCount(r *slack.ChannelUnread) string {
	replies := 0
	for _, rs := range r.Replies {
		replies += len(rs)
	}
	switch {
	case replies == 0:
		return strconv.Itoa(len(r.Messages))
	case len(r.Messages) == 0:
		return fmt.Sprintf("%d replies", replies)
	}
	return fmt.Sprintf("%d+%d replies", len(r.Messages), replies)
}

// dmCap is the per-conversation cap for a DM in the unread sweep: the
// caller's cap, but never below slack.DMMinMessages (ADR 128). Pure.
func dmCap(maxPer int) int {
	if maxPer < slack.DMMinMessages {
		return slack.DMMinMessages
	}
	return maxPer
}

// readMoreHint is the call that reads a truncated conversation in full,
// shown where the sweep cut it. The workspace is named only when there is
// more than one to choose from. Pure.
func readMoreHint(channelID, workspace string, multi bool) string {
	if channelID == "" {
		return ""
	}
	hint := "get_channel_digest channel=" + channelID
	if multi && workspace != "" {
		hint += " workspace=" + workspace
	}
	return hint + " reads the rest"
}

// capCursor keeps a delta cursor at or below the moment the sweep began.
// A sweep reads conversations one after another for up to its deadline,
// so a message can land in a conversation already read while a later one
// supplies a newer timestamp; a cursor taken from that newer message
// would make the next pull drop the first one for good. Capped at the
// start, the next pull re-shows what arrived during the sweep instead of
// losing any of it. ADR 125. Pure.
func capCursor(cursor string, start time.Time) string {
	v, err := strconv.ParseFloat(cursor, 64)
	if err != nil || start.IsZero() || v <= float64(start.Unix()) {
		return cursor
	}
	return fmt.Sprintf("%d.000000", start.Unix())
}

// tsAfter reports whether Slack timestamp ts is strictly newer than
// cursor. Slack ts ("1783086043.190149") sorts chronologically as a
// float; an unparseable ts is treated as newer (fail-open — a delta
// pull must never silently drop a message it couldn't place in time).
func tsAfter(ts, cursor string) bool {
	c, err := strconv.ParseFloat(cursor, 64)
	if err != nil {
		return true // unusable cursor → keep everything
	}
	v, err := strconv.ParseFloat(ts, 64)
	if err != nil {
		return true // unplaceable message → keep it
	}
	return v > c
}

// filterAfter drops every message (and thread reply) at or before the
// cursor timestamp, then drops any channel left with nothing to show.
// This is the engine behind get_unread_summary's `after` delta cursor:
// re-pulling the same day returns only what arrived since the last
// pull instead of re-emitting the whole backlog. cursor == "" is a
// no-op (full sweep). A channel surviving only on thread replies is
// kept — a reply to an old parent is still fresh signal.
func filterAfter(results []*slack.ChannelUnread, cursor string) []*slack.ChannelUnread {
	if strings.TrimSpace(cursor) == "" {
		return results
	}
	out := results[:0]
	for _, r := range results {
		msgs := r.Messages[:0]
		for _, m := range r.Messages {
			if tsAfter(m.Timestamp, cursor) {
				msgs = append(msgs, m)
			}
		}
		r.Messages = msgs

		for parent, replies := range r.Replies {
			kept := replies[:0]
			for _, rep := range replies {
				if tsAfter(rep.Timestamp, cursor) {
					kept = append(kept, rep)
				}
			}
			if len(kept) == 0 {
				delete(r.Replies, parent)
			} else {
				r.Replies[parent] = kept
			}
		}

		if len(r.Messages) > 0 || len(r.Replies) > 0 {
			out = append(out, r)
		}
	}
	return out
}

// resolveRefsWithReplies is the unread-channel counterpart of
// resolveRefs: gathers user IDs and channel IDs across top-level
// messages AND inlined thread replies, then merges the resolved
// names. Used by the unread-summary renderer so `<@UID>` and
// `<#CID>` references inside thread bodies render readably.
func (h *Hub) resolveRefsWithReplies(ctx context.Context, cu *slack.ChannelUnread) map[string]string {
	users := h.Users().NamesFor(ctx, collectUserIDsWithReplies(cu))
	channels := h.Channels().NamesForIDs(ctx, collectChannelIDsWithReplies(cu))
	return mergeRefs(users, channels)
}

// collectChannelIDsWithReplies mirrors collectUserIDsWithReplies for
// `<#CHANNELID>` references — scans both the top-level unread
// messages and their inlined thread replies, deduping by ID.
func collectChannelIDsWithReplies(cu *slack.ChannelUnread) []string {
	seen := make(map[string]struct{})
	var ids []string
	add := func(id string) {
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, id := range format.CollectMentionedChannelIDs(cu.Messages) {
		add(id)
	}
	for _, rs := range cu.Replies {
		for _, id := range format.CollectMentionedChannelIDs(rs) {
			add(id)
		}
	}
	return ids
}

// collectUserIDsWithReplies returns unique user IDs across both the
// channel's top-level unread messages and any inlined thread replies,
// PLUS any users referenced via <@USERID> mentions inside message
// bodies. Pre-resolving mentioned users makes RenderText able to
// substitute readable names instead of raw IDs.
func collectUserIDsWithReplies(cu *slack.ChannelUnread) []string {
	seen := make(map[string]struct{})
	ids := make([]string, 0, len(cu.Messages))
	add := func(uid string) {
		if uid == "" {
			return
		}
		if _, ok := seen[uid]; ok {
			return
		}
		seen[uid] = struct{}{}
		ids = append(ids, uid)
	}
	for _, m := range cu.Messages {
		add(m.User)
	}
	for _, rs := range cu.Replies {
		for _, r := range rs {
			add(r.User)
		}
	}
	for _, id := range format.CollectMentionedUserIDs(cu.Messages) {
		add(id)
	}
	for _, rs := range cu.Replies {
		for _, id := range format.CollectMentionedUserIDs(rs) {
			add(id)
		}
	}
	return ids
}

// mergePriority folds priority-channel activity into the unread results.
// A channel present in both keeps every message from either side
// (deduplicated by ts) and is marked Priority; the rest are appended.
// Pure — ADR 112.
func mergePriority(base, prio []*slack.ChannelUnread) []*slack.ChannelUnread {
	if len(prio) == 0 {
		return base
	}
	idx := make(map[string]int, len(base))
	for i, cu := range base {
		idx[cu.Channel.ID] = i
	}
	for _, p := range prio {
		i, ok := idx[p.Channel.ID]
		if !ok {
			base = append(base, p)
			idx[p.Channel.ID] = len(base) - 1
			continue
		}
		cur := base[i]
		seen := make(map[string]struct{}, len(cur.Messages))
		for _, m := range cur.Messages {
			seen[m.Timestamp] = struct{}{}
		}
		for _, m := range p.Messages {
			if _, dup := seen[m.Timestamp]; !dup {
				cur.Messages = append(cur.Messages, m)
			}
		}
		sort.SliceStable(cur.Messages, func(a, b int) bool {
			return tsLessStr(cur.Messages[b].Timestamp, cur.Messages[a].Timestamp)
		})
		for ts, rs := range p.Replies {
			if cur.Replies == nil {
				cur.Replies = map[string][]goslack.Message{}
			}
			if _, has := cur.Replies[ts]; !has {
				cur.Replies[ts] = rs
			}
		}
		if cur.LastRead == "" {
			cur.LastRead = p.LastRead
		}
		cur.Priority = true
	}
	return base
}

// priorityLabel marks a priority channel's heading, and says "read" when
// every message shown is at or before the operator's last_read — the case
// this feature exists for: a channel already opened in the client, whose
// content the sweep would otherwise never show. Pure.
func priorityLabel(label string, cu *slack.ChannelUnread) string {
	out := "★ " + label
	if cu.LastRead != "" && len(cu.Messages) > 0 {
		read := true
		for _, m := range cu.Messages {
			if tsLessStr(cu.LastRead, m.Timestamp) {
				read = false
				break
			}
		}
		if read {
			out += " · read"
		}
	}
	return out
}
