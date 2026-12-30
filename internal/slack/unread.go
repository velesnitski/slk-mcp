package slack

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	goslack "github.com/slack-go/slack"
	"github.com/velesnitski/slk-mcp/internal/slack/ratelimit"
)

// ErrNoUserToken is returned by UnreadService methods when the server
// was started without SLACK_USER_TOKEN.
var ErrNoUserToken = errors.New(
	"SLACK_USER_TOKEN is required for this tool. " +
		"Create a Slack App with user scopes and set SLACK_USER_TOKEN=xoxp-...",
)

// UnreadService reports unread messages and mentions for the authenticated user.
// All methods require a user token (xoxp-).
type UnreadService struct {
	api      *goslack.Client
	channels *ChannelService
	users    *UserService
	search   *SearchService
	log      *slog.Logger

	selfMu     sync.RWMutex
	selfID     string
	selfHandle string
	teamURL    string

	// joined caches users.conversations for one sweep (ADR 131).
	joined joinedCache

	// counts reads every conversation's unread state in one call
	// (client.counts); nil when unavailable. Used only on request (ADR 131).
	counts func(context.Context) (map[string]ChannelCount, error)
}

// UnreadOpts selects how UnreadAll decides which conversations to read.
type UnreadOpts struct {
	// Counts asks client.counts which conversations have unread messages
	// and reads only those, instead of conversations.info + history for
	// every joined conversation. Experimental: falls back on any error.
	Counts bool
	// Report, when set, receives what the counts path did.
	Report *CountsReport
	// Stats, when set, receives how the unread pass spent its calls.
	Stats *UnreadStats
	// Only, when set, limits the pass to the conversations it accepts.
	Only func(goslack.Channel) bool
}

// UnreadStats says how one unread pass spent its calls (ADR 132).
type UnreadStats struct {
	Channels     int // conversations checked with conversations.info
	HistoryReads int // of those, read with conversations.history
	SkippedIdle  int // read and idle: the history read was skipped
	Failed       int
}

// CountsReport says what the counts path did in one sweep.
type CountsReport struct {
	Used     bool          // client.counts answered and was used
	Err      string        // why it was not used
	Took     time.Duration // the client.counts call
	Channels int           // joined conversations
	Skipped  int           // read nothing: no unread messages
	Unlisted int           // joined but absent from client.counts: read as before
}

func newUnreadService(api *goslack.Client, channels *ChannelService, users *UserService, search *SearchService, log *slog.Logger) *UnreadService {
	return &UnreadService{api: api, channels: channels, users: users, search: search, log: log}
}

