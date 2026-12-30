package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	goslack "github.com/slack-go/slack"
	"github.com/velesnitski/slk-mcp/internal/format"
)

// registerSearchTools is the pilot for the table-driven registration
// shape (see hub.go: toolDef / register / wrap). Other register*
// methods will migrate one at a time; this file is the reference for
// what the destination shape looks like.
func (h *Hub) registerSearchTools(s *server.MCPServer) {
	h.register(s,
		toolDef{
			Name:        "search_messages",
			Description: "Workspace search (Slack syntax: from:@user, in:#channel, has:link, before:/after:DATE). from: takes a handle, display name or real name (from:@\"Full Name\" for one with spaces) and is resolved to the person's user id; an ambiguous name is reported with its candidates. A hit whose words matched only a message shared into it shows that text on a ↪ line. Each hit includes thread_ts + permalink so callers can chain into get_thread. A hit is an ISOLATED message — pass with_context=true to inline the surrounding messages so it can be read in context (a `from:@user` search never shows the other side of the conversation).",
			Opts: []mcp.ToolOption{
				mcp.WithString("query", mcp.Required(), mcp.Description("Slack search query")),
				mcp.WithNumber("limit", mcp.Description("Max hits (default: 20)")),
				mcp.WithBoolean("full_text", mcp.Description("Disable the 200-char body truncation (default: false). Use when issue IDs or URLs sit at the end of the body.")),
				mcp.WithBoolean("with_context", mcp.Description("For each hit, inline a few messages before and after it from the same channel/DM (default: false). Use to interpret a hit in context — e.g. a `from:@user` search shows only that user's line, not the reply it answered.")),
				mcp.WithNumber("context_messages", mcp.Description("How many messages to inline on each side when with_context=true (default: 3)")),
				mcp.WithString("workspace", mcp.Description(workspaceArgSingle)),
			},
			Handle: h.handleSearchMessages,
		},
		toolDef{
			Name:        "find_decisions",
			Description: "Scan channels for messages that look like decisions (keywords + reactions).",
			Opts: []mcp.ToolOption{
				mcp.WithString("channels", mcp.Description("Comma-separated channel names; uses SLACK_CHANNELS if empty")),
				mcp.WithNumber("hours", mcp.Description("Lookback window (default: 72)")),
			},
			Handle: h.handleFindDecisions,
		},
	)
}

func (h *Hub) handleSearchMessages(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	q, err := req.RequireString("query")
	if err != nil {
		return mcp.NewToolResultError("query is required"), nil
	}
	scoped, _, errRes := h.scopedWorkspace(req.GetString("workspace", ""))
	if errRes != nil {
		return errRes, nil
	}
	limit := int(req.GetFloat("limit", 20))
	fullText := req.GetBool("full_text", false)
	withContext := req.GetBool("with_context", false)
	ctxN := int(req.GetFloat("context_messages", 3))

	// from:@Display Name → from:<@U…>: Slack's from: knows handles only
	// (ADR 162). The roster is read only when the query has such a filter.
	var notes []string
	if hasFromFilter(q) {
		if users, uerr := scoped.Users().List(ctx); uerr != nil {
			notes = append(notes, "from: names not resolved, the user list could not be read: "+uerr.Error())
		} else {
			q, notes = rewriteFromFilters(q, users)
		}
	}
	noteBlock := ""
	for _, n := range notes {
		noteBlock += "note: " + n + "\n"
	}

	matches, err := scoped.Search().Messages(ctx, q, limit)
	if err != nil {
		return mcp.NewToolResultError(noteBlock + err.Error()), nil
	}
	if len(matches) == 0 {
		return mcp.NewToolResultText(fmt.Sprintf("%sno hits for: %s%s", noteBlock, q, wordFormHint(q))), nil
	}

	var b strings.Builder
	b.WriteString(noteBlock)
	fmt.Fprintf(&b, "%d hits for: %s\n", len(matches), q)
	dmNames := scoped.Users().NamesFor(ctx, dmCounterparts(matches))
	shown := map[string]struct{}{}
	terms := searchTerms(q)
	excerptLimit := searchSharedExcerpt
	if fullText {
		excerptLimit = 0
	}
	for _, m := range matches {
		b.WriteString(format.SearchResultExt(m, fullText, dmNames))
		b.WriteByte('\n')
		// The searched words may sit only in a message shared into this
		// hit – from a conversation the reader cannot open. Show them,
		// labelled, from the hit itself: no extra API call (ADR 162).
		if sm := format.SharedMatch(m.Attachments, terms, dmNames, excerptLimit); sm != "" {
			b.WriteString("\t" + sm + "\n")
		}
		// Reuse the get_mentions context machinery: a search hit is one
		// isolated message, and interpreting it (especially a from:@user
		// hit) usually needs the surrounding turns — the failure mode this
		// closes is reading one side of a two-sided exchange.
		if withContext && m.Channel.ID != "" {
			before, after := scoped.fetchMentionContext(ctx, m.Channel.ID, m.Timestamp, ctxN)
			users := scoped.Users().NamesFor(ctx, append(collectUserIDs(before), collectUserIDs(after)...))
			writeContextLines(&b, "    ↳ ", before, users, m.Channel.ID, shown)
			writeContextLines(&b, "    ↪ ", after, users, m.Channel.ID, shown)
		}
	}
	return mcp.NewToolResultText(strings.TrimRight(b.String(), "\n")), nil
}

