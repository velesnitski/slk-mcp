package tools

import (
	"context"
	"io"

	goslack "github.com/slack-go/slack"
	"github.com/velesnitski/slk-mcp/internal/slack"
)

// Narrow consumer contracts for the Slack-service layer, declared at
// the tools-package boundary so handler tests can substitute fake
// implementations without spinning up the goslack stack.
//
// Each interface mirrors the methods actually called by handlers
// today (see the discovery grep in commit history). The concrete
// `*slack.XService` types satisfy these implicitly; compile-time
// assertions at the bottom of this file enforce that — a method-name
// drift in either direction breaks the build instead of silently
// breaking tests.
//
// These interfaces are intentionally narrow: adding a method to a
// service should require an explicit decision to expose it through
// the contract, not happen as a side effect of an internal refactor.

// UserClient is the user-resolution surface tool handlers consume.
type UserClient interface {
	NamesFor(ctx context.Context, userIDs []string) map[string]string
	Name(ctx context.Context, userID string) string
	List(ctx context.Context) ([]goslack.User, error)
	IDForHandle(ctx context.Context, handle string) (string, error)
	Info(ctx context.Context, userID string) (*goslack.User, error)
	ByEmail(ctx context.Context, email string) (*goslack.User, error)
}

// ChannelClient is the channel-resolution / introspection surface.
type ChannelClient interface {
	ResolveID(ctx context.Context, name string) (string, error)
	Info(ctx context.Context, channelID string) (*goslack.Channel, error)
	List(ctx context.Context, limit int) ([]goslack.Channel, error)
	NamesForIDs(ctx context.Context, channelIDs []string) map[string]string
	Members(ctx context.Context, channelID string, limit int) ([]string, error)
	Archive(ctx context.Context, channelID string) error
	Unarchive(ctx context.Context, channelID string) error
	OpenDM(ctx context.Context, userID string) (string, error)
	SharedWith(ctx context.Context, userID string, limit int) ([]goslack.Channel, error)
}

// MessageClient covers reading channel history, fetching thread
// replies, posting, and adding reactions. Together with SearchClient
// this is the read/write surface against a workspace's content.
type MessageClient interface {
	History(ctx context.Context, p slack.HistoryParams) ([]goslack.Message, error)
	ThreadReplies(ctx context.Context, channelID, threadTS string) ([]goslack.Message, error)
	Post(ctx context.Context, channelID, text, threadTS string) (string, error)
	AddReaction(ctx context.Context, channelID, timestamp, emoji string) error
	Delete(ctx context.Context, channelID, timestamp string) error
	Edit(ctx context.Context, channelID, timestamp, text string) error
	MessageAt(ctx context.Context, channelID, ts string) (*goslack.Message, error)
	DownloadFile(ctx context.Context, downloadURL string, w io.Writer) error
	FileInfo(ctx context.Context, fileID string) (goslack.File, error)
	LatestFileMessage(ctx context.Context, channelID string, accept func(goslack.File) bool, fromUserID string) (*goslack.Message, error)
	RecentFileMessages(ctx context.Context, channelID string, accept func(goslack.File) bool, fromUserID string, limit int) ([]goslack.Message, error)
	LatestFileInThread(ctx context.Context, channelID, threadTS string, accept func(goslack.File) bool) (*goslack.Message, error)
	Reactions(ctx context.Context, channelID, ts string) ([]goslack.ItemReaction, error)
}

// SearchClient wraps search.messages. Separate from MessageClient
// because Slack treats search as a different scope tier and we may
// want to fake it independently in tests (e.g. simulate empty
// results without touching history fakes).
type SearchClient interface {
	Messages(ctx context.Context, query string, count int) ([]goslack.SearchMessage, error)
	MessagesPages(ctx context.Context, query string, count, pages int) ([]goslack.SearchMessage, error)
}

// UnreadClient is the personal-workflow surface: requires a
// user-scope token in production, so handlers gate on
// `slackSession.HasUserToken()` before constructing requests.
type UnreadClient interface {
	UnreadAll(ctx context.Context, maxPerChannel int) ([]*slack.ChannelUnread, error)
	UnreadAllWith(ctx context.Context, maxPerChannel int, opts slack.UnreadOpts) ([]*slack.ChannelUnread, error)
	RecentDMActivity(ctx context.Context, hours, maxPerChannel int) ([]*slack.ChannelUnread, error)
	RecentDMActivityAfterUnread(ctx context.Context, hours, maxPerChannel int) ([]*slack.ChannelUnread, error)
	ReadState(ctx context.Context, channelID string) (slack.ReadState, error)
	UnreadThreadMentions(ctx context.Context, hours int) ([]*slack.ChannelUnread, error)
	UnreadOwnThreads(ctx context.Context, hours int) ([]*slack.ChannelUnread, error)
	Self(ctx context.Context) (string, error)
	SelfHandle(ctx context.Context) (string, error)
	TeamURL(ctx context.Context) (string, error)
	ParticipationChannels(ctx context.Context, hours int) ([]goslack.Channel, error)
	MarkRead(ctx context.Context, channelID, ts string) error
	PriorityActivity(ctx context.Context, refs []string, oldestFloat float64, maxPerChannel int) ([]*slack.ChannelUnread, []string, error)
}