// Self returns the authenticated user's Slack ID, calling auth.test on
// first use and caching the result for the lifetime of the service.
// Used by tools that highlight messages mentioning the operator.
func (s *UnreadService) Self(ctx context.Context) (string, error) {
	if !s.Enabled() {
		return "", ErrNoUserToken
	}

	s.selfMu.RLock()
	id := s.selfID
	s.selfMu.RUnlock()
	if id != "" {
		return id, nil
	}

	var resp *goslack.AuthTestResponse
	err := ratelimit.Do(ctx, s.log, 0, func() error {
		r, err := s.api.AuthTestContext(ctx)
		if err != nil {
			return err
		}
		resp = r
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("auth.test: %w", err)
	}

	s.selfMu.Lock()
	s.selfID = resp.UserID
	s.selfHandle = resp.User
	s.teamURL = resp.URL
	s.selfMu.Unlock()
	return resp.UserID, nil
}

// TeamURL returns the workspace base URL from the same cached auth.test
// response Self uses, so permalinks can be built without a per-message
// chat.getPermalink call. Empty string when unavailable.
func (s *UnreadService) TeamURL(ctx context.Context) (string, error) {
	if _, err := s.Self(ctx); err != nil {
		return "", err
	}
	s.selfMu.RLock()
	defer s.selfMu.RUnlock()
	return s.teamURL, nil
}

// SelfHandle returns the authenticated user's @handle from the same
// cached auth.test response Self uses. Needed because Slack's search
// index matches a channel mention by handle, not by user id — see
// MentionQueries. Empty string when unavailable.
func (s *UnreadService) SelfHandle(ctx context.Context) (string, error) {
	if _, err := s.Self(ctx); err != nil {
		return "", err
	}
	s.selfMu.RLock()
	defer s.selfMu.RUnlock()
	return s.selfHandle, nil
}

// MentionQueries returns the search queries that together find what was
// addressed to the operator since afterDate.
//
// Two queries are required because `to:me` does not mean "mentions me".
// Slack scopes `to:` to messages whose recipient is the operator, which
// in practice is DMs: a channel message tagging the operator is not
// matched by it at all. Searching the operator's @handle is what finds
// those. Neither query contains the other — `to:me` returns DMs that
// never spell the handle, the handle query returns the channel tags
// `to:me` is blind to — so callers run both and merge the results.
//
// An empty handle yields the `to:me` query alone: degraded to the old
// DM-only behaviour rather than returning nothing.
func MentionQueries(handle, afterDate string) []string {
	queries := []string{"to:me after:" + afterDate}
	if h := strings.TrimPrefix(strings.TrimSpace(handle), "@"); h != "" {
		queries = append(queries, "@"+h+" after:"+afterDate)
	}
	return queries
}

// Enabled reports whether a user token is available.
func (s *UnreadService) Enabled() bool { return s.api != nil }

// ChannelUnread summarizes the unread state of a single channel.
//
// Replies maps a thread parent's timestamp to replies posted after
// LastRead, exclusive of the parent itself. A parent with no new
// replies is absent from the map.
type ChannelUnread struct {
	Channel  goslack.Channel
	LastRead string
	Messages []goslack.Message
	Replies  map[string][]goslack.Message

	// Priority marks a conversation fetched because the operator listed it
	// as a priority channel, not because it is unread (ADR 112).
	Priority bool

	// FollowUps maps a top-level mention's ts to the operator's later
	// top-level post in the same channel. It marks a mention probably
	// answered, not certainly — so the mention is kept and annotated
	// (ADR 127).
	FollowUps map[string]string

	// OwnThreads marks thread roots the operator takes part in, found by
	// the own-thread backstop. Replies there are addressed to the
	// operator, so the sweep renders them at a fuller cap (ADR 130).
	OwnThreads map[string]bool

	// skippedIdle marks a conversation whose history read was skipped
	// because it could hold nothing new (readIdle).
	skippedIdle bool
}

// dmsFirst returns channels with the DMs moved to the front, otherwise
// in order.
func dmsFirst(channels []goslack.Channel) []goslack.Channel {
	out := make([]goslack.Channel, 0, len(channels))
	for _, ch := range channels {
		if isDirectMessage(ch) {
			out = append(out, ch)
		}
	}
	for _, ch := range channels {
		if !isDirectMessage(ch) {
			out = append(out, ch)
		}
	}
	return out
}

// JoinedChannels returns channels the user is a member of, useful for
// building the full unread sweep without iterating the whole workspace.
func (s *UnreadService) JoinedChannels(ctx context.Context) ([]goslack.Channel, error) {
	if !s.Enabled() {
		return nil, ErrNoUserToken
	}
	return s.joined.get(ctx, s.listJoined)
}

// listJoined pages users.conversations once, uncached.
func (s *UnreadService) listJoined(ctx context.Context) ([]goslack.Channel, error) {
	var all []goslack.Channel
	cursor := ""
	for {
		params := &goslack.GetConversationsForUserParameters{
			// im + mpim cover direct messages and group DMs. Without
			// them, conversations the operator sees in their Slack
			// sidebar (DMs, multi-party chats) are silently dropped
			// from the unread sweep.
			Types:           []string{"public_channel", "private_channel", "mpim", "im"},
			Limit:           200,
			Cursor:          cursor,
			ExcludeArchived: true,
		}
		var channels []goslack.Channel
		var next string
		err := ratelimit.Do(ctx, s.log, 0, func() error {
			ch, cur, err := s.api.GetConversationsForUserContext(ctx, params)
			if err != nil {
				return err
			}
			channels = ch
			next = cur
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("users.conversations: %w", err)
		}
		all = append(all, channels...)
		if next == "" {
			break
		}
		cursor = next
	}
	return all, nil
}

// Unread pulls messages newer than the user's last_read for the given channel.
// Returns a ChannelUnread with Messages empty if fully caught up.
func (s *UnreadService) Unread(ctx context.Context, channelID string, maxMessages int) (*ChannelUnread, error) {
	if !s.Enabled() {
		return nil, ErrNoUserToken
	}
	if maxMessages <= 0 {
		maxMessages = 50
	}

	var info *goslack.Channel
	err := ratelimit.Do(ctx, s.log, 0, func() error {
		r, err := s.api.GetConversationInfoContext(ctx, &goslack.GetConversationInfoInput{
			ChannelID:     channelID,
			IncludeLocale: false,
		})
		if err != nil {
			return err
		}
		info = r
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("conversations.info: %w", err)
	}

	cu := &ChannelUnread{Channel: *info, LastRead: info.LastRead}
	if info.LastRead == "" {
		return cu, nil
	}

	oldest, _ := strconv.ParseFloat(info.LastRead, 64)
	if readIdle(info.Latest, oldest, s.nowUnix()) {
		cu.skippedIdle = true
		return cu, nil
	}

	// The page is anchored at now and trimmed locally (ADR 111). It used
	// to be requested with `oldest` = last_read, reached a further 12h
	// back to catch already-read thread parents — but a request bounded
	// by `oldest` returns the page ADJACENT to it. In any busy channel
	// that page was filled with messages from before last_read, the
	// unread filter below emptied it, and the channel dropped out of the
	// sweep while it had unread messages. The headroom now buys the same
	// thing from the other end: the newest page, of which the part behind
	// last_read (within the lookback) supplies thread parents.
	lookbackFloor := oldest
	if lookback := float64(s.nowUnix() - threadLookbackHours*3600); lookback < lookbackFloor {
		lookbackFloor = lookback
	}
	// A DM is a conversation, not a feed: cut short, its first lines lose
	// the subject the rest refers to. Read more of it (ADR 128).
	if isDirectMessage(*info) && maxMessages < DMMinMessages {
		maxMessages = DMMinMessages
	}
	limit := maxMessages + threadParentHeadroom
	read := func(limit int) ([]goslack.Message, error) { return s.newestPage(ctx, channelID, limit) }
	var page []goslack.Message
	if isDirectMessage(*info) {
		// The DM window reads the same page in the same sweep (ADR 132).
		page, err = pagesFrom(ctx).load(ctx, channelID, limit, read)
	} else {
		page, err = read(limit)
	}
	if err != nil {
		return nil, fmt.Errorf("conversations.history (unread): %w", err)
	}

	for _, msg := range page {
		ts, _ := strconv.ParseFloat(msg.Timestamp, 64)
		if ts <= oldest {
			continue
		}
		cu.Messages = append(cu.Messages, msg)
	}

	// Parents come from the page back to the lookback floor (including
	// already-read messages); cu.Messages stays strictly "new since
	// last_read".
	parents := make([]goslack.Message, 0, len(page))
	for _, msg := range page {
		if ts, perr := strconv.ParseFloat(msg.Timestamp, 64); perr != nil || ts >= lookbackFloor {
			parents = append(parents, msg)
		}
	}
	if err := s.fetchReplies(ctx, channelID, oldest, parents, cu); err != nil {
		// Replies are best-effort context; a failure here should not
		// block the rest of the digest. Log and continue — unless the
		// deadline cut them, which the sweep must hear about (ADR 125).
		s.log.Warn("fetch thread replies failed", "channel", channelID, "err", err)
	}
	return cu, ctx.Err()
}

// newestPage reads the newest limit messages of a conversation, anchored
// at now (ADR 111).
func (s *UnreadService) newestPage(ctx context.Context, channelID string, limit int) ([]goslack.Message, error) {
	params := &goslack.GetConversationHistoryParameters{ChannelID: channelID, Limit: limit}
	var msgs []goslack.Message
	err := ratelimit.Do(ctx, s.log, 0, func() error {
		r, err := s.api.GetConversationHistoryContext(ctx, params)
		if err != nil {
			return err
		}
		msgs = r.Messages
		return nil
	})
	return msgs, err
}

// readIdle reports whether a conversation's history page can hold
// nothing the unread pass would keep, so reading it is a wasted call —
// most of a sweep's time went to such reads (ADR 132). latest is the
// newest top-level message conversations.info returned, nil when Slack
// sent none (then the page is read as before).
//
// The page supplies two things: messages newer than last_read, and
// thread parents back to min(last_read, now-12h) whose threads may have
// new replies. When the newest message is read and older than the
// lookback, there are no new messages, and the only parent that can
// still be in range is that newest message itself, at exactly last_read
// — so it is skipped only when it carries no thread. Pure.
func readIdle(latest *goslack.Message, lastRead float64, now int64) bool {
	if latest == nil {
		return false
	}
	ts, err := strconv.ParseFloat(latest.Timestamp, 64)
	if err != nil || ts <= 0 || ts > lastRead {
		return false
	}
	if ts >= float64(now-threadLookbackHours*3600) {
		return false
	}
	if ts < lastRead {
		return true
	}
	return latest.ReplyCount == 0 && latest.LatestReply == "" && latest.ThreadTimestamp == ""
}

// threadLookbackHours is how far BEFORE last_read the channel history is
// pulled, purely to find thread parents that are already read but still
// moving. It bounds the extra work: parents older than this cannot
// surface new replies through the sweep.
const threadLookbackHours = 12

// DMMinMessages is the fewest messages the unread sweep reads and shows
// for a DM, whatever the per-channel cap. A channel cut to its newest
// messages loses old news; a DM cut the same way loses the start of the
// conversation its newest lines answer (ADR 128).
const DMMinMessages = 50

// threadParentHeadroom is the extra page size requested so the
// pre-last_read lookback cannot crowd out genuinely new messages:
// conversations.history returns newest-first, so the new ones are always
// in the page, and the headroom is what leaves room for older parents.
const threadParentHeadroom = 30

// activeThreadParents picks the thread parents worth fetching replies
// for: those whose NEWEST reply landed after oldest. Slack returns
// latest_reply on every parent, so this filter is free and it is what
// lets an already-read parent stay in scope while its thread is alive.
// A parent with no latest_reply recorded falls back to the original
// rule (fetch when the parent itself is new), so nothing regresses.
// Pure.
func activeThreadParents(msgs []goslack.Message, oldest float64) []goslack.Message {
	var out []goslack.Message
	for _, m := range msgs {
		// A thread parent has thread_ts == ts and reply_count > 0.
		// A reply has thread_ts != ts; replies do not appear in
		// conversations.history so we never see them at this layer.
		if m.ThreadTimestamp == "" || m.ThreadTimestamp != m.Timestamp || m.ReplyCount == 0 {
			continue
		}
		probe := m.LatestReply
		if probe == "" {
			probe = m.Timestamp
		}
		if ts, _ := strconv.ParseFloat(probe, 64); ts > oldest {
			out = append(out, m)
		}
	}
	return out
}

// fetchReplies populates cu.Replies for every thread parent in parents
// that is still active — see activeThreadParents. Only replies strictly
// newer than oldest (the channel's last_read) are kept.
func (s *UnreadService) fetchReplies(ctx context.Context, channelID string, oldest float64, parents []goslack.Message, cu *ChannelUnread) error {
	for _, m := range activeThreadParents(parents, oldest) {
		replies, err := allThreadReplies(ctx, s.api, s.log, channelID, m.Timestamp)
		if err != nil {
			return fmt.Errorf("conversations.replies %s: %w", m.Timestamp, err)
		}

		var newer []goslack.Message
		for _, r := range replies {
			ts, _ := strconv.ParseFloat(r.Timestamp, 64)
			if ts <= oldest || r.Timestamp == m.Timestamp {
				continue
			}
			newer = append(newer, r)
		}
		if len(newer) == 0 {
			continue
		}
		if cu.Replies == nil {
			cu.Replies = make(map[string][]goslack.Message)
		}
		cu.Replies[m.Timestamp] = newer
	}
	return nil
}

// UnreadAll returns unread state for all channels the user joined.
// Channels with zero unread are omitted from the result.
func (s *UnreadService) UnreadAll(ctx context.Context, maxPerChannel int) ([]*ChannelUnread, error) {
	return s.UnreadAllWith(ctx, maxPerChannel, UnreadOpts{})
}

// UnreadAllWith is UnreadAll with a choice of how unread conversations are
// found (ADR 131).
func (s *UnreadService) UnreadAllWith(ctx context.Context, maxPerChannel int, opts UnreadOpts) ([]*ChannelUnread, error) {
	if !s.Enabled() {
		return nil, ErrNoUserToken
	}
	start := time.Now()
	channels, err := s.JoinedChannels(ctx)
	if err != nil {
		return nil, err
	}
	listed := time.Since(start)
	if opts.Only != nil {
		var kept []goslack.Channel
		for _, ch := range channels {
			if opts.Only(ch) {
				kept = append(kept, ch)
			}
		}
		channels = kept
	}
	if opts.Counts {
		channels = s.filterByCounts(ctx, channels, opts.Report)
	}
	// DMs first: when the deadline cuts the pass, what it has read
	// should be the conversations written to the operator (ADR 132).
	channels = dmsFirst(channels)

	// Fetch in parallel, capped to a modest concurrency to stay polite.
	const workers = 4
	type result struct {
		cu   *ChannelUnread
		err  error
		took time.Duration
		id   string
	}

	jobs := make(chan goslack.Channel, len(channels))
	results := make(chan result, len(channels))
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ch := range jobs {
				// users.conversations does not populate unread_count;
				// Unread() fetches conversations.info and short-circuits
				// when the channel is actually caught up.
				if ctx.Err() != nil {
					continue // drain: the deadline is reported once, below
				}
				t0 := time.Now()
				cu, err := s.Unread(ctx, ch.ID, maxPerChannel)
				results <- result{cu, err, time.Since(t0), ch.ID}
			}
		}()
	}
	for _, ch := range channels {
		jobs <- ch
	}
	close(jobs)
	wg.Wait()
	close(results)

	var out []*ChannelUnread
	var st unreadStats
	for r := range results {
		st.add(r.id, r.took, r.cu, r.err)
		// A channel the deadline cut mid-way keeps what it already read;
		// the returned error still holds the cursor.
		if r.err != nil && (r.cu == nil || ctx.Err() == nil) {
			s.log.Warn("unread fetch failed", "err", r.err)
			continue
		}
		if r.cu != nil && (len(r.cu.Messages) > 0 || len(r.cu.Replies) > 0) {
			out = append(out, r.cu)
		}
	}
	// One line per sweep: where the time of the "unread" phase goes —
	// listing, how many channels needed a history read, and the slowest
	// one. Without it, a slow sweep could only be guessed at. ADR 122.
	if opts.Stats != nil {
		*opts.Stats = UnreadStats{Channels: len(channels), HistoryReads: st.historyReads, SkippedIdle: st.skippedIdle, Failed: st.failed}
	}
	s.log.Info("unread sweep",
		"channels", len(channels),
		"history_reads", st.historyReads,
		"skipped_idle", st.skippedIdle,
		"with_unread", len(out),
		"failed", st.failed,
		"list_took", listed.Round(time.Millisecond).String(),
		"took", time.Since(start).Round(time.Millisecond).String(),
		"slowest_channel", st.slowestID,
		"slowest_took", st.slowest.Round(time.Millisecond).String(),
	)
	return out, ctx.Err()
}

// unreadStats tallies one UnreadAll pass for its log line.
type unreadStats struct {
	historyReads, skippedIdle, failed int
	slowest                           time.Duration
	slowestID                         string
}

func (u *unreadStats) add(id string, took time.Duration, cu *ChannelUnread, err error) {
	switch {
	case err != nil:
		u.failed++
	case cu != nil && cu.skippedIdle:
		u.skippedIdle++
	case cu != nil && cu.LastRead != "":
		u.historyReads++ // conversations.info short-circuits without last_read
	}
	if took > u.slowest {
		u.slowest, u.slowestID = took, id
	}
}

// RecentDMActivity returns DM and multi-party-DM conversations the
// user is part of, populated with messages from the last `hours`
// regardless of last_read. Unlike UnreadAll, it surfaces DMs the
// user has *already opened* — useful for end-of-day recaps of
// decisions made privately, where the operator is themselves a
// participant and so last_read has long since caught up.
//
// hours <= 0 is a programming error and returns nil, nil so the
// caller can no-op trivially. maxPerChannel caps history depth.
func (s *UnreadService) RecentDMActivity(ctx context.Context, hours, maxPerChannel int) ([]*ChannelUnread, error) {
	return s.recentDMActivity(ctx, hours, maxPerChannel, false)
}

// RecentDMActivityAfterUnread is RecentDMActivity for the DM window of an
// unread sweep: a DM page the unread pass of the same sweep reads, or has
// read, is not read again (ADR 125, ADR 132). The pages are shared only
// through a context from WithSweepPages, which only a caller whose delta
// cursor is capped at the sweep's start may create — that cap is what
// makes a message arriving after the page was read safe to miss here.
func (s *UnreadService) RecentDMActivityAfterUnread(ctx context.Context, hours, maxPerChannel int) ([]*ChannelUnread, error) {
	return s.recentDMActivity(ctx, hours, maxPerChannel, true)
}

func (s *UnreadService) recentDMActivity(ctx context.Context, hours, maxPerChannel int, reuse bool) ([]*ChannelUnread, error) {
	if !s.Enabled() {
		return nil, ErrNoUserToken
	}
	if hours <= 0 {
		return nil, nil
	}
	if maxPerChannel <= 0 {
		maxPerChannel = 20
	}

	channels, err := s.JoinedChannels(ctx)
	if err != nil {
		return nil, err
	}

	// Slack timestamps are unix-seconds with usec fraction. Compose
	// the oldest cutoff as `<sec>.000000` so the API treats it
	// canonically.
	oldestFloat := float64(s.nowUnix() - int64(hours)*3600)

	var probe []goslack.Channel
	for _, ch := range channels {
		if isDirectMessage(ch) {
			probe = append(probe, ch) // non-DM channels handled by UnreadAll
		}
	}

	// Workers cap stays at 4 to match UnreadAll — same politeness budget.
	const workers = 4
	type result struct {
		cu  *ChannelUnread
		err error
	}
	jobs := make(chan goslack.Channel, len(probe))
	results := make(chan result, len(probe))
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ch := range jobs {
				if ctx.Err() != nil {
					continue // drain: the deadline is reported once, below
				}
				cu, err := s.recentActivity(ctx, ch, oldestFloat, maxPerChannel, reuse)
				results <- result{cu, err}
			}
		}()
	}
	for _, ch := range probe {
		jobs <- ch
	}
	close(jobs)
	wg.Wait()
	close(results)

	var out []*ChannelUnread
	for r := range results {
		if r.err != nil && (r.cu == nil || ctx.Err() == nil) {
			s.log.Warn("dm window fetch failed", "err", r.err)
			continue
		}
		if r.cu != nil && (len(r.cu.Messages) > 0 || len(r.cu.Replies) > 0) {
			out = append(out, r.cu)
		}
	}
	if reuse {
		s.log.Info("dm window", "dms", len(probe), "shared_pages", pagesFrom(ctx).lentCount())
	}
	// One conversation failing is tolerated; the deadline passing is not
	// a per-conversation failure — the caller must hold its cursor.
	return out, ctx.Err()
}

