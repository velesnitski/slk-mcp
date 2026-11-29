package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/velesnitski/slk-mcp/internal/auth"
	"github.com/velesnitski/slk-mcp/internal/config"
)

// Sign in with Slack (ADR 159). With SLACK_CLIENT_ID and no user token the
// configuration carries auth.Placeholder; attachSignIn gives it a token
// source that loads, refreshes and – in the MCP server – starts the browser
// sign-in on first use.

func signInStore() auth.Store {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return auth.DefaultStore(filepath.Join(dir, "slk-mcp"))
}

func newSignInSource(cfg *config.Config, autoLogin bool) *auth.Source {
	return &auth.Source{
		ClientID:  cfg.ClientID,
		Scopes:    auth.ScopesFor(cfg.ReadOnly),
		Store:     signInStore(),
		AutoLogin: autoLogin,
	}
}

// attachSignIn wires the token source when the configuration is signed in.
func attachSignIn(cfg *config.Config, autoLogin bool) {
	if cfg.ClientID == "" || cfg.UserToken != auth.Placeholder {
		return
	}
	cfg.UserTokenSource = newSignInSource(cfg, autoLogin)
}

// isAuthCommand reports whether the command line is `login` or `logout`.
func isAuthCommand(args []string) bool {
	return len(args) > 0 && (args[0] == "login" || args[0] == "logout")
}

// runAuthCommand signs in or out from a terminal and returns the exit code.
func runAuthCommand(args []string, stdout, stderr io.Writer) int {
	cfg := config.Load()
	if cfg.ClientID == "" {
		fmt.Fprintln(stderr, "slk-mcp: set SLACK_CLIENT_ID to the Client ID of your Slack app (docs/INSTALL.md)")
		return exitUsage
	}
	src := newSignInSource(cfg, false)
	if args[0] == "logout" {
		if err := src.Store.Delete(cfg.ClientID); err != nil {
			fmt.Fprintln(stderr, "slk-mcp:", err)
			return exitToolError
		}
		fmt.Fprintln(stdout, "Signed out: the stored Slack token is removed.")
		return exitOK
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	ctx, stop := context.WithTimeout(ctx, 10*time.Minute)
	defer stop()
	l := &auth.Login{
		ClientID: cfg.ClientID,
		Scopes:   auth.ScopesFor(cfg.ReadOnly),
		Open:     auth.OpenBrowser,
		Notify: func(u string) {
			fmt.Fprintln(stdout, "Approve slk-mcp in the browser window that opened. If none did, open:")
			fmt.Fprintln(stdout, u)
		},
	}
	t, err := l.Run(ctx)
	if err != nil {
		fmt.Fprintln(stderr, "slk-mcp:", err)
		return exitToolError
	}
	if err := src.Set(t); err != nil {
		fmt.Fprintln(stderr, "slk-mcp: signed in, but the token could not be stored:", err)
		return exitToolError
	}
	fmt.Fprintf(stdout, "Signed in to %s. The token is stored in the system credential store and renews itself.\n", t.TeamName)
	return exitOK
}
