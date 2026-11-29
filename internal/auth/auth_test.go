package auth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Slack's documented PKCE example: verifier "secretpassword".
func TestChallenge_SlackExample(t *testing.T) {
	if got := challenge("secretpassword"); got != "ldMBaaWcQYtSATMV_IG8mf3wp7A6EW80arYoSW80ntU" {
		t.Errorf("challenge = %s", got)
	}
	v, err := newVerifier()
	if err != nil || len(v) < 43 || len(v) > 128 {
		t.Errorf("verifier %q (%d chars), err %v", v, len(v), err)
	}
}

// fakeSlack is the OAuth half of Slack: it remembers the challenge from the
// consent URL and answers oauth.v2.access like Slack does for a PKCE app.
type fakeSlack struct {
	t           *testing.T
	mu          sync.Mutex
	challenge   string
	redirect    string
	refreshes   int
	failRefresh bool
	srv         *httptest.Server
}

func newFakeSlack(t *testing.T) *fakeSlack {
	f := &fakeSlack{t: t}
	f.srv = httptest.NewServer(http.HandlerFunc(f.token))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeSlack) endpoints() Endpoints {
	return Endpoints{Authorize: "https://slack.example/oauth/v2/authorize", Token: f.srv.URL}
}

// browser plays the person: it reads the consent URL and, as if they
// clicked Allow, calls the redirect with a code and the same state.
func (f *fakeSlack) browser(allow bool) func(string) error {
	return func(consent string) error {
		u, err := url.Parse(consent)
		if err != nil {
			return err
		}
		q := u.Query()
		if q.Get("code_challenge_method") != "S256" || q.Get("client_id") != "C123" || q.Get("user_scope") == "" {
			f.t.Errorf("consent URL lacks PKCE or scope parameters: %s", consent)
		}
		f.mu.Lock()
		f.challenge, f.redirect = q.Get("code_challenge"), q.Get("redirect_uri")
		f.mu.Unlock()
		cb := q.Get("redirect_uri") + "?state=" + url.QueryEscape(q.Get("state"))
		if allow {
			cb += "&code=the-code"
		} else {
			cb += "&error=access_denied"
		}
		go func() {
			resp, err := http.Get(cb)
			if err == nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			}
		}()
		return nil
	}
}

func (f *fakeSlack) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Form.Get("client_secret") != "" {
		f.t.Error("a PKCE client must not send a client secret")
	}
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		if challenge(r.Form.Get("code_verifier")) != f.challenge {
			_, _ = w.Write([]byte(`{"ok":false,"error":"invalid_code_verifier"}`))
			return
		}
		if r.Form.Get("redirect_uri") != f.redirect || r.Form.Get("code") != "the-code" {
			_, _ = w.Write([]byte(`{"ok":false,"error":"bad_redirect_uri"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "team": map[string]string{"id": "T1", "name": "Alpha"},
			"authed_user": map[string]any{"id": "U1", "access_token": "access-1", "refresh_token": "refresh-1", "expires_in": 43200},
		})
	case "refresh_token":
		f.refreshes++
		if f.failRefresh || r.Form.Get("client_id") != "C123" {
			_, _ = w.Write([]byte(`{"ok":false,"error":"invalid_refresh_token"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "access_token": "access-2", "refresh_token": "refresh-2", "expires_in": 43200,
		})
	}
}

func TestLogin_FullFlow(t *testing.T) {
	f := newFakeSlack(t)
	l := &Login{ClientID: "C123", Scopes: ReadOnlyScopes, Endpoints: f.endpoints(), Open: f.browser(true)}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tok, err := l.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "access-1" || tok.RefreshToken != "refresh-1" || tok.TeamName != "Alpha" || tok.UserID != "U1" {
		t.Errorf("token = %+v", tok)
	}
	if d := time.Until(tok.Expiry); d < 11*time.Hour || d > 13*time.Hour {
		t.Errorf("expiry in %v, want about 12h", d)
	}
	if !strings.HasPrefix(f.redirect, "http://localhost:") || !strings.HasSuffix(f.redirect, CallbackPath) {
		t.Errorf("redirect = %s", f.redirect)
	}
}

func TestLogin_Denied(t *testing.T) {
	f := newFakeSlack(t)
	l := &Login{ClientID: "C123", Scopes: FullScopes, Endpoints: f.endpoints(), Open: f.browser(false)}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := l.Run(ctx); err == nil || !strings.Contains(err.Error(), "access_denied") {
		t.Errorf("err = %v", err)
	}
}

func TestLogin_StateMismatchRejected(t *testing.T) {
	f := newFakeSlack(t)
	l := &Login{ClientID: "C123", Scopes: FullScopes, Endpoints: f.endpoints(), Open: func(consent string) error {
		u, _ := url.Parse(consent)
		go func() {
			resp, err := http.Get(u.Query().Get("redirect_uri") + "?state=forged&code=the-code")
			if err == nil {
				_ = resp.Body.Close()
			}
		}()
		return nil
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := l.Run(ctx); err == nil || !strings.Contains(err.Error(), "state mismatch") {
		t.Errorf("err = %v", err)
	}
}

type memStore struct {
	mu sync.Mutex
	m  map[string]*Token
}

func (s *memStore) Load(id string) (*Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[id], nil
}
func (s *memStore) Save(t *Token) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]*Token{}
	}
	c := *t
	s.m[t.ClientID] = &c
	return nil
}
func (s *memStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, id)
	return nil
}

