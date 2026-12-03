package tools

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	goslack "github.com/slack-go/slack"
)

// ADR 162 – synthetic people whose display name differs from the handle.
func ssRoster() []goslack.User {
	mk := func(id, handle, display, real string) goslack.User {
		u := goslack.User{ID: id, Name: handle, RealName: real}
		u.Profile.DisplayName = display
		u.Profile.RealName = real
		return u
	}
	return []goslack.User{
		mk("U100", "jdoe", "Jane Doe", "Jane Doe"),
		mk("U200", "alex.one", "Alex", "Alex First"),
		mk("U300", "alex.two", "Alex", "Alex Second"),
	}
}

func TestRewriteFromFilters(t *testing.T) {
	cases := []struct {
		in, want string
		note     string
	}{
		{`from:@Jane Doe deploy`, `from:<@U100> deploy`, "→ Jane Doe"},
		{`deploy from:"Jane Doe"`, `deploy from:<@U100>`, "→ Jane Doe"},
		{`from:@jdoe`, `from:<@U100>`, "→ Jane Doe"},
		{`from:Jane Doe`, `from:<@U100>`, "→ Jane Doe"},
		{`from:@Alex report`, `from:@Alex report`, "ambiguous – candidates: Alex First (<@U200>), Alex Second (<@U300>)"},
		{`from:@nobody report`, `from:@nobody report`, "no user named nobody"},
		{`from:me report`, `from:me report`, ""},
		{`from:<@U100> report`, `from:<@U100> report`, ""},
		{`in:#general report`, `in:#general report`, ""},
	}
	for _, c := range cases {
		got, notes := rewriteFromFilters(c.in, ssRoster())
		if got != c.want {
			t.Errorf("%q → %q, want %q", c.in, got, c.want)
		}
		joined := strings.Join(notes, "\n")
		if c.note == "" && joined != "" {
			t.Errorf("%q: unexpected note %q", c.in, joined)
		}
		if c.note != "" && !strings.Contains(joined, c.note) {
			t.Errorf("%q: note %q lacks %q", c.in, joined, c.note)
		}
	}
}

func TestSearchTerms(t *testing.T) {
	got := searchTerms(`from:@x in:#y "queue depth" high -noise OR after:2026-01-01 deploy*`)
	want := []string{"queue depth", "high", "deploy"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestSearchMessages_ResolvesDisplayNameFrom(t *testing.T) {
	var gotQuery string
	f := newFakeSlack(t)
	f.On("users.list", `{"ok":true,"members":[{"id":"U100","name":"jdoe","real_name":"Jane Doe","profile":{"display_name":"Jane Doe"}}]}`)
	f.OnFunc("search.messages", func(r *http.Request) string {
		gotQuery = r.Form.Get("query")
		return tmSearchBody(tmSearchMatch("C1", "alpha", "jdoe", tmReplyTS, "shipped it", ""))
	})
	h := newFakeHub(t, f)

	out := tmSearchHandler(t, h, map[string]any{"query": "from:@Jane Doe shipped"})
	if gotQuery != "from:<@U100> shipped" {
		t.Fatalf("query must reach Slack with the user id: %q", gotQuery)
	}
	tmWant(t, out, "note: from:@Jane Doe → Jane Doe", "shipped it")
}

func TestSearchMessages_LabelsPrivateShareMatch(t *testing.T) {
	hit := `{"type":"message","channel":{"id":"D1","name":"U9"},"user":"U2","username":"sam","ts":"` + tmReplyTS +
		`","text":"look at this","permalink":"","attachments":[{"is_share":true,"author_name":"Example Monitor",` +
		`"text":"Example alert header: queue depth high","fields":[{"title":"Severity","value":"high"}],` +
		`"footer":"From a private conversation","ts":"1700000000.000100"}]}`
	f := newFakeSlack(t).On("search.messages", tmSearchBody(hit))
	h := newFakeHub(t, f)

	out := tmSearchHandler(t, h, map[string]any{"query": `"queue depth"`})
	tmWant(t, out, "look at this",
		"↪ shared from a private conversation – no source link: Example alert header: queue depth high")
}

// ADR 162: a DM whose only content is a shared bot message renders every
// field and block line in get_message, not a "(+N chars)" preview.
func TestRenderFullMessage_ExpandsSharedMessage(t *testing.T) {
	a := goslack.Attachment{
		IsShare:    true,
		AuthorName: "Example Monitor",
		Text:       strings.Repeat("Summary of the example alert. ", 20),
		Fields: []goslack.AttachmentField{
			{Title: "Severity", Value: "high"},
			{Title: "Breakdown", Value: "item-a 120 · item-b 95"},
			{Title: "Who should look", Value: "the on-call rota"},
		},
		Footer: "From a private conversation",
	}
	msg := mkFullMsg("U1", "1714000000.000123", "")
	msg.Attachments = []goslack.Attachment{a}
	out := renderFullMessage(msg, nil, map[string]string{"U1": "sam"}, "ws", "@sam", "")
	for _, want := range []string{
		"↪ shared from a private conversation – no source link",
		"Severity: high", "Breakdown: item-a 120 · item-b 95", "Who should look: the on-call rota",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "chars)") {
		t.Fatalf("no preview cut on a single read:\n%s", out)
	}
}
