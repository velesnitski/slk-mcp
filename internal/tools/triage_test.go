package tools

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	goslack "github.com/slack-go/slack"
)

// ADR 171: links and own reactions on mentions, canvases by link, the
// word-form hint, and a sweep that keeps what it read.

func TestRunMentions_LineCarriesALinkAndTheOperatorsOwnReaction(t *testing.T) {
	f := uaNewFakeSlack(t)
	mine, theirs := uaTS(-900, 100), uaTS(-800, 100)
	link := "https://example.slack.com/archives/C0000001/p1"
	f.On("auth.test", uaAuthOK)
	f.uaSearchByQuery(t, map[string][]map[string]any{"to:me": {
		uaHit("D1", "U2", mine, "U2", "first ask", link),
		uaHit("D2", "U3", theirs, "U3", "second ask", link),
	}})
	f.uaHistory(t, map[string][]map[string]any{})
	react := func(users ...string) map[string]any {
		return map[string]any{"reactions": []map[string]any{{"name": "eyes", "count": len(users), "users": users}}}
	}
	f.uaReplies(t, map[string][]map[string]any{
		mine:   {uaMsg(mine, "U2", "first ask", react("U1", "U3"))},
		theirs: {uaMsg(theirs, "U3", "second ask", react("U2"))},
	})
	p := uaMentionDefaults()
	p.pendingOnly, p.dmHistory = true, false

	out := resultText(uaHub(t, f).runMentions(context.Background(), p, ""))

	if strings.Count(out, link) != 2 {
		t.Fatalf("every hit needs its link:\n%s", out)
	}
	if strings.Count(out, "you reacted :eyes:") != 1 {
		t.Fatalf("only the operator's own reaction is marked:\n%s", out)
	}
	if strings.Index(out, "you reacted") < strings.Index(out, "first ask") {
		t.Fatalf("the reaction is on the wrong line:\n%s", out)
	}
}

func TestDMHit_LinkUsesTheWorkspaceHost(t *testing.T) {
	var ch goslack.Channel
	ch.ID = "D0000001"
	got := dmHit(ch, uaMsgOf("1700000000.000100", "U2", "hi"), "", "https://example.slack.com/").Permalink
	if got != "https://example.slack.com/archives/D0000001/p1700000000000100" {
		t.Fatalf("got %q", got)
	}
}

func TestSearch_NoHitsHintsAtWordFormsForCyrillicOnly(t *testing.T) {
	for q, want := range map[string]bool{
		"релиз":                true,
		"from:@иван release":   false, // an operator is not a searched word
		"release after:2026-1": false,
	} {
		if got := wordFormHint(q) != ""; got != want {
			t.Errorf("%q: hint=%v, want %v", q, got, want)
		}
	}
}

func TestReadCanvas_ByLinkOrID(t *testing.T) {
	const id = "F0000001"
	for name, args := range map[string]map[string]any{
		"id":              {"canvas": id},
		"link":            {"canvas": "https://example.slack.com/docs/T0000001/" + id},
		"link as channel": {"channel": "https://example.slack.com/docs/T0000001/" + id + "?focus=1"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeSlack(t)
			url := dcCanvasBody(f, "dl/F1", "Agenda")
			f.On("files.info", `{"ok":true,"file":{"id":"`+id+`","title":"Notes","filetype":"quip","url_private_download":"`+url+`"}}`)
			res := dcCallTool(t, newFakeHub(t, f), "read_canvas", args)
			if res.IsError || res.Text() != "# Notes\n\nAgenda" {
				t.Fatalf("got %q", res.Text())
			}
			if f.Called("conversations.list") {
				t.Error("a direct reference needs no channel lookup")
			}
		})
	}
}

func TestReadCanvas_RefusesWhatIsNotACanvas(t *testing.T) {
	f := newFakeSlack(t)
	f.On("files.info", `{"ok":true,"file":{"id":"F0000001","filetype":"pdf","mimetype":"application/pdf"}}`)
	h := newFakeHub(t, f)
	for want, args := range map[string]map[string]any{
		"pdf file, not a canvas": {"canvas": "F0000001"},
		"not a canvas link":      {"canvas": "notes", "channel": "alpha"},
	} {
		if res := dcCallTool(t, h, "read_canvas", args); !res.IsError || !strings.Contains(res.Text(), want) {
			t.Errorf("want error %q, got %q", want, res.Text())
		}
	}
}

func TestUnreadSummary_CutUnreadPassStillShowsWhatItRead(t *testing.T) {
	fastSweep(t)
	f := uaNewFakeSlack(t)
	f.On("auth.test", uaAuthOK)
	f.uaNoSearch()
	f.uaNoCanvas()
	f.uaUsers(map[string]string{"U1": "Alex", "U2": "Sam"})
	seen := map[string]any{"last_read": "1700000000.000000"}
	f.uaConversations(t, uaChannel("C1", "alpha", nil), uaChannel("C2", "slow", nil))
	f.uaInfo(t, map[string]map[string]any{"C1": uaChannel("C1", "alpha", seen), "C2": uaChannel("C2", "slow", seen)})
	page := uaJSON(t, map[string]any{"ok": true, "messages": []map[string]any{uaMsg(uaTS(-120, 300), "U2", "already read this", nil)}})
	f.OnFunc("conversations.history", func(r *http.Request) string {
		if r.Form.Get("channel") == "C2" {
			return stall(r)
		}
		return page
	})
	p := uaUnreadDefaults()
	p.afterTS = uaTS(-3600, 0)

	start := time.Now()
	out := resultText(uaHub(t, f, withSweepTimeout(1)).runUnreadSummary(context.Background(), p, ""))

	if time.Since(start) > 2*time.Second {
		t.Fatal("the deadline did not bound the sweep")
	}
	for _, want := range []string{"already read this", "not finished: unread", "cursor: " + p.afterTS} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}
