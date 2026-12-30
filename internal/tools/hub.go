// Package tools wires MCP tool handlers to the Slack service layer.
//
// The package exports a single entry-point — Hub — which owns the
// shared dependencies (Slack client, config, structured logger) and
// hangs every register* method off itself. This replaces an earlier
// service-locator pattern (`Deps` struct threaded through free
// functions) and gives every handler a uniform place to attach
// cross-cutting middleware (timing, panic recovery, structured
// logging) via wrap().
package tools

import (
	"log/slog"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/velesnitski/slk-mcp/internal/config"
	"github.com/velesnitski/slk-mcp/internal/slack"
)

// Hub bundles the dependencies every tool handler reads from.
// Construct with NewHub; consumers should treat it as immutable once
// returned.
//
// Multi-workspace model: `client` and `cfg` always point at the PRIMARY
// workspace (registry[0]), so every existing handler that reads h.client
// / h.cfg keeps targeting the primary with zero changes. `registry`
// holds all workspaces; the digest tools loop over it, and withClient
// produces a shallow Hub copy retargeted at a non-primary workspace.
type Hub struct {
	client   *slack.Client
	cfg      *config.Config
	log      *slog.Logger
	registry []slack.Workspace
}

// NewHub builds a Hub around a single already-constructed client. The
// registry collapses to that one client (labelled from the config's
// primary workspace), so single-workspace callers and existing tests
// need no changes. main.go owns the lifecycle of the dependencies — Hub
// never closes the client or the logger.
func NewHub(client *slack.Client, cfg *config.Config, log *slog.Logger) *Hub {
	return &Hub{
		client:   client,
		cfg:      cfg,
		log:      log,
		registry: []slack.Workspace{{Name: primaryWorkspaceName(cfg), Client: client}},
	}
}

// NewHubWithRegistry builds a Hub serving every workspace in the
// registry. registry[0] is the primary and becomes h.client; cfg is the
// shared (primary) config carrying the global scalars. Panics on an
// empty registry — that is a programming error (NewRegistry always
// returns at least one workspace for a validated config).
func NewHubWithRegistry(registry []slack.Workspace, cfg *config.Config, log *slog.Logger) *Hub {
	if len(registry) == 0 {
		panic("tools.NewHubWithRegistry: empty registry")
	}
	return &Hub{
		client:   registry[0].Client,
		cfg:      cfg,
		log:      log,
		registry: registry,
	}
}

// primaryWorkspaceName returns the label for workspace[0], defaulting to
// "primary" when no workspaces are configured (hand-built test configs).
func primaryWorkspaceName(cfg *config.Config) string {
	if len(cfg.Workspaces) > 0 && cfg.Workspaces[0].Name != "" {
		return cfg.Workspaces[0].Name
	}
	return "primary"
}

// Workspaces returns the registry (primary first). Read-only.
func (h *Hub) Workspaces() []slack.Workspace { return h.registry }

// multiWorkspace reports whether more than one workspace is served, which
// is what flips digest output into labelled per-workspace sections.
func (h *Hub) multiWorkspace() bool { return len(h.registry) > 1 }

// withClient returns a shallow copy of the Hub retargeted at ws. Because
// every Hub accessor and helper reads h.client / h.cfg, swapping both
// (cfg comes from the client it was built with) makes the entire handler
// surface operate against that workspace with no per-call plumbing. The
// copy shares log and registry; nothing is mutated, so it is safe to use
// concurrently with the parent.
func (h *Hub) withClient(c *slack.Client) *Hub {
	cp := *h
	cp.client = c
	cp.cfg = c.Config()
	return &cp
}

// workspaceTargets resolves the `workspace` tool argument into the set of
// workspaces a digest should cover. An empty name means "all workspaces".
// A non-empty name is matched case-insensitively against the labels; an
// unknown name returns a nil slice so the handler can report it.
func (h *Hub) workspaceTargets(name string) []slack.Workspace {
	name = strings.TrimSpace(name)
	if name == "" {
		return h.registry
	}
	for _, ws := range h.registry {
		if strings.EqualFold(ws.Name, name) {
			return []slack.Workspace{ws}
		}
	}
	return nil
}

