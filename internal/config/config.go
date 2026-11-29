// Package config loads slk-mcp configuration from environment variables.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/velesnitski/slk-mcp/internal/actions"
	"github.com/velesnitski/slk-mcp/internal/auth"
)

// Config is the loaded runtime configuration for slk-mcp.
//
// At least one of BotToken or UserToken is required.
//   - BotToken (xoxb-): acts as the bot identity; posts appear as the bot.
//   - UserToken (xoxp-): acts as the authenticated user; required for
//     unread/mentions/mark_read and for search.messages in modern apps.
//
// When both are set, BotToken is used for general reads and writes while
// UserToken is used for the personal-workflow tools. When only UserToken
// is set, it is used for everything (user tokens are a functional superset
// of bot tokens).
type Config struct {
	BotToken  string
	UserToken string

	Channels []string
	ReadOnly bool

	// PriorityChannels are conversations get_unread_summary always shows
	// for its window, whether or not the operator has already read them.
	// The sweep is last_read-based by design, so a channel the operator
	// keeps up with in the Slack client never appears in it — including
	// the ones where decisions get made. Names or IDs; a leading "#" is
	// ignored. Per workspace: SLACK_PRIORITY_CHANNELS for the primary,
	// "priority_channels" in each SLACK_WORKSPACES entry. ADR 112.
	PriorityChannels []string
	DisabledTools    map[string]struct{}
	DigestHours      int

	DecisionKeywords  []string
	DecisionReactions []string

	MaxMessagesPerChannel int
	CompactOutput         bool

	// SweepTimeoutSeconds bounds the fetch phases of get_unread_summary
	// and get_mentions (SLACK_SWEEP_TIMEOUT, default 100; 0 = no bound).
	// When it fires the tools return what they gathered and name what
	// they skipped; a workspace that did not finish keeps its incoming
	// delta cursor. The default stays under the 120 s after which an MCP
	// host typically moves a call to the background. ADR 121.
	SweepTimeoutSeconds int

	// SweepExclude lists workspace labels that get_unread_summary and
	// get_mentions skip when no `workspace` is given
	// (SLACK_SWEEP_EXCLUDE, comma-separated, case-insensitive). An
	// explicit `workspace` argument still reaches them. ADR 122.
	SweepExclude []string

	// AutodiscoverLimit caps the number of channels used when no channels
	// are passed and SLACK_CHANNELS is empty (the server falls back to the
	// channels the bot/user has joined).
	AutodiscoverLimit int

	// FFmpegBin / WhisperBin / WhisperModel configure the optional local
	// speech-to-text pipeline behind transcribe_audio. Empty values fall
	// back to PATH lookup ("ffmpeg", "whisper-cli") and the conventional
	// model location (~/.cache/whisper/ggml-small.bin). The pipeline is
	// host-provided: nothing here is a hard dependency of the server.
	FFmpegBin    string
	WhisperBin   string
	WhisperModel string

	// MeetingItemsCmd is a command (split on spaces, no shell) that prints
	// the operator's meeting commitments as JSON – wispr-mcp's
	// `run list_action_items owner=me format=json --json`, or anything
	// with the same item fields. get_my_actions appends since=<days>d.
	// Empty: meetings are not included. See ADR 141.
	MeetingItemsCmd string

	// VIPUsers are the people whose messages come first in
	// get_unread_summary and get_my_actions – names or handles, matched to
	// one person in each workspace. Slack's own VIP list has no public
	// API, so it is mirrored here. See ADR 142.
	VIPUsers []string

	// StarredChannels are conversations that come next after VIP ones in
	// get_unread_summary – names or IDs, one list for all workspaces. Slack
	// does not give its own starred list to apps (ADR 143).
	StarredChannels []string

	// DateOrder is how get_my_actions reads and prints numeric dates:
	// "dmy" (default; 12/3 is 12 March) or "mdy" (12/3 is December 3,
	// as in the US). SLACK_DATE_ORDER; "en-US" is accepted as "mdy".
	// Per workspace: "date_order" in a SLACK_WORKSPACES entry. ADR 152.
	DateOrder string

	// ClientID (SLACK_CLIENT_ID) is the Client ID of a Slack app created
	// from a sign-in manifest. With it and no user token, the operator signs
	// in through the browser and the token lives in the system credential
	// store (ADR 159). The primary workspace only.
	ClientID string

	// UserTokenSource supplies the live user token when signed in; set by
	// the entry points, never from the environment.
	UserTokenSource auth.TokenSource

	// AuthorDateOrder reads a message's numeric dates in its author's own
	// order when their Slack locale and time zone show it (default on;
	// SLACK_AUTHOR_DATE_ORDER=off reads every message in the workspace's
	// order). ADR 155.
	AuthorDateOrder bool

	// Locale (SLACK_LOCALE, e.g. "en-US") supplies defaults for DateOrder
	// and Clock12 when they are not set explicitly. ADR 154.
	Locale string

	// Clock12 prints times as "3:04 PM" instead of "15:04" (SLACK_CLOCK=12h,
	// or a 12-hour locale). One clock for all workspaces.
	Clock12  bool
	clockErr string

	// StateDir holds what slk-mcp keeps between runs: the VIP list and
	// starred conversations read from Slack (ADR 143). Default: the user
	// cache directory + "/slk-mcp"; SLACK_STATE_DIR overrides it, "off"
	// disables it. Empty in a hand-built Config, so tests never touch disk.
	StateDir string

	// APIURL redirects the Slack Web API to another base URL (must end
	// in "/"). It exists so handler tests can drive the whole stack —
	// tool handler down through the service layer and slack-go — against
	// an httptest server instead of a hand-built fake.
	//
	// Deliberately NOT bound to any environment variable and never set by
	// Load: a redirect here sends bearer tokens somewhere else, so the
	// only way to set it is to construct a Config in-process. A deployed
	// server therefore cannot be pointed at another host by its
	// environment. Mirrors the existing BaseURL overrides on the Lists
	// and Canvas services, which predate this field.
	APIURL string

	// Workspaces is the ordered list of Slack workspaces this server
	// serves. Workspaces[0] is the primary — its tokens mirror the
	// legacy BotToken/UserToken/Channels fields so every existing
	// single-workspace accessor keeps working unchanged.
	//
	// Load populates it from the legacy SLACK_TOKEN/SLACK_USER_TOKEN pair
	// (workspace[0]) plus the optional SLACK_WORKSPACES JSON array. A
	// workspace's human label lives in the JSON *value* ("name"), never
	// in an environment-variable key, so adding a workspace never
	// introduces a product-specific env key.
	Workspaces []WorkspaceConfig

	// workspacesErr records a SLACK_WORKSPACES parse failure. Load stays
	// error-free (its signature is value-only); Validate surfaces it.
	workspacesErr error
}