// dmHistorySince is the per-channel worker for RecentDMActivity. It
// pulls history newer than `oldest` and reuses fetchReplies so the
// thread-reply contract matches UnreadAll's output shape exactly.
func (s *UnreadService) recentActivity(ctx context.Context, ch goslack.Channel, oldestFloat float64, maxMessages int, reuse bool) (*ChannelUnread, error) {
	// Anchored at now, trimmed to the window locally. A page requested
	// with `oldest` is the one adjacent to `oldest` — the stale end of the
	// window — so a busy DM returned its oldest messages and dropped the
	// newest (ADR 111; this path carried the same defect).
	var page []goslack.Message
	var err error
	if reuse {
		// Ask for the page the unread pass reads for a DM, so one read
		// serves both phases (ADR 132); the call costs the same.
		read := func(limit int) ([]goslack.Message, error) { return s.newestPage(ctx, ch.ID, limit) }
		page, err = pagesFrom(ctx).load(ctx, ch.ID, maxMessages+threadParentHeadroom, read)
		page = head(page, maxMessages)
	} else {
		page, err = s.newestPage(ctx, ch.ID, maxMessages)
	}
	if err != nil {
		return nil, fmt.Errorf("conversations.history (recent activity): %w", err)
	}

	cu := &ChannelUnread{Channel: ch, LastRead: ch.LastRead}
	for _, msg := range page {
		if ts, perr := strconv.ParseFloat(msg.Timestamp, 64); perr == nil && ts <= oldestFloat {
			continue
		}
		cu.Messages = append(cu.Messages, msg)
	}
	if err := s.fetchReplies(ctx, ch.ID, oldestFloat, cu.Messages, cu); err != nil {
		s.log.Warn("fetch thread replies failed", "channel", ch.ID, "err", err)
	}
	return cu, ctx.Err()
}