// workspaceTarget resolves the `workspace` argument for a SINGLE-target
// tool — every write (post_message, add_reaction, archive/unarchive) and
// the reads that address one channel (get_channel_info). An empty name
// defaults to the primary (registry[0]) so existing single-workspace
// callers are unaffected and behaviour stays backward-compatible. A
// non-empty name is matched case-insensitively against the configured
// labels; no match returns nil so the handler can report it via
// unknownWorkspaceMsg. This is the write-side twin of workspaceTargets,
// which fans a read out across every workspace when the arg is empty —
// the asymmetry is deliberate: you sweep all inboxes, but you post to one.
func (h *Hub) workspaceTarget(name string) *slack.Workspace {
	name = strings.TrimSpace(name)
	if name == "" {
		return &h.registry[0]
	}
	for i := range h.registry {
		if strings.EqualFold(h.registry[i].Name, name) {
			return &h.registry[i]
		}
	}
	return nil
}

// scopedWorkspace is the one true spelling of the single-target
// scoping sequence (workspaceTarget → unknown-label check → withClient)
// that every single-target handler performs. Empty name scopes to the
// primary. errRes is non-nil — and ready to hand straight back — exactly
// when the label matches no configured workspace. Handlers needing the
// raw *slack.Workspace (none today) can still use workspaceTarget.
func (h *Hub) scopedWorkspace(name string) (scoped *Hub, wsName string, errRes *mcp.CallToolResult) {
	ws := h.workspaceTarget(name)
	if ws == nil {
		return nil, "", mcp.NewToolResultError(unknownWorkspaceMsg(name, h.workspaceNames()))
	}
	return h.withClient(ws.Client), ws.Name, nil
}

// resolveMessageRef fills (channel, ts) from a Slack permalink under
// the shared contract: explicit arguments win, the permalink only
// fills what the caller left empty. useThreadTS selects the thread
// root (get_thread) over the message's own ts (mark_read, audio) and
// also names the field in error messages. delete_message and edit_message
// deliberately do NOT use this helper — there the permalink overrides explicit
// args and short-circuits name resolution (see resolveOwnMessage).
func resolveMessageRef(permalink, channel, ts string, useThreadTS bool) (string, string, *mcp.CallToolResult) {
	if strings.TrimSpace(permalink) != "" {
		p, err := slack.ParseSlackPermalink(permalink)
		if err != nil {
			return "", "", mcp.NewToolResultError("permalink could not be parsed: " + err.Error())
		}
		if p != nil {
			if channel == "" {
				channel = p.ChannelID
			}
			if ts == "" {
				if useThreadTS {
					ts = p.ThreadTS
				} else {
					ts = p.TS
				}
			}
		}
	}
	tsField := "timestamp"
	if useThreadTS {
		tsField = "thread_ts"
	}
	if channel == "" {
		return "", "", mcp.NewToolResultError("channel is required (or pass a permalink)")
	}
	if ts == "" {
		return "", "", mcp.NewToolResultError(tsField + " is required (or pass a permalink)")
	}
	return channel, ts, nil
}

// wsLabel returns " [name]" for a multi-workspace Hub and "" for a single
// one, so a write confirmation names the workspace only when it would
// otherwise be ambiguous — single-workspace output is left byte-identical
// to the pre-multi-workspace era.
func (h *Hub) wsLabel(name string) string {
	if h.multiWorkspace() {
		return " [" + name + "]"
	}
	return ""
}

// workspaceArg* are the shared `workspace` tool-arg descriptions, kept in
// one place so the fan-out (all) and single-target wordings don't drift.
const (
	workspaceArgAll    = "Limit to a single workspace by its configured label. Default: every configured workspace."
	workspaceArgSingle = "Target workspace by its configured label. Default: the primary workspace."
)

// workspaceNames returns the configured labels, primary first, for use in
// "unknown workspace" error messages.
func (h *Hub) workspaceNames() []string {
	names := make([]string, len(h.registry))
	for i, ws := range h.registry {
		names[i] = ws.Name
	}
	return names
}

// Client / Config / Log expose dependencies for the very rare caller
// that needs them outside the registration flow (currently: nothing —
// the accessors exist for future telemetry / test helpers without
// forcing fields back to exported).
func (h *Hub) Client() *slack.Client  { return h.client }
func (h *Hub) Config() *config.Config { return h.cfg }
func (h *Hub) Log() *slog.Logger      { return h.log }