func TestSource_ValidRefreshAndExpiry(t *testing.T) {
	f := newFakeSlack(t)
	st := &memStore{}
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	_ = st.Save(&Token{ClientID: "C123", AccessToken: "access-1", RefreshToken: "refresh-1", Expiry: now.Add(time.Hour), TeamName: "Alpha"})
	s := &Source{ClientID: "C123", Store: st, Endpoints: f.endpoints(), now: func() time.Time { return now }}

	if tok, err := s.Token(context.Background()); err != nil || tok != "access-1" {
		t.Fatalf("valid token: %q, %v", tok, err)
	}
	now = now.Add(59 * time.Minute) // inside the refresh margin
	if tok, err := s.Token(context.Background()); err != nil || tok != "access-2" {
		t.Fatalf("refreshed token: %q, %v", tok, err)
	}
	if saved, _ := st.Load("C123"); saved.RefreshToken != "refresh-2" || saved.TeamName != "Alpha" {
		t.Errorf("the refreshed token must be saved with the team kept: %+v", saved)
	}

	// A dead refresh token (30 days, or revoked) without auto sign-in.
	f.failRefresh = true
	now = now.Add(13 * time.Hour)
	if _, err := s.Token(context.Background()); !errors.Is(err, ErrNotSignedIn) {
		t.Errorf("err = %v, want ErrNotSignedIn", err)
	}
	if saved, _ := st.Load("C123"); saved != nil {
		t.Error("a dead token must be removed from the store")
	}
}

func TestSource_AutoLoginOnFirstUse(t *testing.T) {
	f := newFakeSlack(t)
	st := &memStore{}
	s := &Source{ClientID: "C123", Scopes: FullScopes, Store: st, Endpoints: f.endpoints(), Open: f.browser(true), AutoLogin: true}
	if _, err := s.Token(context.Background()); !errors.Is(err, ErrSignInPending) {
		t.Fatalf("first call: %v, want ErrSignInPending", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		tok, err := s.Token(context.Background())
		if err == nil {
			if tok != "access-1" {
				t.Errorf("token = %q", tok)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("sign-in did not finish: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if saved, _ := st.Load("C123"); saved == nil {
		t.Error("the signed-in token must be stored")
	}
}

type fixedSource struct {
	tok string
	err error
}

func (f fixedSource) Token(context.Context) (string, error) { return f.tok, f.err }

func TestTransport_SwapsOnlyThePlaceholder(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Authorization"))
	}))
	defer srv.Close()
	c := Wrap(&http.Client{}, fixedSource{tok: "live-token"})
	for _, h := range []string{"Bearer " + Placeholder, "Bearer static-token"} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
		req.Header.Set("Authorization", h)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}
	if got[0] != "Bearer live-token" || got[1] != "Bearer static-token" {
		t.Errorf("headers = %v", got)
	}

	failing := Wrap(&http.Client{}, fixedSource{err: ErrSignInPending})
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set("Authorization", "Bearer "+Placeholder)
	if _, err := failing.Do(req); !errors.Is(err, ErrSignInPending) {
		t.Errorf("err = %v, want the sign-in message to reach the caller", err)
	}
	if len(got) != 2 {
		t.Error("a request without a live token must not be sent")
	}
}

// slack-go sends the token as a form field for many methods (auth.test
// among them) and some callers put it in the query: every place must get
// the live token, and nothing else in the request may change.
func TestTransport_SwapsFormBodyAndQuery(t *testing.T) {
	var form, query, ctype string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctype = r.Header.Get("Content-Type")
		query = r.URL.Query().Get("token")
		_ = r.ParseForm()
		form = r.PostForm.Encode()
	}))
	defer srv.Close()
	c := Wrap(&http.Client{}, fixedSource{tok: "xoxe.xoxp-live"})

	resp, err := c.PostForm(srv.URL, url.Values{"token": {Placeholder}, "channel": {"C1"}})
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if form != "channel=C1&token=xoxe.xoxp-live" {
		t.Errorf("form = %q", form)
	}

	resp, err = c.Get(srv.URL + "?token=" + Placeholder + "&x=1")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if query != "xoxe.xoxp-live" {
		t.Errorf("query token = %q", query)
	}

	// A form without the placeholder passes through untouched.
	resp, err = c.PostForm(srv.URL, url.Values{"token": {"static"}, "a": {"b"}})
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if form != "a=b&token=static" || !strings.HasPrefix(ctype, "application/x-www-form-urlencoded") {
		t.Errorf("untouched form = %q (%s)", form, ctype)
	}
}

func TestFileStore_PrivateAndRoundTrip(t *testing.T) {
	s := FileStore{Dir: filepath.Join(t.TempDir(), "slk-mcp")}
	in := &Token{ClientID: "C123", AccessToken: "a", RefreshToken: "r", TeamName: "Alpha"}
	if err := s.Save(in); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(s.path("C123"))
		if err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("mode = %v, err %v; want 0600", fi.Mode().Perm(), err)
		}
	}
	out, err := s.Load("C123")
	if err != nil || out.RefreshToken != "r" {
		t.Errorf("load = %+v, %v", out, err)
	}
	if err := s.Delete("C123"); err != nil {
		t.Fatal(err)
	}
	if out, _ := s.Load("C123"); out != nil {
		t.Error("token survived Delete")
	}
	// A path-like client ID cannot escape the directory.
	if p := s.path("../../x"); filepath.Dir(p) != s.Dir {
		t.Errorf("path escaped: %s", p)
	}
}