// searchSharedExcerpt caps, in runes, the excerpt of a shared message a
// search hit shows when the query matched it; full_text lifts the cap.
const searchSharedExcerpt = 300

// dmCounterparts collects the user IDs Slack parks in channel.name for
// DM hits, so they can be resolved to handles for the channel label.
func dmCounterparts(matches []goslack.SearchMessage) []string {
	seen := map[string]struct{}{}
	var ids []string
	for _, m := range matches {
		if !strings.HasPrefix(m.Channel.ID, "D") && !m.Channel.IsMPIM {
			continue
		}
		id := strings.TrimSpace(m.Channel.Name)
		if !strings.HasPrefix(id, "U") {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

func (h *Hub) handleFindDecisions(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	list, _, err := h.resolveTargetChannels(ctx, req.GetString("channels", ""))
	if err != nil {
		return mcp.NewToolResultError("auto-discover channels: " + err.Error()), nil
	}
	if len(list) == 0 {
		return mcp.NewToolResultError("no channels available — pass channels, set SLACK_CHANNELS, or join some channels"), nil
	}
	hours := int(req.GetFloat("hours", 72))
	oldest := time.Now().Add(-time.Duration(hours) * time.Hour)

	var decisions []string
	for _, ch := range list {
		channelID, err := h.Channels().ResolveID(ctx, ch)
		if err != nil {
			decisions = append(decisions, fmt.Sprintf("- #%s error: %v", ch, err))
			continue
		}
		msgs, err := recentHistory(ctx, h.Messages(), channelID, oldest, time.Time{}, h.cfg.MaxMessagesPerChannel)
		if err != nil {
			decisions = append(decisions, fmt.Sprintf("- #%s error: %v", ch, err))
			continue
		}
		users := h.resolveRefs(ctx, msgs)
		decisions = append(decisions, detectDecisions(h.cfg, ch, msgs, users, format.DecisionLine)...)
	}

	if len(decisions) == 0 {
		return mcp.NewToolResultText(fmt.Sprintf("no decisions found in last %dh", hours)), nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d decisions (last %dh)\n", len(decisions), hours)
	for _, d := range decisions {
		b.WriteString(d)
		b.WriteByte('\n')
	}
	return mcp.NewToolResultText(strings.TrimRight(b.String(), "\n")), nil
}

// Compile-time guard: server.ToolHandlerFunc is the contract the
// table seam carries. If mark3labs ever changes that signature the
// build breaks here, not deep inside a tool registration.
var (
	_ server.ToolHandlerFunc = (*Hub)(nil).handleSearchMessages
	_ server.ToolHandlerFunc = (*Hub)(nil).handleFindDecisions
)
