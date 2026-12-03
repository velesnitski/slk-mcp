package tools

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	goslack "github.com/slack-go/slack"
	"github.com/velesnitski/slk-mcp/internal/format"
	"github.com/velesnitski/slk-mcp/internal/slack"
)

// registerMessageTools wires get_message: one message, verbatim.
//
// Every other read surface truncates by design — the sweep previews at
// 280 chars, digests carry a max_chars budget — because they render MANY
// messages and one wall of text must not evict the rest (ADR 026). That
// leaves a gap: no way to read a single long post in full. This tool is
// the complement, and BECAUSE it renders exactly one message it applies
// no truncation at all.
func (h *Hub) registerMessageTools(s *server.MCPServer) {
	if h.cfg.IsDisabled("get_message") {
		return
	}
	s.AddTool(
		mcp.NewTool("get_message",
			mcp.WithDescription("Fetch ONE message verbatim — full text, no truncation — plus its metadata (author, time, edited flag, reactions with counts, attached files, thread position). Pass reactors=true to also list WHO reacted, per emoji and as one de-duplicated roster. Pass a permalink (preferred: the workspace is auto-detected from the link's host) or channel + ts. This is the drill-in for any '(+N chars)' preview in a digest or sweep."),
			mcp.WithString("permalink", mcp.Description("Slack permalink to the message. The host picks the workspace automatically; thread replies are resolved through their thread_ts.")),
			mcp.WithString("channel", mcp.Description("Channel name, @handle DM, or C.../D... id — only needed when no permalink is given")),
			mcp.WithString("ts", mcp.Description("Message timestamp (e.g. 1714000000.000123) — only needed when no permalink is given")),
			mcp.WithString("workspace", mcp.Description(workspaceArgSingle+" Overrides the permalink-host auto-detection.")),
			mcp.WithBoolean("reactors", mcp.Description("Also list the people behind each reaction, plus everyone who reacted at all, by name (default: false). Fills in user lists Slack cut short with one reactions.get call.")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			permalink := strings.TrimSpace(permalinkArg(req))
			channel := req.GetString("channel", "")
			ts := req.GetString("ts", "")
			wsArg := req.GetString("workspace", "")

			var parsed *slack.ParsedPermalink
			if permalink != "" {
				p, err := slack.ParseSlackPermalink(permalink)
				if err != nil {
					return mcp.NewToolResultError("permalink could not be parsed: " + err.Error()), nil
				}
				parsed = p
			}
			if parsed == nil && (channel == "" || ts == "") {
				return mcp.NewToolResultError("pass a permalink, or channel + ts"), nil
			}

			scoped, wsName, note, errRes := h.routeWorkspace(ctx, wsArg, permalink)
			if errRes != nil {
				return errRes, nil
			}

			var channelID, threadTS string
			if parsed != nil {
				channelID, ts, threadTS = parsed.ChannelID, parsed.TS, parsed.ThreadTS
			} else {
				id, err := scoped.resolveConversation(ctx, channel)
				if err != nil {
					return mcp.NewToolResultError(err.Error()), nil
				}
				channelID = id
			}

			msg, parent, err := scoped.fetchMessageWithParent(ctx, channelID, ts, threadTS)
			if err != nil {
				failed := mcp.NewToolResultError(err.Error())
				if !isNotFoundResult(failed) {
					return failed, nil
				}
				// Slack Connect: the link's host belongs to another
				// organisation, so try the other workspaces (ADR 114).
				found := false
				for _, ws := range h.hostFallbacks(ctx, wsArg, permalink, wsName) {
					cand := h.withClient(ws.Client)
					m, p, ferr := cand.fetchMessageWithParent(ctx, channelID, ts, threadTS)
					if ferr == nil {
						msg, parent, scoped, wsName, note = m, p, cand, ws.Name, "found via "+ws.Name+" — shared from another organisation"
						found = true
						break
					}
					if e := mcp.NewToolResultError(ferr.Error()); !isNotFoundResult(e) {
						return e, nil // this workspace sees it; its error is the real one
					}
				}
				if !found {
					return withRouteNote(failed, note), nil
				}
			}

			refs := scoped.resolveRefs(ctx, gatherForRefs(msg, parent))
			label := channelID
			if names := scoped.Channels().NamesForIDs(ctx, []string{channelID}); names[channelID] != "" {
				label = "#" + names[channelID]
			}
			body := renderFullMessage(*msg, parent, refs, wsName, label, note)
			if req.GetBool("reactors", false) && len(msg.Reactions) > 0 {
				body += "\n" + scoped.reactorsBlock(ctx, channelID, msg)
			}
			return mcp.NewToolResultText(body), nil
		},
	)
}

// routeWorkspace picks the workspace for a message lookup. An explicit
// label always wins; otherwise the permalink's host is matched against
// each workspace's own URL (from the cached auth.test), so a pasted
// link lands in the right workspace without the caller knowing which
// one that is. No match falls back to the primary — the channel lookup
// will then fail loudly rather than silently reading the wrong place.
func (h *Hub) routeWorkspace(ctx context.Context, wsArg, permalink string) (scoped *Hub, wsName, note string, errRes *mcp.CallToolResult) {
	if wsArg != "" || permalink == "" {
		s, n, e := h.scopedWorkspace(wsArg)
		return s, n, "", e
	}
	host := permalinkHost(permalink)
	if host == "" {
		s, n, e := h.scopedWorkspace("")
		return s, n, "", e
	}
	for _, ws := range h.Workspaces() {
		cand := h.withClient(ws.Client)
		turl, err := cand.Unread().TeamURL(ctx)
		if err != nil || turl == "" {
			continue // bot-only workspace: cannot self-identify, skip
		}
		if hostsEqual(host, turl) {
			note := ""
			if len(h.Workspaces()) > 1 {
				note = "workspace auto-detected from permalink"
			}
			return cand, ws.Name, note, nil
		}
	}
	s, n, e := h.scopedWorkspace("")
	if e != nil {
		return nil, "", "", e
	}
	return s, n, fmt.Sprintf("no configured workspace matches host %q — tried the primary", host), nil
}

// hostFallbacks lists the workspaces still worth trying after the primary
// failed to find what a permalink points at. ADR 110 routes by host, which
// assumes the link's host is the workspace that can read it. Slack Connect
// breaks that: a file or channel shared from another organisation keeps
// that organisation's host (other-org.slack.com) while only the member
// workspace's token can read it, so no host ever matches. When — and only
// when — routing fell back for want of a match, every other configured
// workspace is a candidate. An explicit workspace or a matched host
// returns nil: the caller already knows where to look. See ADR 114.
func (h *Hub) hostFallbacks(ctx context.Context, wsArg, permalink, tried string) []slack.Workspace {
	if wsArg != "" || permalink == "" || len(h.Workspaces()) < 2 {
		return nil
	}
	host := permalinkHost(permalink)
	if host == "" {
		return nil
	}
	for _, ws := range h.Workspaces() {
		turl, err := h.withClient(ws.Client).Unread().TeamURL(ctx)
		if err == nil && turl != "" && hostsEqual(host, turl) {
			return nil
		}
	}
	var out []slack.Workspace
	for _, ws := range h.Workspaces() {
		if ws.Name != tried {
			out = append(out, ws)
		}
	}
	return out
}

// isNotFoundResult reports whether a tool error means "this workspace
// cannot see the object" — the only failure worth retrying elsewhere. A
// rate limit or an auth error would fail the same way in every workspace.
func isNotFoundResult(res *mcp.CallToolResult) bool {
	if res == nil || !res.IsError {
		return false
	}
	for _, c := range res.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			t := tc.Text
			if strings.Contains(t, "not_found") || strings.Contains(t, "not_in_channel") ||
				strings.Contains(t, "not found") {
				return true
			}
		}
	}
	return false
}

