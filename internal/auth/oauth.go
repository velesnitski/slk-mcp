package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Endpoints are Slack's OAuth URLs. Tests point them at a fake server; in
// production they are never changed (no environment binding, like
// config.APIURL).
type Endpoints struct {
	Authorize string // browser consent page
	Token     string // oauth.v2.access
}

// SlackEndpoints are the production endpoints.
var SlackEndpoints = Endpoints{
	Authorize: "https://slack.com/oauth/v2/authorize",
	Token:     "https://slack.com/api/oauth.v2.access",
}

// Token is a signed-in user's credential set.
type Token struct {
	ClientID     string    `json:"client_id"`
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	Expiry       time.Time `json:"expiry,omitempty"` // zero: does not expire
	TeamID       string    `json:"team_id,omitempty"`
	TeamName     string    `json:"team_name,omitempty"`
	UserID       string    `json:"user_id,omitempty"`
}

// valid reports whether the access token is usable for at least margin.
func (t *Token) valid(now time.Time, margin time.Duration) bool {
	if t == nil || t.AccessToken == "" {
		return false
	}
	return t.Expiry.IsZero() || t.Expiry.After(now.Add(margin))
}

// oauthResponse covers both the code exchange and the refresh answer of
// oauth.v2.access. A user-scope-only install puts the user token under
// authed_user; a refresh of that token answers at the top level.
type oauthResponse struct {
	Okay         bool   `json:"ok"`
	Error        string `json:"error"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Team         struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"team"`
	AuthedUser struct {
		ID           string `json:"id"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	} `json:"authed_user"`
}

func (r *oauthResponse) token(clientID string, now time.Time) (*Token, error) {
	if !r.Okay {
		if r.Error == "" {
			r.Error = "unknown_error"
		}
		return nil, fmt.Errorf("slack oauth: %s", r.Error)
	}
	t := &Token{ClientID: clientID, TeamID: r.Team.ID, TeamName: r.Team.Name, UserID: r.AuthedUser.ID}
	access, refresh, expires := r.AuthedUser.AccessToken, r.AuthedUser.RefreshToken, r.AuthedUser.ExpiresIn
	if access == "" {
		access, refresh, expires = r.AccessToken, r.RefreshToken, r.ExpiresIn
	}
	if access == "" {
		return nil, errors.New("slack oauth: no user token in the answer (the app must request user scopes)")
	}
	t.AccessToken, t.RefreshToken = access, refresh
	if expires > 0 {
		t.Expiry = now.Add(time.Duration(expires) * time.Second)
	}
	return t, nil
}

// post calls oauth.v2.access with form values.
func post(ctx context.Context, hc *http.Client, endpoint string, form url.Values) (*oauthResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("slack oauth: %w", err)
	}
	defer resp.Body.Close()
	var out oauthResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("slack oauth: HTTP %d: %w", resp.StatusCode, err)
	}
	return &out, nil
}

// exchange trades an authorization code for tokens, proving possession of
// the PKCE verifier instead of a client secret.
func exchange(ctx context.Context, hc *http.Client, ep Endpoints, clientID, code, verifier, redirect string) (*Token, error) {
	r, err := post(ctx, hc, ep.Token, url.Values{
		"client_id":     {clientID},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {redirect},
		"grant_type":    {"authorization_code"},
	})
	if err != nil {
		return nil, err
	}
	return r.token(clientID, time.Now())
}

// refresh renews an access token. PKCE apps refresh with the client ID
// alone. The new refresh token replaces the old one. now stamps the
// new expiry: the caller's clock, so a Source with an injected clock
// (tests) does not mix it with the wall clock.
func refresh(ctx context.Context, hc *http.Client, ep Endpoints, old *Token, now time.Time) (*Token, error) {
	r, err := post(ctx, hc, ep.Token, url.Values{
		"client_id":     {old.ClientID},
		"grant_type":    {"refresh_token"},
		"refresh_token": {old.RefreshToken},
	})
	if err != nil {
		return nil, err
	}
	t, err := r.token(old.ClientID, now)
	if err != nil {
		return nil, err
	}
	if t.TeamID == "" {
		t.TeamID, t.TeamName = old.TeamID, old.TeamName
	}
	if t.UserID == "" {
		t.UserID = old.UserID
	}
	if t.RefreshToken == "" {
		t.RefreshToken = old.RefreshToken
	}
	return t, nil
}
