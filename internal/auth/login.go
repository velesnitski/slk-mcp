package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// CallbackPath is the redirect path; the sign-in manifests register
// http://localhost/slk-mcp/callback without a port, which Slack matches
// against any port.
const CallbackPath = "/slk-mcp/callback"

// Login runs the browser half of the sign-in: a one-shot callback server on
// localhost, the consent page in the browser, and the code exchange.
type Login struct {
	ClientID  string
	Scopes    []string // user scopes to request
	Endpoints Endpoints
	HTTP      *http.Client
	// Open shows the consent URL to the person. Default: the system browser.
	Open func(url string) error
	// Notify, when set, receives the consent URL as well, so a terminal can
	// print it for a browser that did not open.
	Notify func(url string)
}

// Run waits for the person to approve in Slack, or for ctx to end.
func (l *Login) Run(ctx context.Context) (*Token, error) {
	if l.ClientID == "" {
		return nil, errors.New("sign-in needs the Slack app's Client ID (SLACK_CLIENT_ID)")
	}
	ep := l.Endpoints
	if ep.Authorize == "" {
		ep = SlackEndpoints
	}
	hc := l.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	open := l.Open
	if open == nil {
		open = OpenBrowser
	}

	verifier, err := newVerifier()
	if err != nil {
		return nil, err
	}
	state, err := randomString()
	if err != nil {
		return nil, err
	}

	// Slack redirects to "localhost", which a browser may resolve to the
	// IPv4 or the IPv6 loopback: listen on both, same port.
	ln4, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("sign-in: cannot listen on localhost: %w", err)
	}
	port := ln4.Addr().(*net.TCPAddr).Port
	listeners := []net.Listener{ln4}
	if ln6, err := net.Listen("tcp", fmt.Sprintf("[::1]:%d", port)); err == nil {
		listeners = append(listeners, ln6)
	}
	redirect := fmt.Sprintf("http://localhost:%d%s", port, CallbackPath)

	type result struct {
		code string
		err  error
	}
	done := make(chan result, 1)
	mux := http.NewServeMux()
	mux.HandleFunc(CallbackPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var res result
		switch {
		case q.Get("state") != state:
			res.err = errors.New("sign-in: the answer did not match this request (state mismatch); start again")
		case q.Get("error") != "":
			res.err = fmt.Errorf("sign-in: Slack answered %q", q.Get("error"))
		case q.Get("code") == "":
			res.err = errors.New("sign-in: Slack sent no code")
		default:
			res.code = q.Get("code")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if res.err != nil {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, page, "Sign-in failed", html.EscapeString(res.err.Error()))
		} else {
			fmt.Fprintf(w, page, "Signed in to Slack", "You can close this tab and go back to Claude.")
		}
		select {
		case done <- res:
		default:
		}
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	for _, ln := range listeners {
		go func(ln net.Listener) { _ = srv.Serve(ln) }(ln)
	}
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	consent := ep.Authorize + "?" + url.Values{
		"client_id":             {l.ClientID},
		"user_scope":            {strings.Join(l.Scopes, ",")},
		"redirect_uri":          {redirect},
		"state":                 {state},
		"code_challenge":        {challenge(verifier)},
		"code_challenge_method": {"S256"},
	}.Encode()
	if l.Notify != nil {
		l.Notify(consent)
	}
	if err := open(consent); err != nil && l.Notify == nil {
		return nil, fmt.Errorf("sign-in: cannot open a browser (%v); open this link yourself: %s", err, consent)
	}

	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("sign-in: no answer from Slack: %w", ctx.Err())
	case res := <-done:
		if res.err != nil {
			return nil, res.err
		}
		return exchange(ctx, hc, ep, l.ClientID, res.code, verifier, redirect)
	}
}

const page = `<!doctype html><meta charset="utf-8"><title>slk-mcp</title>
<body style="font:16px system-ui,sans-serif;max-width:32rem;margin:4rem auto;padding:0 1rem">
<h1 style="font-size:1.4rem">%s</h1><p>%s</p></body>`

func randomString() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// OpenBrowser opens a URL in the system browser.
func OpenBrowser(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	return cmd.Start()
}
