package auth

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"
)

// ErrSignInPending means a browser sign-in has been started and is waiting
// for the person to approve it.
var ErrSignInPending = errors.New("sign-in to Slack pending: approve slk-mcp in the browser window that just opened, then ask again")

// ErrNotSignedIn means there is no token and sign-in is not started
// automatically (headless runs).
var ErrNotSignedIn = errors.New("not signed in to Slack: run `slk-mcp login`")

// Source hands out a current access token for a signed-in user: it loads
// the stored token, refreshes it before it expires, and – when AutoLogin
// is set – opens the browser sign-in when there is nothing to refresh.
type Source struct {
	ClientID  string
	Scopes    []string
	Store     Store
	Endpoints Endpoints
	HTTP      *http.Client
	Open      func(url string) error
	AutoLogin bool
	// LoginTimeout bounds one browser sign-in (default 10 minutes).
	LoginTimeout time.Duration

	mu      sync.Mutex
	tok     *Token
	loaded  bool
	pending bool
	lastErr error
	now     func() time.Time
}

// refreshMargin renews a token this long before it expires.
const refreshMargin = 2 * time.Minute

func (s *Source) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Source) endpoints() Endpoints {
	if s.Endpoints.Token == "" {
		return SlackEndpoints
	}
	return s.Endpoints
}

func (s *Source) client() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// Token returns a usable access token.
func (s *Source) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded {
		s.loaded = true
		if t, err := s.Store.Load(s.ClientID); err == nil {
			s.tok = t
		}
	}
	if s.tok.valid(s.clock(), refreshMargin) {
		return s.tok.AccessToken, nil
	}
	if s.tok != nil && s.tok.RefreshToken != "" {
		t, err := refresh(ctx, s.client(), s.endpoints(), s.tok, s.clock())
		if err == nil {
			s.tok = t
			_ = s.Store.Save(t)
			return t.AccessToken, nil
		}
		// A refresh token lasts 30 days for PKCE apps; past that, or when
		// revoked, the only way back is a new sign-in.
		s.tok = nil
		_ = s.Store.Delete(s.ClientID)
	}
	if !s.AutoLogin {
		return "", ErrNotSignedIn
	}
	if !s.pending {
		// A sign-in that just failed (declined, timed out) is reported
		// once; the next call opens a new one rather than a browser tab
		// on every tool call.
		if err := s.lastErr; err != nil {
			s.lastErr = nil
			return "", err
		}
		s.startLogin()
	}
	return "", ErrSignInPending
}

// startLogin runs one browser sign-in in the background. Caller holds mu.
func (s *Source) startLogin() {
	s.pending = true
	s.lastErr = nil
	timeout := s.LoginTimeout
	if timeout == 0 {
		timeout = 10 * time.Minute
	}
	l := &Login{ClientID: s.ClientID, Scopes: s.Scopes, Endpoints: s.endpoints(), HTTP: s.client(), Open: s.Open}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		t, err := l.Run(ctx)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.pending = false
		if err != nil {
			s.lastErr = err
			return
		}
		s.tok = t
		_ = s.Store.Save(t)
	}()
}

// Set installs a token obtained elsewhere (the `login` command) and saves it.
func (s *Source) Set(t *Token) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tok, s.loaded = t, true
	return s.Store.Save(t)
}