// PriorityActivity returns the recent activity of the operator's priority
// channels since oldestFloat, regardless of last_read, each marked
// Priority. refs are channel names or IDs ("#" optional). A ref that
// matches no joined conversation is returned in missing rather than
// dropped, so a typo or a lost membership is reported instead of making a
// priority channel silently vanish from the sweep (ADR 112).
func (s *UnreadService) PriorityActivity(ctx context.Context, refs []string, oldestFloat float64, maxPerChannel int) (out []*ChannelUnread, missing []string, err error) {
	if !s.Enabled() {
		return nil, nil, ErrNoUserToken
	}
	if len(refs) == 0 {
		return nil, nil, nil
	}
	if maxPerChannel <= 0 {
		maxPerChannel = 20
	}
	channels, err := s.JoinedChannels(ctx)
	if err != nil {
		return nil, nil, err
	}
	byKey := make(map[string]goslack.Channel, len(channels)*2)
	for _, ch := range channels {
		byKey[strings.ToLower(ch.ID)] = ch
		if ch.Name != "" {
			byKey[strings.ToLower(ch.Name)] = ch
		}
	}
	seen := map[string]bool{}
	for _, ref := range refs {
		key := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ref), "#"))
		if key == "" {
			continue
		}
		ch, ok := byKey[key]
		if !ok {
			missing = append(missing, ref)
			continue
		}
		if seen[ch.ID] {
			continue
		}
		seen[ch.ID] = true
		// last_read is not on the users.conversations listing; it is what
		// lets the renderer say "read" for a channel the operator has
		// already opened. Best-effort — without it the entry still shows.
		if ch.LastRead == "" && s.channels != nil {
			if info, ierr := s.channels.Info(ctx, ch.ID); ierr == nil && info != nil {
				ch.LastRead = info.LastRead
			}
		}
		if ctx.Err() != nil {
			break
		}
		cu, herr := s.recentActivity(ctx, ch, oldestFloat, maxPerChannel, false)
		if herr != nil {
			if ctx.Err() != nil {
				break // a deadline cut, not a missing channel
			}
			s.log.Warn("priority channel fetch failed", "channel", ch.ID, "err", herr)
			missing = append(missing, ref+" (fetch failed)")
			continue
		}
		cu.Priority = true
		out = append(out, cu)
	}
	return out, missing, ctx.Err()
}