// ListClient wraps the Slack Lists surface (the "Lists" feature with
// F-prefix file IDs). Requires `lists:read` on the user token —
// handlers must gate on HasToken() before issuing requests, since
// bot tokens cannot carry this scope.
type ListClient interface {
	HasToken() bool
	Items(ctx context.Context, listID, cursor string, limit int) (*slack.ListItemsResult, error)
}

// StatusClient sets the authenticated user's custom status and
// presence (users.profile.set / users.setPresence). These are personal
// actions requiring a user-scope token, so handlers gate on Enabled()
// per workspace before issuing requests.
type StatusClient interface {
	Enabled() bool
	SetCustomStatus(ctx context.Context, text, emoji string, expiration int64) error
	SetPresence(ctx context.Context, away bool) error
}

// DNDClient snoozes / resumes the authenticated user's Do Not Disturb
// (the notification pause) via dnd.setSnooze / dnd.endSnooze. A personal
// action requiring a user-scope token (dnd:write), so handlers gate on
// Enabled() per workspace before issuing requests.
type DNDClient interface {
	Enabled() bool
	Snooze(ctx context.Context, minutes int) error
	EndSnooze(ctx context.Context) error
}

// UserGroupClient reads and edits user groups (usergroups.list,
// usergroups.create, usergroups.users.update). Reading needs
// usergroups:read, editing usergroups:write. ADR 138.
type UserGroupClient interface {
	List(ctx context.Context) ([]goslack.UserGroup, error)
	Create(ctx context.Context, name, handle, description string) (goslack.UserGroup, error)
	SetMembers(ctx context.Context, groupID string, ids []string) (goslack.UserGroup, error)
}

// ScheduledClient lists the authenticated user's pending scheduled
// messages (chat.scheduledMessages.list) — a read, but per-identity, so
// it needs a user token; handlers gate on Enabled() per workspace.
type ScheduledClient interface {
	Enabled() bool
	List(ctx context.Context) ([]goslack.ScheduledMessage, error)
}

// CanvasClient resolves channel canvases: the attached canvas-tab file
// (conversations.info properties.canvas) and canvas-type files shared
// into the channel (files.list types=canvas). Both lookups try the
// available identities — canvas visibility differs between bot and user
// tokens.
type CanvasClient interface {
	ChannelCanvas(ctx context.Context, channelID string) (fileID string, isEmpty bool, err error)
	CanvasFiles(ctx context.Context, channelID string) ([]goslack.File, error)
	RecentCanvases(ctx context.Context, since int64, limit int) ([]slack.CanvasRef, error)
	// Edits run as the operator (user token only) — ADR 124.
	EditCanvas(ctx context.Context, canvasID string, edits []slack.CanvasEdit) error
	LookupCanvasSections(ctx context.Context, canvasID, contains string, types []string) ([]string, error)
	// FetchPrefs reads Slack's VIP list and starred conversations (ADR 143).
	FetchPrefs(ctx context.Context) (slack.SlackPrefs, error)
}

// Compile-time assertions: if the concrete services in
// `internal/slack` drift from the contracts above, the build breaks
// with a clear `does not implement` diagnostic that names the missing
// method. This is the cheapest possible interface-seam enforcement.
var (
	_ UserClient      = (*slack.UserService)(nil)
	_ ChannelClient   = (*slack.ChannelService)(nil)
	_ MessageClient   = (*slack.MessageService)(nil)
	_ SearchClient    = (*slack.SearchService)(nil)
	_ UnreadClient    = (*slack.UnreadService)(nil)
	_ ListClient      = (*slack.ListService)(nil)
	_ StatusClient    = (*slack.StatusService)(nil)
	_ DNDClient       = (*slack.DNDService)(nil)
	_ ScheduledClient = (*slack.ScheduledService)(nil)
	_ CanvasClient    = (*slack.CanvasService)(nil)
	_ UserGroupClient = (*slack.UserGroupService)(nil)
)
