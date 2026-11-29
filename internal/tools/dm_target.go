package tools

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	goslack "github.com/slack-go/slack"
)

// DM delivery to people other than full members (ADR 160). A DM can be
// refused for reasons Slack reports as bare codes – a pending invitation,
// a single-channel guest, a Slack Connect person with no shared channel.
// openDMChecked catches the cases Slack would accept but never deliver
// (pending invitation, deactivated) before sending, and turns a refusal
// into what to do instead, naming the channels the person can be reached
// in with a mention. It never posts anywhere on its own.

// isEmailRef reports whether a DM reference is an e-mail address.
func isEmailRef(ref string) bool {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "@")
	if strings.ContainsAny(ref, " <>") || strings.Count(ref, "@") != 1 {
		return false
	}
	a, err := mail.ParseAddress(ref)
	return err == nil && a.Address == ref && strings.Contains(ref[strings.Index(ref, "@"):], ".")
}

// openDMChecked opens the DM with userID after a users.info pre-flight.
func (h *Hub) openDMChecked(ctx context.Context, userID string) (string, error) {
	u, _ := h.Users().Info(ctx, userID) // best effort: no profile, no pre-flight
	if err := dmPreflight(u); err != nil {
		return "", err
	}
	id, err := h.Channels().OpenDM(ctx, userID)
	if err == nil {
		return id, nil
	}
	var shared []string
	if chs, cerr := h.Channels().SharedWith(ctx, userID, 100); cerr == nil {
		for _, c := range chs {
			if c.Name != "" {
				shared = append(shared, "#"+c.Name)
			}
		}
	}
	return "", explainDMFailure(u, h.selfTeam(ctx), err, shared)
}

// selfTeam is the operator's own team ID, to tell an external person from
// a member; empty when it cannot be read.
func (h *Hub) selfTeam(ctx context.Context) string {
	self, err := h.Unread().Self(ctx)
	if err != nil || self == "" {
		return ""
	}
	u, err := h.Users().Info(ctx, self)
	if err != nil || u == nil {
		return ""
	}
	return u.TeamID
}

func dmPersonName(u *goslack.User, fallback string) string {
	if u == nil {
		return fallback
	}
	for _, n := range []string{u.Profile.DisplayName, u.RealName, u.Name} {
		if n != "" {
			return n
		}
	}
	return fallback
}

// dmPreflight refuses DMs Slack would accept but never deliver.
func dmPreflight(u *goslack.User) error {
	if u == nil {
		return nil
	}
	name := dmPersonName(u, u.ID)
	switch {
	case u.Deleted:
		return fmt.Errorf("%s is deactivated in this workspace; a DM would never be read", name)
	case u.IsInvitedUser:
		return fmt.Errorf("%s was invited but has not joined yet; Slack delivers nothing to them until they accept the invitation – remind them by e-mail or another channel", name)
	case u.IsBot || u.IsAppUser:
		return fmt.Errorf("%s is an app or bot, not a person; post in its channel instead", name)
	}
	return nil
}

// explainDMFailure turns Slack's refusal into the reason and a way out.
func explainDMFailure(u *goslack.User, selfTeam string, err error, shared []string) error {
	name := dmPersonName(u, "this person")
	code := err.Error()
	var reason string
	switch {
	case strings.Contains(code, "invalid_user_combination"):
		reason = fmt.Sprintf("%s is in another organisation (Slack Connect) and you share no channel, so Slack does not allow a DM yet. Start the DM from the Slack app (it sends them an invitation), or invite them to a shared channel first.", name)
	case u != nil && u.IsUltraRestricted:
		reason = fmt.Sprintf("%s is a single-channel guest: Slack lets members DM them only from the channel they belong to.", name)
	case u != nil && u.IsRestricted:
		reason = fmt.Sprintf("%s is a guest, and this workspace limits who can DM guests.", name)
	case u != nil && selfTeam != "" && u.TeamID != "" && u.TeamID != selfTeam:
		reason = fmt.Sprintf("%s is in another organisation (Slack Connect); their organisation or yours does not allow this DM.", name)
	case strings.Contains(code, "user_not_visible"), strings.Contains(code, "restricted_action"):
		reason = fmt.Sprintf("Slack does not let you message %s (their or your account is restricted).", name)
	case strings.Contains(code, "user_disabled"):
		reason = fmt.Sprintf("%s is disabled in this workspace.", name)
	default:
		return fmt.Errorf("cannot open a DM with %s: %w", name, err)
	}
	var b strings.Builder
	b.WriteString(reason)
	if len(shared) > 0 {
		if len(shared) > 5 {
			shared = append(shared[:5], fmt.Sprintf("+%d more", len(shared)-5))
		}
		fmt.Fprintf(&b, " You share %s: post there with a mention of them instead (nothing was sent).", strings.Join(shared, ", "))
	} else {
		b.WriteString(" You share no channel with them that you can see; nothing was sent.")
	}
	fmt.Fprintf(&b, " (Slack: %s)", strings.TrimSpace(code))
	return errors.New(b.String())
}
