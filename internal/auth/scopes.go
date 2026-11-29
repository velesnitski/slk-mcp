package auth

// FullScopes and ReadOnlyScopes are the user scopes a sign-in requests;
// they equal the scope lists of slack-app-manifest.signin.yaml and
// slack-app-manifest.signin.readonly.yaml (a root test keeps them equal).
// A sign-in may only request scopes the app declares, so a read-only
// configuration asks for the read-only set.
var FullScopes = []string{
	"channels:history", "channels:read", "groups:history", "groups:read",
	"im:history", "im:read", "mpim:history", "mpim:read",
	"channels:write", "groups:write", "im:write", "mpim:write",
	"users:read", "users:read.email",
	"search:read", "files:read", "reactions:read", "reactions:write",
	"canvases:read", "canvases:write", "lists:read", "usergroups:read", "usergroups:write",
	"chat:write", "users.profile:write", "users:write", "dnd:write",
}

var ReadOnlyScopes = []string{
	"channels:history", "channels:read", "groups:history", "groups:read",
	"im:history", "im:read", "mpim:history", "mpim:read",
	"users:read", "users:read.email",
	"search:read", "files:read", "reactions:read", "canvases:read", "lists:read", "usergroups:read",
	"im:write",
}

// ScopesFor picks the scope set for a configuration.
func ScopesFor(readOnly bool) []string {
	if readOnly {
		return ReadOnlyScopes
	}
	return FullScopes
}
