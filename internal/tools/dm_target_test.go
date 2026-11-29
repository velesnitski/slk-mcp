package tools

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	goslack "github.com/slack-go/slack"
)

// ADR 160: DMs to guests, pending invitees and Slack Connect people.

func TestIsEmailRef(t *testing.T) {
	for ref, want := range map[string]bool{
		"alice@example.com":   true,
		"@alice@example.com":  true,
		"@alice":              false,
		"alice":               false,
		"#general":            false,
		"U0AAAAAAA1":          false,
		"alice@localhost":     false,
		"a b@example.com":     false,
		"<alice@example.com>": false,
	} {
		if got := isEmailRef(ref); got != want {
			t.Errorf("isEmailRef(%q) = %v, want %v", ref, got, want)
		}
	}
	if kind, cleaned := classifyConversationRef("@alice@example.com"); kind != refEmail || cleaned != "alice@example.com" {
		t.Errorf("classify = %v %q", kind, cleaned)
	}
}

func TestDMPreflight(t *testing.T) {
	cases := []struct {
		u    *goslack.User
		want string
	}{
		{&goslack.User{ID: "U2", Name: "pat", IsInvitedUser: true}, "has not joined yet"},
		{&goslack.User{ID: "U2", Name: "pat", Deleted: true}, "deactivated"},
		{&goslack.User{ID: "U2", Name: "helper", IsBot: true}, "app or bot"},
	}
	for _, c := range cases {
		if err := dmPreflight(c.u); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("preflight(%+v) = %v, want %q", c.u, err, c.want)
		}
	}
	if err := dmPreflight(&goslack.User{ID: "U2", Name: "pat"}); err != nil {
		t.Errorf("a member must pass: %v", err)
	}
	if err := dmPreflight(nil); err != nil {
		t.Errorf("no profile must not block: %v", err)
	}
}

func TestExplainDMFailure(t *testing.T) {
	guest := &goslack.User{ID: "U9", Name: "sam", TeamID: "T1", IsRestricted: true, IsUltraRestricted: true}
	ext := &goslack.User{ID: "W7", Name: "lee", TeamID: "T2"}
	cases := []struct {
		u      *goslack.User
		err    string
		shared []string
		want   []string
	}{
		{guest, "restricted_action", []string{"#alpha"}, []string{"single-channel guest", "#alpha", "nothing was sent", "restricted_action"}},
		{ext, "invalid_user_combination", nil, []string{"Slack Connect", "Start the DM from the Slack app", "share no channel"}},
		{ext, "restricted_action", nil, []string{"another organisation"}},
		{&goslack.User{ID: "U3", Name: "kim", TeamID: "T1"}, "user_not_visible", nil, []string{"does not let you message kim"}},
	}
	for _, c := range cases {
		got := explainDMFailure(c.u, "T1", errors.New(c.err), c.shared).Error()
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s / %s: %q lacks %q", c.u.Name, c.err, got, w)
			}
		}
	}
	// An unknown refusal keeps Slack's own error.
	if got := explainDMFailure(nil, "T1", errors.New("channel_not_found"), nil).Error(); !strings.Contains(got, "channel_not_found") {
		t.Errorf("unknown error = %q", got)
	}
}

// End to end against a fake Slack: a single-channel guest is refused by
// Slack and the error names the shared channel; a pending invitee found by
// e-mail never reaches conversations.open.
func TestResolveConversation_GuestAndInvitee(t *testing.T) {
	f := uaNewFakeSlack(t)
	f.On("auth.test", uaAuthOK)
	f.OnFunc("users.info", func(r *http.Request) string {
		switch r.Form.Get("user") {
		case "U1":
			return `{"ok":true,"user":{"id":"U1","name":"alex","team_id":"T1"}}`
		case "U0AAAAAAA9":
			return `{"ok":true,"user":{"id":"U0AAAAAAA9","name":"sam","team_id":"T1","is_restricted":true,"is_ultra_restricted":true}}`
		case "U0AAAAAAA2":
			return `{"ok":true,"user":{"id":"U0AAAAAAA2","name":"pat","team_id":"T1","is_invited_user":true}}`
		}
		return `{"ok":false,"error":"user_not_found"}`
	})
	f.OnError("conversations.open", "restricted_action")
	f.On("users.conversations", `{"ok":true,"channels":[{"id":"C0AAAAAAA1","name":"alpha"}],"response_metadata":{"next_cursor":""}}`)
	f.On("users.lookupByEmail", `{"ok":true,"user":{"id":"U0AAAAAAA2","name":"pat","team_id":"T1"}}`)
	h := uaHub(t, f)

	_, err := h.resolveConversation(context.Background(), "U0AAAAAAA9")
	if err == nil || !strings.Contains(err.Error(), "single-channel guest") || !strings.Contains(err.Error(), "#alpha") {
		t.Fatalf("guest: %v", err)
	}

	before := strings.Count(strings.Join(f.Calls(), ","), "conversations.open")
	_, err = h.resolveConversation(context.Background(), "pat@example.com")
	if err == nil || !strings.Contains(err.Error(), "has not joined yet") {
		t.Fatalf("invitee: %v", err)
	}
	if after := strings.Count(strings.Join(f.Calls(), ","), "conversations.open"); after != before {
		t.Error("a pending invitee must be refused before conversations.open")
	}
}