// WorkspaceConfig is one Slack workspace's credentials and optional
// channel scope. Tokens are workspace-scoped — a token minted in one
// workspace cannot read another — so multi-workspace support is
// fundamentally "one client per token set".
type WorkspaceConfig struct {
	// Name is a human label surfaced in merged digests (e.g. "[primary]").
	// It is cosmetic and never used as a lookup key for credentials.
	Name string

	BotToken         string
	UserToken        string
	Channels         []string
	PriorityChannels []string
	// DateOrder overrides Config.DateOrder for this workspace; empty
	// inherits it.
	DateOrder string
	// Locale supplies this workspace's DateOrder when date_order is empty.
	Locale string
}

// WorkspaceView pairs a workspace label with a fully-derived *Config
// whose token/channel fields are scoped to that workspace while every
// global scalar (read-only, disabled tools, digest hours, …) is shared
// with the parent. slack.NewRegistry builds one Client per view.
type WorkspaceView struct {
	Name string
	Cfg  *Config
}

// ErrMissingToken is returned when neither bot nor user token is configured.
var ErrMissingToken = errors.New(
	"one of SLACK_CLIENT_ID (Sign in with Slack), SLACK_USER_TOKEN (xoxp-...) or SLACK_TOKEN (xoxb-...) is required",
)

