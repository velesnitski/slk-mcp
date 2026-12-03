package format

import (
	"encoding/json"
	"strings"
	"testing"

	goslack "github.com/slack-go/slack"
)

// privateAlertShare is a bot alert shared into a DM from a conversation
// the reader cannot open: is_share, no permalink, the body split across
// text, fields and blocks. All values are synthetic.
func privateAlertShare() goslack.Attachment {
	var blocks goslack.Blocks
	_ = json.Unmarshal([]byte(`[
		{"type":"header","text":{"type":"plain_text","text":"Example alert: queue depth high"}},
		{"type":"section","text":{"type":"mrkdwn","text":"per-item: item-a 120, item-b 95, item-c 40"}},
		{"type":"context","elements":[{"type":"mrkdwn","text":"who should look: the on-call rota"}]}
	]`), &blocks)
	return goslack.Attachment{
		IsShare:    true,
		AuthorName: "Example Monitor",
		Text:       strings.Repeat("Summary line of the example alert. ", 12),
		Fields: []goslack.AttachmentField{
			{Title: "Severity", Value: "high"},
			{Title: "Window", Value: "last 15 minutes"},
		},
		Footer: "From a private conversation",
		Blocks: blocks,
		Ts:     json.Number("1700000000.000100"),
	}
}

func TestExpandShared_EveryFieldAndBlockPresent(t *testing.T) {
	out := ExpandShared([]goslack.Attachment{privateAlertShare()}, nil, SharedPayloadBudget)
	for _, want := range []string{
		PrivateShareLabel,
		"Summary line of the example alert.",
		"Severity: high",
		"Window: last 15 minutes",
		"Example alert: queue depth high",
		"per-item: item-a 120, item-b 95, item-c 40",
		"who should look: the on-call rota",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "chars)") || strings.Contains(out, "truncated") {
		t.Fatalf("under budget nothing is cut:\n%s", out)
	}
}

func TestExpandShared_BudgetFooter(t *testing.T) {
	a := privateAlertShare()
	a.Text = strings.Repeat("x", 5000)
	out := ExpandShared([]goslack.Attachment{a}, nil, 100)
	if !strings.Contains(out, "[truncated at 100 of ") {
		t.Fatalf("an over-budget expansion must say where it cut:\n%s", out)
	}
}

func TestIsPrivateShare(t *testing.T) {
	if !IsPrivateShare(privateAlertShare()) {
		t.Fatal("a share without a permalink is private")
	}
	pub := forward("U1", "Dana", "hi")
	if IsPrivateShare(pub) {
		t.Fatal("a forward with an /archives/ permalink is reachable")
	}
	if IsPrivateShare(goslack.Attachment{Text: "bot card"}) {
		t.Fatal("a bot card is not a share")
	}
}

func TestMessageLineExpanded_DigestKeepsPreview(t *testing.T) {
	msg := goslack.Message{Msg: goslack.Msg{
		Timestamp:   "1700000100.000000",
		User:        "U_ME",
		Attachments: []goslack.Attachment{privateAlertShare()},
	}}
	digest := MessageLine(msg, "me")
	if strings.Contains(digest, "who should look") {
		t.Fatalf("a digest line keeps the short preview:\n%s", digest)
	}
	single := MessageLineExpanded(msg, "me", nil, false)
	for _, want := range []string{"Severity: high", "who should look: the on-call rota", PrivateShareLabel} {
		if !strings.Contains(single, want) {
			t.Fatalf("single read must expand %q:\n%s", want, single)
		}
	}
	if strings.Contains(single, "chars)") {
		t.Fatalf("single read must not show the preview cut:\n%s", single)
	}
}

func TestSharedMatch(t *testing.T) {
	atts := []goslack.Attachment{privateAlertShare()}
	got := SharedMatch(atts, []string{"queue", "depth"}, nil, 300)
	if !strings.HasPrefix(got, PrivateShareLabel+": ") || !strings.Contains(got, "queue depth") {
		t.Fatalf("got %q", got)
	}
	if SharedMatch(atts, []string{"absent-word"}, nil, 300) != "" {
		t.Fatal("no match → no line")
	}
	if SharedMatch(atts, nil, nil, 300) != "" {
		t.Fatal("no terms → no line")
	}
}