// Users / Channels / Messages / Search / Unread surface the
// narrow service contracts from contracts.go.
//
// Today they return the concrete *slack.XService directly — the
// interface return type is the seam. New handler code SHOULD call
// these accessors instead of reaching into h.client.X so that future
// tests can substitute fakes (compose a wrapper Hub type that
// overrides the accessor) without touching the call site.
//
// Existing handlers that use h.client.X.Method() continue to work;
// migrating them is incremental, not blocking.
func (h *Hub) Users() UserClient          { return h.client.Users }
func (h *Hub) Channels() ChannelClient    { return h.client.Channels }
func (h *Hub) Messages() MessageClient    { return h.client.Messages }
func (h *Hub) Search() SearchClient       { return h.client.Search }
func (h *Hub) Unread() UnreadClient       { return h.client.Unread }
func (h *Hub) Lists() ListClient          { return h.client.Lists }
func (h *Hub) Status() StatusClient       { return h.client.Status }
func (h *Hub) DND() DNDClient             { return h.client.DND }
func (h *Hub) Scheduled() ScheduledClient { return h.client.Scheduled }
func (h *Hub) Canvas() CanvasClient       { return h.client.Canvas }
func (h *Hub) Groups() UserGroupClient    { return h.client.Groups }

// RegisterAll wires every tool category onto s. Order is not
// significant; tools register themselves conditionally based on
// config (read-only, disabled list, user-token availability).
func (h *Hub) RegisterAll(s *server.MCPServer) {
	h.registerActionTools(s)
	h.registerAudioTools(s)
	h.registerImageTools(s)
	h.registerCanvasTools(s)
	h.registerChannelTools(s)
	h.registerDigestTools(s)
	h.registerDocumentTools(s)
	h.registerExportTools(s)
	h.registerListTools(s)
	h.registerMessageTools(s)
	h.registerSearchTools(s)
	h.registerStatusTools(s)
	h.registerDNDTools(s)
	h.registerScheduledTools(s)
	h.registerThreadTools(s)
	h.registerToneTools(s)
	h.registerTranscribeTools(s)
	h.registerUnreadTools(s)
	h.registerUserTools(s)
	h.registerUserGroupTools(s)
	h.registerPrefsTools(s)
}

// toolDef is the table-driven shape used to register a tool with the
// MCP server through a single filter pipeline. Every migrated
// register* method builds a slice of toolDefs and hands them to
// (h *Hub).register — this centralises the IsDisabled / ReadOnly /
// RequiresUserToken checks that were previously duplicated inside
// every register function.
//
// First consumer: registerSearchTools (see search.go). Other
// register* methods migrate incrementally.
type toolDef struct {
	Name        string
	Description string
	Opts        []mcp.ToolOption
	// Writes flags tools that mutate Slack state. They are skipped
	// when SLACK_READ_ONLY is set.
	Writes bool
	// RequiresUserToken flags tools that depend on a user-scope OAuth
	// token (xoxp-…). They are skipped when only a bot token is
	// configured.
	RequiresUserToken bool
	Handle            server.ToolHandlerFunc
}

// register installs every def whose preconditions are satisfied. The
// filter order matters only for the resulting log line (we want
// "disabled because read-only" to be the first reason reported, not
// "disabled by env"). Currently no logging is emitted on skip — the
// log channel is kept clean — but the structure leaves a hook for
// future telemetry.
func (h *Hub) register(s *server.MCPServer, defs ...toolDef) {
	for _, t := range defs {
		if h.cfg.IsDisabled(t.Name) {
			continue
		}
		if t.Writes && h.cfg.ReadOnly {
			continue
		}
		if t.RequiresUserToken && !h.client.HasUserToken() {
			continue
		}
		opts := t.Opts
		if t.Description != "" {
			opts = append([]mcp.ToolOption{mcp.WithDescription(t.Description)}, opts...)
		}
		s.AddTool(mcp.NewTool(t.Name, opts...), h.wrap(t.Name, t.Handle))
	}
}

// wrap is the middleware seam. Today it's a pass-through; intended
// for future timing, panic recovery, or structured logging without
// touching individual handlers. Keep this function deliberately
// boring — non-obvious middleware behaviour is the kind of thing
// that ends up debugged in production at 3am.
//
// The `name` parameter is intentionally captured here even though
// the pass-through doesn't use it: future timing/logging middleware
// will key on it, and threading the name through register() now
// means the eventual upgrade is a one-file change.
func (h *Hub) wrap(name string, fn server.ToolHandlerFunc) server.ToolHandlerFunc {
	_ = name
	return fn
}

// permalinkArg reads the permalink argument, also under the names a caller
// reaches for first — "url" and "link". The arg was silently dropped when
// passed as "url", so the call failed with "pass a permalink" while one had
// in fact been passed (ADR 130).
func permalinkArg(req mcp.CallToolRequest) string {
	for _, key := range []string{"permalink", "url", "link"} {
		if v := strings.TrimSpace(req.GetString(key, "")); v != "" {
			return v
		}
	}
	return ""
}