// nowUnix is a seam for tests — overridden via a package-level var
// when deterministic time is needed.
var nowUnixFn = func() int64 { return time.Now().Unix() }

func (s *UnreadService) nowUnix() int64 { return nowUnixFn() }

// isDirectMessage decides whether a goslack.Channel represents a
// 1:1 DM or multi-party DM. Slack's `users.conversations` *should*
// populate IsIM / IsMpIM correctly for every member-side DM, but in
// practice the booleans go missing for channels whose state is
// stale on the listing side (typical with read-state-only-outgoing
// DMs). Falling back to the channel ID prefix preserves the
// invariant that any user-token DM is detected:
//
//   - `D…` — direct message (1:1)
//   - `G…` whose name starts with `mpdm-` — multi-party DM
//
// Plain `G…` channels with non-mpdm names are private group
// channels, not DMs, so they intentionally do NOT match.
func isDirectMessage(ch goslack.Channel) bool {
	return IsDirectMessage(ch)
}

// IsDirectMessage is the exported form of the DM detector, for callers
// outside this package (e.g. the digest ranker, which gives DMs a
// priority tier so they survive the max_chars cap ahead of log/git
// feeds). Detection logic — flags first, channel-ID prefix as the
// fallback for stale-listing DMs — is documented on the unexported
// wrapper above.
func IsDirectMessage(ch goslack.Channel) bool {
	if ch.IsIM || ch.IsMpIM {
		return true
	}
	if strings.HasPrefix(ch.ID, "D") {
		return true
	}
	if strings.HasPrefix(ch.ID, "G") && strings.HasPrefix(ch.Name, "mpdm-") {
		return true
	}
	return false
}

