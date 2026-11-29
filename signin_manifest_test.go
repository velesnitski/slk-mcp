package main

import (
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/velesnitski/slk-mcp/internal/auth"
)

// TestSignInManifests keeps the sign-in manifests (ADR 159) honest: PKCE
// on, the port-less localhost redirect the login flow uses, and exactly
// the scopes of the matching token manifest and of the scope list the
// sign-in requests – a sign-in may only ask for scopes the app declares.
func TestSignInManifests(t *testing.T) {
	cases := []struct {
		signin, token string
		requested     []string
	}{
		{"slack-app-manifest.signin.yaml", "slack-app-manifest.yaml", auth.FullScopes},
		{"slack-app-manifest.signin.readonly.yaml", "slack-app-manifest.readonly.yaml", auth.ReadOnlyScopes},
	}
	for _, c := range cases {
		b, err := os.ReadFile(c.signin)
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		for _, want := range []string{"pkce_enabled: true", "- http://localhost" + auth.CallbackPath + "\n"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", c.signin, want)
			}
		}
		got := sorted(manifestScopes(t, c.signin))
		if want := sorted(manifestScopes(t, c.token)); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s scopes differ from %s:\n got %v\nwant %v", c.signin, c.token, got, want)
		}
		req := append([]string(nil), c.requested...)
		sort.Strings(req)
		if strings.Join(got, ",") != strings.Join(req, ",") {
			t.Errorf("%s scopes differ from the scopes the sign-in requests:\n manifest %v\n request  %v", c.signin, got, req)
		}
	}
}

func sorted(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