// withRouteNote appends routeWorkspace's note to an error result, so a
// failure says which workspace was actually tried — in particular when no
// configured workspace owns the permalink's host and the call fell back to
// the primary. Success results are left alone: they already carry the
// workspace label, and the note there is noise.
func withRouteNote(res *mcp.CallToolResult, note string) *mcp.CallToolResult {
	if res == nil || !res.IsError || note == "" {
		return res
	}
	for i, c := range res.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			tc.Text += " (" + note + ")"
			res.Content[i] = tc
			return res
		}
	}
	return res
}

// fetchMessageWithParent fetches the target message and, when it is a
// thread reply, its parent for context. The permalink's thread_ts makes
// the reply case explicit, so the reply is looked up inside its own
// thread rather than guessed from channel history.
func (h *Hub) fetchMessageWithParent(ctx context.Context, channelID, ts, threadTS string) (*goslack.Message, *goslack.Message, error) {
	if threadTS != "" && threadTS != ts {
		replies, err := h.Messages().ThreadReplies(ctx, channelID, threadTS)
		if err != nil {
			return nil, nil, fmt.Errorf("thread lookup: %w", err)
		}
		var parent *goslack.Message
		for i := range replies {
			if replies[i].Timestamp == threadTS {
				parent = &replies[i]
			}
			if replies[i].Timestamp == ts {
				return &replies[i], parent, nil
			}
		}
		return nil, nil, fmt.Errorf("no reply at ts %s in thread %s", ts, threadTS)
	}
	msg, err := h.Messages().MessageAt(ctx, channelID, ts)
	if err != nil {
		return nil, nil, err
	}
	return msg, nil, nil
}