// UnreadThreadMentions catches mentions in thread replies whose parent
// is already read — `fetchReplies` only iterates new top-level messages,
// so a reply tagging the operator in an old thread never enters the
// unread sweep. This method backstops that gap using Slack's own
// `search.messages to:me` index, which DOES catch the reply.
//
// Returns one `*ChannelUnread` per affected channel with the mentioning
// search hits attached. Caller is responsible for merging into the
// regular `UnreadAll` result. `hours <= 0` is a no-op.
func (s *UnreadService) UnreadThreadMentions(ctx context.Context, hours int) ([]*ChannelUnread, error) {
	if !s.Enabled() {
		return nil, ErrNoUserToken
	}
	if hours <= 0 || s.search == nil {
		return nil, nil
	}

	after := s.nowUnix() - int64(hours)*3600
	afterDate := time.Unix(after, 0).Format("2006-01-02")

	// `to:me` is DM-only (see MentionQueries), so on its own it never
	// returned the case this method exists to catch: a reply tagging the
	// operator in an already-read CHANNEL thread. The handle query is
	// what surfaces those; both run and their hits are deduped here.
	selfID, _ := s.Self(ctx)
	handle, _ := s.SelfHandle(ctx)

	// The mention queries and the operator's own posts are independent
	// searches; they run together instead of one after another (ADR 131).
	// Hits are merged in query order, so the result does not depend on
	// which search answered first.
	queries := MentionQueries(handle, afterDate)
	hits := make([][]goslack.SearchMessage, len(queries))
	errs := make([]error, len(queries))
	var (
		wg       sync.WaitGroup
		answered map[string]float64
		ownTop   map[string]string
		aerr     error
	)
	for i, query := range queries {
		wg.Add(1)
		go func(i int, query string) {
			defer wg.Done()
			hits[i], errs[i] = s.search.Messages(ctx, query, 100)
		}(i, query)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		// A mention the operator has since answered in the same thread is
		// not pending. Best-effort: without the operator's own posts every
		// mention is shown, as before.
		answered, ownTop, aerr = s.lastOwnPosts(ctx, afterDate, selfID)
	}()
	wg.Wait()

	var matches []goslack.SearchMessage
	seen := make(map[string]struct{})
	for i := range queries {
		if errs[i] != nil {
			return nil, fmt.Errorf("search mentions: %w", errs[i])
		}
		for _, m := range hits[i] {
			key := m.Channel.ID + "|" + m.Timestamp
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			matches = append(matches, m)
		}
	}

	if aerr != nil {
		s.log.Warn("thread mentions: own replies lookup failed; showing every mention", "err", aerr)
	}

	byChannel := make(map[string]*ChannelUnread)
	for _, m := range matches {
		if m.Channel.ID == "" {
			continue
		}
		if answeredLater(answered, m) {
			continue
		}
		// The handle query also matches the operator's own messages —
		// their handle rides along on everything they post — and one of
		// those is not a mention of them.
		if selfID != "" && m.User == selfID {
			continue
		}
		// Filter to the actual time window — Slack's `after:` is
		// strictly date-granular, so messages from earlier in the
		// same day could leak in. Drop anything that predates our
		// hour-precise cutoff.
		ts, _ := strconv.ParseFloat(m.Timestamp, 64)
		if int64(ts) < after {
			continue
		}
		cu, ok := byChannel[m.Channel.ID]
		if !ok {
			cu = &ChannelUnread{}
			cu.Channel.ID = m.Channel.ID
			cu.Channel.Name = m.Channel.Name
			byChannel[m.Channel.ID] = cu
		}
		msg := searchHitToMessage(m)
		if follow := followUpAfter(ownTop, m.Channel.ID, msg); follow != "" {
			if cu.FollowUps == nil {
				cu.FollowUps = make(map[string]string)
			}
			cu.FollowUps[msg.Timestamp] = follow
		}
		// Decide whether to attach as a top-level message or as a
		// reply under its parent's ts. Replies go under Replies[ts]
		// so ChannelMentions traverses them via the same loop it
		// uses for regular thread replies.
		if msg.ThreadTimestamp != "" && msg.ThreadTimestamp != msg.Timestamp {
			if cu.Replies == nil {
				cu.Replies = make(map[string][]goslack.Message)
			}
			cu.Replies[msg.ThreadTimestamp] = append(cu.Replies[msg.ThreadTimestamp], msg)
		} else {
			cu.Messages = append(cu.Messages, msg)
		}
	}

	out := make([]*ChannelUnread, 0, len(byChannel))
	for _, cu := range byChannel {
		out = append(out, cu)
	}
	return out, nil
}

// lastOwnPosts maps every thread the operator posted in since afterDate
// (YYYY-MM-DD), keyed "channel|thread root", to the time of their newest
// post there. A top-level post is the root of its own thread. ADR 126.
//
// It also returns, per channel, the operator's newest top-level post
// (not a thread reply) as its Slack ts — what followUpAfter compares a
// top-level mention against (ADR 127).
func (s *UnreadService) lastOwnPosts(ctx context.Context, afterDate, selfID string) (map[string]float64, map[string]string, error) {
	hits, err := s.search.Messages(ctx, "from:me after:"+afterDate, 100)
	if err != nil {
		return nil, nil, fmt.Errorf("search from:me: %w", err)
	}
	return newestPostPerThread(hits, selfID), newestTopLevelPost(hits, selfID), nil
}

// newestTopLevelPost maps each channel to the ts of selfID's newest
// top-level post there. Thread replies do not count: they answer their
// own thread, which newestPostPerThread already covers. Pure.
func newestTopLevelPost(hits []goslack.SearchMessage, selfID string) map[string]string {
	out := make(map[string]string)
	if selfID == "" {
		return out
	}
	best := make(map[string]float64)
	for _, h := range hits {
		if h.User != selfID || h.Channel.ID == "" {
			continue
		}
		if m := searchHitToMessage(h); m.ThreadTimestamp != "" && m.ThreadTimestamp != m.Timestamp {
			continue
		}
		ts, err := strconv.ParseFloat(h.Timestamp, 64)
		if err != nil {
			continue
		}
		if ts > best[h.Channel.ID] {
			best[h.Channel.ID], out[h.Channel.ID] = ts, h.Timestamp
		}
	}
	return out
}

// followUpAfter returns the operator's newest top-level post in channel
// when it is newer than the top-level mention msg, else "". A reply is
// never followed up this way — its thread is the place to answer. Pure.
func followUpAfter(ownTop map[string]string, channel string, msg goslack.Message) string {
	if msg.ThreadTimestamp != "" && msg.ThreadTimestamp != msg.Timestamp {
		return ""
	}
	own, ok := ownTop[channel]
	if !ok {
		return ""
	}
	o, err1 := strconv.ParseFloat(own, 64)
	m, err2 := strconv.ParseFloat(msg.Timestamp, 64)
	if err1 != nil || err2 != nil || o <= m {
		return ""
	}
	return own
}

