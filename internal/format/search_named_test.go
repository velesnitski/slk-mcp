package format

import (
	"strings"
	"testing"

	goslack "github.com/slack-go/slack"
)

// ADR 161: a DM message read from history has no username and its
// conversation has no name; both resolve to the person.
func TestSearchResultNamed_DMFromHistory(t *testing.T) {
	var m goslack.SearchMessage
	m.User = "U0AAAAAAA2"
	m.Text = "updated, see the PR"
	m.Timestamp = "1795000000.000100"
	m.Channel.ID = "D0AAAAAAA1"
	m.Channel.Name = "U0AAAAAAA2"
	names := map[string]string{"U0AAAAAAA2": "pat"}

	got := SearchResultNamed(m, names)
	if !strings.Contains(got, "@pat ") || !strings.Contains(got, "(pat)") {
		t.Errorf("line = %q, want the DM labelled @pat and the author (pat)", got)
	}
	if strings.Contains(got, "()") || strings.Contains(got, "U0AAAAAAA2") {
		t.Errorf("line still shows an empty author or a raw ID: %q", got)
	}

	// Without names it falls back to the ID rather than an empty author.
	if got := SearchResult(m); !strings.Contains(got, "(U0AAAAAAA2)") {
		t.Errorf("unnamed line = %q", got)
	}
}