// gatherForRefs collects the messages whose mentions need resolving.
func gatherForRefs(msg, parent *goslack.Message) []goslack.Message {
	out := []goslack.Message{*msg}
	if parent != nil {
		out = append(out, *parent)
	}
	return out
}

// renderFullMessage renders one message verbatim with its metadata.
// Deliberately WITHOUT any length cap: this tool exists as the escape
// hatch from every other surface's truncation, so truncating here would
// recreate the very gap it closes. Pure.
func renderFullMessage(msg goslack.Message, parent *goslack.Message, refs map[string]string, wsName, channelLabel, note string) string {
	var b strings.Builder

	author := refs[msg.User]
	if author == "" {
		author = msg.User
	}
	if author == "" && msg.Username != "" {
		author = msg.Username // bot messages carry a username, not a user id
	}
	// Block-only app and workflow posts carry neither: the name lives in
	// bot_profile. Without this the header read "from:  at …".
	if author == "" && msg.BotProfile != nil && msg.BotProfile.Name != "" {
		author = msg.BotProfile.Name + " (bot)"
	}
	if author == "" && msg.BotID != "" {
		author = "bot " + msg.BotID
	}

	fmt.Fprintf(&b, "message in %s [%s]", channelLabel, wsName)
	if note != "" {
		fmt.Fprintf(&b, " (%s)", note)
	}
	b.WriteString("\n")

	when := format.ParseTS(msg.Timestamp)
	fmt.Fprintf(&b, "from: %s", author)
	if !when.IsZero() {
		fmt.Fprintf(&b, " at %s", when.Format("2006-01-02 15:04:05"))
	}
	if msg.Edited != nil {
		b.WriteString(" (edited)")
	}
	b.WriteString("\n")

	// Thread position: a reply shows its parent as one context line; a
	// parent that has replies says so, pointing at the tool that renders
	// them — this tool stays single-message on purpose.
	if parent != nil {
		pAuthor := refs[parent.User]
		if pAuthor == "" {
			pAuthor = parent.User
		}
		fmt.Fprintf(&b, "reply in thread of: [%s] %s\n", pAuthor, previewLine(format.RenderText(parent.Text, refs), 200))
	} else if msg.ReplyCount > 0 {
		fmt.Fprintf(&b, "thread parent: %d replies (use get_thread for the full thread)\n", msg.ReplyCount)
	}

	text := format.RenderText(msg.Text, refs)
	fmt.Fprintf(&b, "chars: %d\n\n%s\n", len([]rune(text)), text)

	// An empty `text` is not an empty message. Bot notices and forwarded
	// messages put everything in attachments, and reporting "chars: 0"
	// with nothing else told the reader the message was blank when the
	// digest of the very same message showed its content. Same payload,
	// two renderers, opposite answers — so this one reads it too.
	//
	// A shared message is expanded in full – text, fields, blocks – under
	// SharedPayloadBudget, whether or not the sharer added a comment: it
	// is the one place the reader can see it, and a forward from a private
	// conversation has no source link to follow instead (ADR 162).
	shared := format.HasShared(msg.Attachments)
	if strings.TrimSpace(text) == "" {
		payload := format.HiddenPayload(msg)
		if shared {
			payload = format.HiddenPayloadOwn(msg)
		}
		if payload != "" {
			fmt.Fprintf(&b, "payload: %s\n", payload)
		}
		if origin := format.ForwardedOrigin(msg); origin != "" {
			fmt.Fprintf(&b, "forwarded from a message at ts=%s — any file it carried belongs to that original, not to this one\n", origin)
		}
	}
	if shared {
		fmt.Fprintf(&b, "\n%s\n", format.ExpandShared(msg.Attachments, refs, format.SharedPayloadBudget))
	}

	if len(msg.Files) > 0 {
		b.WriteString("\nfiles:\n")
		for _, f := range msg.Files {
			name := f.Name
			if name == "" {
				name = f.ID
			}
			fmt.Fprintf(&b, "  - %s (%s, %d bytes)\n", name, f.Mimetype, f.Size)
		}
	}
	if len(msg.Reactions) > 0 {
		parts := make([]string, 0, len(msg.Reactions))
		for _, r := range msg.Reactions {
			parts = append(parts, fmt.Sprintf(":%s: ×%d", r.Name, r.Count))
		}
		b.WriteString("reactions: " + strings.Join(parts, "  ") + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// previewLine flattens a message to one line capped at n runes — used
// only for the PARENT context line, never for the target message. Pure.
func previewLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// permalinkHost extracts the lowercase host from a permalink. Pure.
func permalinkHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Host)
}

// hostsEqual compares a permalink host with a workspace base URL from
// auth.test (e.g. "https://team.slack.com/"). Pure.
func hostsEqual(host, teamURL string) bool {
	u, err := url.Parse(strings.TrimSpace(teamURL))
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(host, u.Host)
}

// reactorsBlock names who reacted to a message. History usually carries
// each reaction's users already; when any list is shorter than its count
// Slack truncated it, and reactions.get (full) fills it in. If that call
// fails, the partial lists are still shown, marked as partial. ADR 119.
func (h *Hub) reactorsBlock(ctx context.Context, channelID string, msg *goslack.Message) string {
	reactions := msg.Reactions
	note := ""
	if reactionsTruncated(reactions) {
		full, err := h.Messages().Reactions(ctx, channelID, msg.Timestamp)
		if err == nil && len(full) > 0 {
			reactions = full
		} else if err != nil {
			note = "partial — Slack listed fewer users than the counts and the full lookup failed: " + err.Error()
		}
	}
	var ids []string
	for _, r := range reactions {
		ids = append(ids, r.Users...)
	}
	return renderReactors(reactions, h.Users().NamesFor(ctx, ids), note)
}

// reactionsTruncated reports whether any reaction lists fewer users than
// its count. Pure.
func reactionsTruncated(reactions []goslack.ItemReaction) bool {
	for _, r := range reactions {
		if len(r.Users) < r.Count {
			return true
		}
	}
	return false
}

// renderReactors renders who reacted: one line per emoji, then everyone
// who reacted at all, de-duplicated and sorted, so "who did not react"
// is a set difference against a member list. Unresolved ids show as the
// raw id. Pure.
func renderReactors(reactions []goslack.ItemReaction, names map[string]string, note string) string {
	name := func(id string) string {
		if n := names[id]; n != "" {
			return n
		}
		return id
	}
	var b strings.Builder
	b.WriteString("reacted by:\n")
	seen := map[string]bool{}
	var all []string
	for _, r := range reactions {
		people := make([]string, 0, len(r.Users))
		for _, id := range r.Users {
			people = append(people, name(id))
			if !seen[id] {
				seen[id] = true
				all = append(all, name(id))
			}
		}
		line := fmt.Sprintf("  :%s: ×%d — %s", r.Name, r.Count, strings.Join(people, ", "))
		if missing := r.Count - len(r.Users); missing > 0 {
			line += fmt.Sprintf(" (+%d not listed)", missing)
		}
		b.WriteString(line + "\n")
	}
	sort.Strings(all)
	fmt.Fprintf(&b, "everyone who reacted (%d): %s", len(all), strings.Join(all, ", "))
	if note != "" {
		b.WriteString("\nnote: " + note)
	}
	return b.String()
}