// Load reads configuration from environment variables.
// Validation is the caller's responsibility (use Validate).
func Load() *Config {
	c := &Config{
		BotToken:              os.Getenv("SLACK_TOKEN"),
		UserToken:             os.Getenv("SLACK_USER_TOKEN"),
		Channels:              parseCSV(os.Getenv("SLACK_CHANNELS")),
		PriorityChannels:      parseCSV(os.Getenv("SLACK_PRIORITY_CHANNELS")),
		ReadOnly:              parseBool(os.Getenv("SLACK_READ_ONLY")),
		DisabledTools:         parseSet(os.Getenv("DISABLED_TOOLS")),
		DigestHours:           parseIntDefault(os.Getenv("SLACK_DIGEST_HOURS"), 24),
		MaxMessagesPerChannel: parseIntDefault(os.Getenv("SLACK_MAX_MESSAGES"), 200),
		CompactOutput:         parseBoolDefault(os.Getenv("SLACK_COMPACT"), true),
		SweepTimeoutSeconds:   parseNonNegativeDefault(os.Getenv("SLACK_SWEEP_TIMEOUT"), 100),
		SweepExclude:          parseCSV(os.Getenv("SLACK_SWEEP_EXCLUDE")),
		AutodiscoverLimit:     parseIntDefault(os.Getenv("SLACK_AUTODISCOVER_LIMIT"), 50),
		FFmpegBin:             os.Getenv("SLACK_FFMPEG_BIN"),
		WhisperBin:            os.Getenv("SLACK_WHISPER_BIN"),
		WhisperModel:          os.Getenv("SLACK_WHISPER_MODEL"),
		MeetingItemsCmd:       os.Getenv("SLACK_MEETING_ITEMS_CMD"),
		VIPUsers:              parseCSV(os.Getenv("SLACK_VIP_USERS")),
		StarredChannels:       parseCSV(os.Getenv("SLACK_STARRED_CHANNELS")),
		StateDir:              stateDir(os.Getenv("SLACK_STATE_DIR")),
		DateOrder:             strings.TrimSpace(os.Getenv("SLACK_DATE_ORDER")),
		Locale:                strings.TrimSpace(os.Getenv("SLACK_LOCALE")),
		AuthorDateOrder:       parseBoolDefault(os.Getenv("SLACK_AUTHOR_DATE_ORDER"), true),
		ClientID:              strings.TrimSpace(os.Getenv("SLACK_CLIENT_ID")),

		DecisionKeywords: []string{
			"decided", "approved", "let's go with", "agreed",
			"confirmed", "moving forward", "final answer",
		},
		DecisionReactions: []string{
			"white_check_mark", "heavy_check_mark", "eyes", "thumbsup",
		},
	}

	// Signed in: the user token is a placeholder that the HTTP transport
	// swaps for the live token on every request.
	if c.UserToken == "" && c.ClientID != "" {
		c.UserToken = auth.Placeholder
	}

	extra, err := ParseWorkspaces(os.Getenv("SLACK_WORKSPACES"))
	c.workspacesErr = err
	c.Workspaces = buildWorkspaces(
		os.Getenv("SLACK_WORKSPACE_NAME"),
		c.BotToken, c.UserToken, c.Channels, c.PriorityChannels, extra,
	)

	// Mirror the primary workspace back onto the legacy scalar fields so
	// every existing single-workspace accessor (PrimaryToken, HasBotToken,
	// the slack.Client built from this Config) reads workspace[0]. This is
	// what makes a SLACK_WORKSPACES-only config (no legacy SLACK_TOKEN)
	// still drive the primary client.
	if len(c.Workspaces) > 0 {
		c.BotToken = c.Workspaces[0].BotToken
		c.UserToken = c.Workspaces[0].UserToken
		c.Channels = c.Workspaces[0].Channels
		c.PriorityChannels = c.Workspaces[0].PriorityChannels
	}

	clockEnv := os.Getenv("SLACK_CLOCK")
	if _, ok := parseClock(clockEnv); !ok {
		c.clockErr = clockEnv
	}
	c.applyLocale(clockEnv)
	return c
}