// newestPostPerThread keys each of selfID's hits by channel and thread
// root and keeps the newest time per key. Another author's hit never
// counts, whatever the search returned; with no selfID nothing does. Pure.
func newestPostPerThread(hits []goslack.SearchMessage, selfID string) map[string]float64 {
	out := make(map[string]float64)
	if selfID == "" {
		return out
	}
	for _, h := range hits {
		ts, err := strconv.ParseFloat(h.Timestamp, 64)
		if err != nil || h.Channel.ID == "" || h.User != selfID {
			continue
		}
		key := h.Channel.ID + "|" + threadRoot(searchHitToMessage(h))
		if ts > out[key] {
			out[key] = ts
		}
	}
	return out
}

// answeredLater reports whether the operator posted in the mention's
// thread after the mention. Pure.
func answeredLater(lastOwn map[string]float64, m goslack.SearchMessage) bool {
	if len(lastOwn) == 0 {
		return false
	}
	ts, err := strconv.ParseFloat(m.Timestamp, 64)
	if err != nil {
		return false
	}
	return lastOwn[m.Channel.ID+"|"+threadRoot(searchHitToMessage(m))] > ts
}

// threadRoot is the ts of the thread a message belongs to: its parent's
// for a reply, its own otherwise. Pure.
func threadRoot(m goslack.Message) string {
	if m.ThreadTimestamp != "" {
		return m.ThreadTimestamp
	}
	return m.Timestamp
}

// UnreadOwnThreads catches the OTHER blind spot UnreadThreadMentions
// doesn't: replies in a thread the operator STARTED or already replied
// in, where the new replies do NOT @-mention them. Slack auto-follows
// such threads (they show in the "Threads" view) but never marks the
// channel unread, and `fetchReplies` skips them because the parent is
// already read — so a colleague answering your own request is silently
// missed. `to:me` can't see it (no mention); this uses `from:me` to
// discover the threads you're active in, then fetches each thread and
// surfaces replies newer than your last message in it. `hours <= 0` (or
// no search backend) is a no-op.
func (s *UnreadService) UnreadOwnThreads(ctx context.Context, hours int) ([]*ChannelUnread, error) {
	if !s.Enabled() {
		return nil, ErrNoUserToken
	}
	if hours <= 0 || s.search == nil {
		return nil, nil
	}
	selfID, err := s.Self(ctx)
	if err != nil || selfID == "" {
		// Without our own id we can't tell our messages from others', so
		// we can't compute "newer than mine". Degrade to no-op rather
		// than guess.
		return nil, err
	}

	after := s.nowUnix() - int64(hours)*3600
	afterDate := time.Unix(after, 0).Format("2006-01-02")
	matches, err := s.search.Messages(ctx, "from:me after:"+afterDate, 100)
	if err != nil {
		return nil, fmt.Errorf("search from:me: %w", err)
	}

	// Discover the unique (channel, thread-root) threads we're active in.
	// A hit that is a reply carries thread_ts (parsed from its permalink);
	// a hit that is a parent we authored has none, so the root is its ts.
	type threadKey struct{ channelID, root string }
	roots := make(map[threadKey]string) // key -> channel name
	for _, m := range matches {
		if m.Channel.ID == "" {
			continue
		}
		if ts, _ := strconv.ParseFloat(m.Timestamp, 64); int64(ts) < after {
			continue
		}
		hit := searchHitToMessage(m)
		root := hit.ThreadTimestamp
		if root == "" {
			root = hit.Timestamp
		}
		roots[threadKey{m.Channel.ID, root}] = m.Channel.Name
	}

	// Fetch the threads with a small worker pool: one conversations.replies
	// per thread used to run back to back (ADR 131). Four workers matches
	// the unread pass — the same Tier 3 method, the same politeness budget.
	keys := make([]threadKey, 0, len(roots))
	for k := range roots {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].channelID != keys[j].channelID {
			return keys[i].channelID < keys[j].channelID
		}
		return keys[i].root < keys[j].root
	})

	type fetched struct {
		k      threadKey
		unseen []goslack.Message
	}
	const workers = 4
	jobs := make(chan threadKey, len(keys))
	results := make(chan fetched, len(keys))
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := range jobs {
				if ctx.Err() != nil {
					continue // drain: the deadline is reported once, below
				}
				var thread []goslack.Message
				rerr := ratelimit.Do(ctx, s.log, 0, func() error {
					r, _, _, e := s.api.GetConversationRepliesContext(ctx, &goslack.GetConversationRepliesParameters{
						ChannelID: k.channelID,
						Timestamp: k.root,
						Limit:     100,
					})
					if e != nil {
						return e
					}
					thread = r
					return nil
				})
				if rerr != nil {
					// Best-effort: a single unreadable thread shouldn't sink
					// the backstop. The deadline passing is not that (ADR 125).
					if ctx.Err() == nil {
						s.log.Warn("own-thread replies fetch failed", "channel", k.channelID, "thread", k.root, "err", rerr)
					}
					continue
				}
				if unseen := unseenAfterMine(thread, selfID); len(unseen) > 0 {
					results <- fetched{k, unseen}
				}
			}
		}()
	}
	for _, k := range keys {
		jobs <- k
	}
	close(jobs)
	wg.Wait()
	close(results)

	byChannel := make(map[string]*ChannelUnread)
	var got []fetched
	for r := range results {
		got = append(got, r)
	}
	// Workers finish in any order; merge in key order so the replies of a
	// channel always come out the same way.
	sort.Slice(got, func(i, j int) bool {
		if got[i].k.channelID != got[j].k.channelID {
			return got[i].k.channelID < got[j].k.channelID
		}
		return got[i].k.root < got[j].k.root
	})
	for _, r := range got {
		k := r.k
		cu, ok := byChannel[k.channelID]
		if !ok {
			cu = &ChannelUnread{}
			cu.Channel.ID = k.channelID
			cu.Channel.Name = roots[k]
			byChannel[k.channelID] = cu
		}
		if cu.Replies == nil {
			cu.Replies = make(map[string][]goslack.Message)
		}
		cu.Replies[k.root] = append(cu.Replies[k.root], r.unseen...)
		if cu.OwnThreads == nil {
			cu.OwnThreads = make(map[string]bool)
		}
		cu.OwnThreads[k.root] = true
	}

	out := make([]*ChannelUnread, 0, len(byChannel))
	for _, cu := range byChannel {
		out = append(out, cu)
	}
	return out, ctx.Err()
}

