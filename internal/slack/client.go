// Package slack provides a service-oriented Slack client for slk-mcp.
//
// The Client composes narrow services (Channels, Messages, Users, Search,
// Unread) so tool handlers can depend on just what they need. Each service
// shares a retry-aware transport and a user-name cache.
package slack

import (
	"context"
	"log/slog"
	"sort"

	goslack "github.com/slack-go/slack"
	"github.com/velesnitski/slk-mcp/internal/auth"
	"github.com/velesnitski/slk-mcp/internal/config"
)

// Client aggregates all Slack services behind a single handle.
type Client struct {
	cfg *config.Config
	log *slog.Logger

	bot  *goslack.Client
	user *goslack.Client

	Channels  *ChannelService
	Messages  *MessageService
	Users     *UserService
	Search    *SearchService
	Unread    *UnreadService
	Lists     *ListService
	Status    *StatusService
	DND       *DNDService
	Scheduled *ScheduledService
	Canvas    *CanvasService
	Groups    *UserGroupService
}

// New constructs a Client from a validated config.
//
// Token model:
//   - If a bot token is set, it is the primary API for reads/posts.
//   - If only a user token is set, the user token acts as primary. In that
//     mode posts/reactions appear as the authenticated user, not as a bot.
//   - The user token — when present — is additionally used for the Unread
//     service (unread/mentions/mark_read) and preferred for Search.
//
// The caller must have run cfg.Validate() first.
func New(cfg *config.Config, log *slog.Logger) *Client {
	// apiOpts is empty in production — cfg.APIURL has no environment
	// binding, so only an in-process caller (a test) can redirect the
	// Web API. See the field's doc comment.
	hc := newHTTPClient()
	if cfg.UserTokenSource != nil {
		hc = auth.Wrap(hc, cfg.UserTokenSource) // signed in (ADR 159)
	}
	apiOpts := []goslack.Option{goslack.OptionHTTPClient(hc)}
	if cfg.APIURL != "" {
		apiOpts = append(apiOpts, goslack.OptionAPIURL(cfg.APIURL))
	}

	primary := goslack.New(cfg.PrimaryToken(), apiOpts...)

	// Reuse the primary client when the user token IS the primary token,
	// so we don't open two HTTP connection pools for the same credential.
	var user *goslack.Client
	switch {
	case cfg.HasBotToken() && cfg.HasUserToken():
		user = goslack.New(cfg.UserToken, apiOpts...)
	case cfg.HasUserToken():
		user = primary
	}

	var bot *goslack.Client
	if cfg.HasBotToken() {
		bot = primary
	}

	c := &Client{cfg: cfg, log: log, bot: bot, user: user}

	c.Users = newUserService(primary, log)
	c.Channels = newChannelService(primary, c.Users, log)
	c.Messages = newMessageService(primary, user, c.Channels, c.Users, log)
	c.Search = newSearchService(c.searchAPI(), log)
	c.Unread = newUnreadService(user, c.Channels, c.Users, c.Search, log)
	c.Lists = newListService(cfg.UserToken, log)
	c.Status = newStatusService(user, log)
	c.DND = newDNDService(user, log)
	c.Scheduled = newScheduledService(user, log)
	c.Canvas = newCanvasService(primary, user, cfg.UserToken, log)
	c.Groups = newUserGroupService(primary, user, log)

	// Lists and Canvas call Slack over raw HTTP rather than through
	// slack-go, so OptionAPIURL does not reach them; point their own
	// pre-existing overrides at the same base.
	if cfg.APIURL != "" {
		c.Lists.BaseURL = cfg.APIURL
		c.Canvas.BaseURL = cfg.APIURL
	}
	// client.counts rides on the canvas service's raw-HTTP path: same user
	// token, same base URL override (ADR 131).
	if cfg.UserToken != "" {
		c.Unread.counts = c.Canvas.ClientCounts
	}
	// Lists and Canvas use their own HTTP clients; they get the live token
	// the same way.
	if cfg.UserTokenSource != nil {
		c.Lists.http = auth.Wrap(c.Lists.http, cfg.UserTokenSource)
		c.Canvas.http = auth.Wrap(c.Canvas.http, cfg.UserTokenSource)
	}

	return c
}

// Config returns the configuration this client was built with.
func (c *Client) Config() *config.Config { return c.cfg }

// HasUserToken reports whether a user token is available.
func (c *Client) HasUserToken() bool { return c.user != nil }

// JoinedChannelNames returns the names of channels the active identity is
// a member of. Uses users.conversations when a user token is configured
// (the user's joined channels), otherwise falls back to ChannelService.List
// (channels the bot can see).
//
// Result is sorted by member count desc and capped at limit (0 = no cap).
// Archived channels are filtered out.
func (c *Client) JoinedChannelNames(ctx context.Context, limit int) ([]string, error) {
	var channels []goslack.Channel
	var err error

	if c.HasUserToken() {
		channels, err = c.Unread.JoinedChannels(ctx)
	} else {
		channels, err = c.Channels.List(ctx, 0)
	}
	if err != nil {
		return nil, err
	}

	sort.Slice(channels, func(i, j int) bool {
		return channels[i].NumMembers > channels[j].NumMembers
	})

	names := make([]string, 0, len(channels))
	for _, ch := range channels {
		if ch.IsArchived {
			continue
		}
		names = append(names, ch.Name)
	}
	if limit > 0 && len(names) > limit {
		names = names[:limit]
	}
	return names, nil
}

// searchAPI returns the API handle to use for search: user token if
// available (search.messages is gated on user tokens in newer Slack apps),
// falling back to the bot token otherwise.
func (c *Client) searchAPI() *goslack.Client {
	if c.user != nil {
		return c.user
	}
	return c.bot
}