// wsJSON is the on-the-wire shape of one SLACK_WORKSPACES entry. The
// label is a value ("name"), keeping product-specific names out of env
// keys. `channels` is an optional comma-separated allow-list.
type wsJSON struct {
	Name      string `json:"name"`
	BotToken  string `json:"bot_token"`
	UserToken string `json:"user_token"`
	Channels  string `json:"channels"`
	// PriorityChannels is an optional comma-separated list, same shape as
	// channels — see Config.PriorityChannels.
	PriorityChannels string `json:"priority_channels"`
	// DateOrder is the per-workspace SLACK_DATE_ORDER ("dmy" or "mdy").
	DateOrder string `json:"date_order"`
	// Locale is the per-workspace SLACK_LOCALE (date order only).
	Locale string `json:"locale"`
}

// ParseWorkspaces parses the SLACK_WORKSPACES JSON array. A blank value
// yields (nil, nil) — multi-workspace is purely additive, so the absence
// of the variable is the single-workspace path, not an error.
func ParseWorkspaces(s string) ([]WorkspaceConfig, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	var raw []wsJSON
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil, fmt.Errorf("SLACK_WORKSPACES must be a JSON array of {name,bot_token,user_token,channels}: %w", err)
	}
	out := make([]WorkspaceConfig, 0, len(raw))
	for _, r := range raw {
		out = append(out, WorkspaceConfig{
			Name:             strings.TrimSpace(r.Name),
			BotToken:         strings.TrimSpace(r.BotToken),
			UserToken:        strings.TrimSpace(r.UserToken),
			Channels:         parseCSV(r.Channels),
			PriorityChannels: parseCSV(r.PriorityChannels),
			DateOrder:        strings.TrimSpace(r.DateOrder),
			Locale:           strings.TrimSpace(r.Locale),
		})
	}
	return out, nil
}

// buildWorkspaces assembles the ordered workspace list: the legacy
// SLACK_TOKEN/SLACK_USER_TOKEN pair becomes workspace[0] (when either is
// set), followed by the SLACK_WORKSPACES entries. Empty names are filled
// deterministically so a label is always available for digest prefixes.
func buildWorkspaces(primaryName, botToken, userToken string, channels, priority []string, extra []WorkspaceConfig) []WorkspaceConfig {
	var ws []WorkspaceConfig
	if botToken != "" || userToken != "" {
		ws = append(ws, WorkspaceConfig{
			Name:             strings.TrimSpace(primaryName),
			BotToken:         botToken,
			UserToken:        userToken,
			Channels:         channels,
			PriorityChannels: priority,
		})
	}
	ws = append(ws, extra...)
	for i := range ws {
		if ws[i].Name == "" {
			if i == 0 {
				ws[i].Name = "primary"
			} else {
				ws[i].Name = fmt.Sprintf("workspace-%d", i+1)
			}
		}
	}
	return ws
}

// WorkspaceViews returns one derived *Config per workspace: token and
// channel fields scoped to that workspace, every global scalar shared
// with the parent. A config with no Workspaces (e.g. a hand-built test
// Config) yields a single "primary" view backed by the config itself, so
// the single-workspace path needs no special-casing downstream.
func (c *Config) WorkspaceViews() []WorkspaceView {
	if len(c.Workspaces) == 0 {
		return []WorkspaceView{{Name: "primary", Cfg: c}}
	}
	views := make([]WorkspaceView, 0, len(c.Workspaces))
	for _, ws := range c.Workspaces {
		wc := *c
		wc.BotToken = ws.BotToken
		wc.UserToken = ws.UserToken
		wc.Channels = ws.Channels
		wc.PriorityChannels = ws.PriorityChannels
		if ws.DateOrder != "" {
			wc.DateOrder = ws.DateOrder
		}
		wc.Workspaces = nil
		wc.workspacesErr = nil
		views = append(views, WorkspaceView{Name: ws.Name, Cfg: &wc})
	}
	return views
}