// unseenAfterMine returns the messages in a thread that were authored by
// someone OTHER than selfID and posted after the operator's own most
// recent message in that thread — i.e. replies that arrived since the
// operator last participated. Returns nil when the operator has no
// message in the thread (they aren't actually a participant, so nothing
// is "theirs to have missed"). Pure, for unit testing without a live
// conversations.replies call.
func unseenAfterMine(thread []goslack.Message, selfID string) []goslack.Message {
	var myLatest float64
	for _, m := range thread {
		if m.User != selfID {
			continue
		}
		if ts, _ := strconv.ParseFloat(m.Timestamp, 64); ts > myLatest {
			myLatest = ts
		}
	}
	if myLatest == 0 {
		return nil
	}
	var out []goslack.Message
	for _, m := range thread {
		if m.User == selfID {
			continue
		}
		if ts, _ := strconv.ParseFloat(m.Timestamp, 64); ts > myLatest {
			out = append(out, m)
		}
	}
	return out
}

// searchHitToMessage adapts a SearchMessage (the shape returned by
// search.messages) to the Message shape the rest of the digest
// pipeline expects. We only fill the fields downstream renderers and
// mention-detection actually read.
func searchHitToMessage(h goslack.SearchMessage) goslack.Message {
	m := goslack.Message{}
	m.Msg.User = h.User
	m.Msg.Username = h.Username
	m.Msg.Text = h.Text
	m.Msg.Timestamp = h.Timestamp
	m.Msg.Permalink = h.Permalink
	// Slack permalinks for thread replies include `?thread_ts=...`;
	// parse it back to populate ThreadTimestamp so downstream code
	// (ChannelMentions, rendering) treats this hit as a reply.
	if i := indexThreadTS(h.Permalink); i >= 0 {
		rest := h.Permalink[i+len("thread_ts="):]
		if amp := indexAmp(rest); amp >= 0 {
			m.Msg.ThreadTimestamp = rest[:amp]
		} else {
			m.Msg.ThreadTimestamp = rest
		}
	}
	return m
}

func indexThreadTS(s string) int {
	for i := 0; i+10 <= len(s); i++ {
		if s[i:i+10] == "thread_ts=" {
			return i
		}
	}
	return -1
}

func indexAmp(s string) int {
	for i, r := range s {
		if r == '&' {
			return i
		}
	}
	return -1
}

// MarkRead marks the channel as read up to the given timestamp.
func (s *UnreadService) MarkRead(ctx context.Context, channelID, ts string) error {
	if !s.Enabled() {
		return ErrNoUserToken
	}
	return ratelimit.Do(ctx, s.log, 0, func() error {
		return s.api.MarkConversationContext(ctx, channelID, ts)
	})
}

// ParticipationChannels returns the distinct channels and DMs the
// operator actually posted in during the window, newest activity first.
//
// This is the selection primitive for an export: "channels I work in" is
// not "channels I joined" (which includes dozens of read-only feeds) and
// not "channels with unread" (which is about what arrived, not about
// where the operator acts). A `from:me` search answers it directly.
func (s *UnreadService) ParticipationChannels(ctx context.Context, hours int) ([]goslack.Channel, error) {
	if !s.Enabled() {
		return nil, ErrNoUserToken
	}
	if hours <= 0 || s.search == nil {
		return nil, nil
	}
	after := s.nowUnix() - int64(hours)*3600
	afterDate := time.Unix(after, 0).Format("2006-01-02")
	matches, err := s.search.Messages(ctx, "from:me after:"+afterDate, 200)
	if err != nil {
		return nil, fmt.Errorf("search from:me: %w", err)
	}

	seen := make(map[string]struct{}, len(matches))
	var out []goslack.Channel
	for _, m := range matches {
		if m.Channel.ID == "" {
			continue
		}
		// search's `after:` is day-granular, so re-filter to the exact
		// window the caller asked for.
		if ts, _ := strconv.ParseFloat(m.Timestamp, 64); int64(ts) < after {
			continue
		}
		if _, dup := seen[m.Channel.ID]; dup {
			continue
		}
		seen[m.Channel.ID] = struct{}{}
		ch := goslack.Channel{}
		ch.ID = m.Channel.ID
		ch.Name = m.Channel.Name
		out = append(out, ch)
	}
	return out, nil
}

// filterByCounts keeps the conversations client.counts reports as having
// unread messages, plus any it does not list (read as before). On any
// error the full list is returned unchanged. A conversation it drops is
// not read at all, so new replies in its already-read threads are left to
// the thread-mention and own-thread backstops.
func (s *UnreadService) filterByCounts(ctx context.Context, channels []goslack.Channel, rep *CountsReport) []goslack.Channel {
	if rep == nil {
		rep = &CountsReport{}
	}
	rep.Channels = len(channels)
	if s.counts == nil {
		rep.Err = "client.counts not available"
		return channels
	}
	t0 := time.Now()
	counts, err := s.counts(ctx)
	rep.Took = time.Since(t0)
	if err != nil {
		rep.Err = err.Error()
		s.log.Warn("client.counts failed; reading every conversation", "err", err)
		return channels
	}
	rep.Used = true
	kept := channels[:0:0]
	for _, ch := range channels {
		c, listed := counts[ch.ID]
		switch {
		case !listed:
			rep.Unlisted++
			kept = append(kept, ch)
		case c.HasUnreads || c.MentionCount > 0:
			kept = append(kept, ch)
		default:
			rep.Skipped++
		}
	}
	return kept
}
