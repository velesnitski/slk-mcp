package auth

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Placeholder stands in for the user token in a signed-in configuration.
// Code built for a static token sends it wherever it sends a token – the
// Authorization header, or a "token" form field or query parameter, as
// many slack-go methods do – and Transport swaps in the live access token
// just before the request leaves, so the real token can rotate underneath.
// It is not credential-shaped on purpose.
const Placeholder = "slk-mcp-signin-placeholder"

// maxFormBody bounds how much of a form body Transport reads to look for
// the placeholder; Slack Web API forms are small.
const maxFormBody = 1 << 20

// TokenSource supplies the live token.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// Transport replaces the placeholder with the live token.
type Transport struct {
	Base   http.RoundTripper
	Source TokenSource
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	inHeader := strings.Contains(req.Header.Get("Authorization"), Placeholder)
	inQuery := strings.Contains(req.URL.RawQuery, Placeholder)
	var body []byte
	inBody := false
	if req.Body != nil && req.Body != http.NoBody && isForm(req) && req.ContentLength <= maxFormBody {
		b, err := io.ReadAll(io.LimitReader(req.Body, maxFormBody+1))
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
		body = b
		inBody = bytes.Contains(b, []byte(Placeholder))
		if !inBody && !inHeader && !inQuery {
			// The body was consumed: send a clone carrying it, never
			// the caller's request (a RoundTripper must not modify it).
			r := req.Clone(req.Context())
			r.Body = io.NopCloser(bytes.NewReader(b))
			r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(b)), nil }
			return base.RoundTrip(r)
		}
	}
	if !inHeader && !inQuery && !inBody {
		return base.RoundTrip(req)
	}

	tok, err := t.Source.Token(req.Context())
	if err != nil {
		return nil, err
	}
	r := req.Clone(req.Context())
	if inHeader {
		r.Header.Set("Authorization", strings.Replace(req.Header.Get("Authorization"), Placeholder, tok, 1))
	}
	esc := url.QueryEscape(tok)
	if inQuery {
		u := *req.URL
		u.RawQuery = strings.ReplaceAll(u.RawQuery, Placeholder, esc)
		r.URL = &u
	}
	if body != nil {
		nb := bytes.ReplaceAll(body, []byte(Placeholder), []byte(esc))
		r.Body = io.NopCloser(bytes.NewReader(nb))
		r.ContentLength = int64(len(nb))
		r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(nb)), nil }
	}
	return base.RoundTrip(r)
}

func isForm(req *http.Request) bool {
	return strings.HasPrefix(req.Header.Get("Content-Type"), "application/x-www-form-urlencoded")
}

// Wrap returns a copy of c whose requests get the live token.
func Wrap(c *http.Client, src TokenSource) *http.Client {
	if c == nil {
		c = &http.Client{}
	}
	cp := *c
	cp.Transport = &Transport{Base: c.Transport, Source: src}
	return &cp
}