// Validate returns an error if required fields are missing.
func (c *Config) Validate() error {
	if c.workspacesErr != nil {
		return c.workspacesErr
	}
	if c.BotToken == "" && c.UserToken == "" {
		return ErrMissingToken
	}
	// Every additional workspace must carry at least one token; a
	// token-less entry is a config typo we want to fail loudly on rather
	// than silently build a dead client for.
	for i, ws := range c.Workspaces {
		if ws.BotToken == "" && ws.UserToken == "" {
			return fmt.Errorf("workspace %d (%q): %w", i, ws.Name, ErrMissingToken)
		}
		if _, ok := actions.ParseDateOrder(ws.DateOrder); !ok {
			return fmt.Errorf("workspace %d (%q): date_order %q: want dmy or mdy", i, ws.Name, ws.DateOrder)
		}
		if _, ok := NormalizeLocale(ws.Locale); !ok {
			return fmt.Errorf("workspace %d (%q): locale %q: want a tag like en-US", i, ws.Name, ws.Locale)
		}
	}
	if _, ok := NormalizeLocale(c.Locale); !ok {
		return fmt.Errorf("SLACK_LOCALE %q: want a tag like en-US", c.Locale)
	}
	if c.clockErr != "" {
		return fmt.Errorf("SLACK_CLOCK %q: want 12h or 24h", c.clockErr)
	}
	if _, ok := actions.ParseDateOrder(c.DateOrder); !ok {
		return fmt.Errorf("SLACK_DATE_ORDER %q: want dmy or mdy", c.DateOrder)
	}
	return nil
}

// HasBotToken reports whether a bot token is configured.
func (c *Config) HasBotToken() bool { return c.BotToken != "" }

// HasUserToken reports whether a user token is configured.
// User-token-only tools must guard with this.
func (c *Config) HasUserToken() bool { return c.UserToken != "" }

// PrimaryToken returns the best available token for general API calls.
//
// Prefers the bot token (posts appear as the bot, preserves bot identity).
// Falls back to the user token when no bot token is configured, in which
// case API calls act AS the user — posts will appear as the authenticated
// user, not as a bot.
func (c *Config) PrimaryToken() string {
	if c.BotToken != "" {
		return c.BotToken
	}
	return c.UserToken
}

// PostsAsUser reports whether posts/reactions will appear as the
// authenticated user rather than as a bot. True when only a user token is
// configured. Useful for surfacing the current identity mode in logs.
func (c *Config) PostsAsUser() bool {
	return c.BotToken == "" && c.UserToken != ""
}

// IsDisabled reports whether a tool is in the DISABLED_TOOLS set.
func (c *Config) IsDisabled(tool string) bool {
	_, ok := c.DisabledTools[normalizeToolName(tool)]
	return ok
}

func parseCSV(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

func parseSet(s string) map[string]struct{} {
	set := make(map[string]struct{})
	for _, v := range parseCSV(s) {
		set[normalizeToolName(v)] = struct{}{}
	}
	return set
}

func parseBool(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "1" || s == "true" || s == "yes"
}

func parseBoolDefault(s string, def bool) bool {
	if s == "" {
		return def
	}
	return parseBool(s)
}

func parseIntDefault(s string, def int) int {
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 {
		return def
	}
	return v
}

// parseNonNegativeDefault is parseIntDefault for settings where 0 is a
// meaningful value ("off"); only an empty, malformed or negative input
// falls back to def.
func parseNonNegativeDefault(s string, def int) int {
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || v < 0 {
		return def
	}
	return v
}

func normalizeToolName(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "-", "_"))
}

// stateDir resolves SLACK_STATE_DIR: "off" disables local state, a path is
// used as given, and empty means the user cache directory.
func stateDir(v string) string {
	v = strings.TrimSpace(v)
	switch {
	case strings.EqualFold(v, "off"):
		return ""
	case v != "":
		return v
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "slk-mcp")
}
