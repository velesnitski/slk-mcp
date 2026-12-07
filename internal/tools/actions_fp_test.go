package tools

import (
	"context"
	"strings"
	"testing"

	goslack "github.com/slack-go/slack"

	"github.com/velesnitski/slk-mcp/internal/actions"
)

// ADR 163: a request made in a 1:1 DM's thread is answered by the
// counterpart's later message at the DM's top level.
func TestRunMyActions_DMAnsweredOutsideTheThread(t *testing.T) {
	f := uaNewFakeSlack(t)
	f.On("auth.test", uaAuthOK)
	f.uaUsers(map[string]string{"U2": "alice"})
	rootTS := uaTS(-52*3600, 100) // her message, the thread root
	askTS := uaTS(-50*3600, 200)  // my question in its thread
	pingTS := uaTS(-49*3600, 300) // my top-level nudge
	ansTS := uaTS(-48*3600, 400)  // her top-level answer
	permalink := "https://x.slack.com/archives/D2/p2?thread_ts=" + rootTS
	f.uaSearchByQuery(t, map[string][]map[string]any{
		"from:me": {uaHit("D2", "U2", askTS, "U1", "can you check the numbers, how accurate is that?", permalink)},
	})
	f.uaHistory(t, map[string][]map[string]any{
		"D2": {
			uaMsg(ansTS, "U2", "yes, thank you", nil),
			uaMsg(pingTS, "U1", "good?", nil),
			uaMsg(rootTS, "U2", "here are the numbers", map[string]any{"thread_ts": rootTS, "reply_count": 1}),
		},
	})
	f.uaReplies(t, map[string][]map[string]any{
		rootTS: {
			uaMsg(rootTS, "U2", "here are the numbers", map[string]any{"thread_ts": rootTS}),
			uaMsg(askTS, "U1", "can you check the numbers, how accurate is that?", map[string]any{"thread_ts": rootTS}),
		},
	})
	h := uaHub(t, f)
	p := actionDefaults()
	p.due = "all"
	out := resultText(h.runMyActions(context.Background(), p, ""))
	if strings.Contains(out, "how accurate") || !strings.Contains(out, "1 done or answered") {
		t.Fatalf("the top-level answer settles the question asked in the thread:\n%s", out)
	}
}

// ADR 163: a reply the counterpart left in another thread of the DM
// answers too; the item's own thread is not counted twice.
func TestPeerAnswered_OtherThread(t *testing.T) {
	var it actionItem
	it.kind, it.dm, it.ts = actions.Waiting, true, 100
	it.hit.Channel.ID, it.hit.Channel.Name = "D2", "U2"
	it.hit.Timestamp, it.root = "100.000000", "100.000000"
	msg := func(ts, user string, replies int, latest string, users ...string) goslack.Message {
		var m goslack.Message
		m.Timestamp, m.User, m.ReplyCount, m.LatestReply, m.ReplyUsers = ts, user, replies, latest, users
		return m
	}
	// Only the item's own thread and an older message: still open.
	if o := peerAnswered([]goslack.Message{msg("100.000000", "U1", 1, "150.000000", "U2"), msg("90.000000", "U2", 0, "")}, &it, "U1"); o.Status != actions.Open {
		t.Fatalf("the own thread and older messages settle nothing: %+v", o)
	}
	o := peerAnswered([]goslack.Message{msg("50.000000", "U1", 2, "180.000000", "U1", "U2")}, &it, "U1")
	if o.Status != actions.Answered || o.By != "U2" || o.At != 180 {
		t.Fatalf("a later reply in another thread answers it: %+v", o)
	}
	// Someone else's reply in a thread is not the counterpart's.
	if o := peerAnswered([]goslack.Message{msg("50.000000", "U1", 1, "180.000000", "U3")}, &it, "U1"); o.Status != actions.Open {
		t.Fatalf("only the counterpart answers a 1:1 request: %+v", o)
	}
}

// ADR 163: a reaction from the addressee acknowledges a request without an
// explicit request phrase; "pls" keeps one open.
func TestRunMyActions_ReactionAcknowledges(t *testing.T) {
	f := uaNewFakeSlack(t)
	f.On("auth.test", uaAuthOK)
	f.uaUsers(map[string]string{"U3": "bob"})
	noteTS := uaTS(-30*3600, 100)
	askTS := uaTS(-30*3600, 200)
	eyes := map[string]any{"reactions": []map[string]any{{"name": "eyes", "users": []string{"U3"}, "count": 1}}}
	f.uaSearchByQuery(t, map[string][]map[string]any{
		"from:me": {
			uaHit("D3", "U3", noteTS, "U1", "the script sends a plain request, do we need a proxy for it?", ""),
			uaHit("C1", "general", askTS, "U1", "could we pls add <@U3> to the rota", ""),
		},
	})
	f.uaHistory(t, map[string][]map[string]any{
		"D3": {uaMsg(noteTS, "U1", "the script sends a plain request, do we need a proxy for it?", eyes)},
	})
	f.uaReplies(t, map[string][]map[string]any{
		askTS: {uaMsg(askTS, "U1", "could we pls add <@U3> to the rota", eyes)},
	})
	h := uaHub(t, f)
	out := resultText(h.runMyActions(context.Background(), actionDefaults(), ""))
	if strings.Contains(out, "plain request") {
		t.Fatalf("an :eyes: from the addressee acknowledges the remark:\n%s", out)
	}
	if !strings.Contains(out, "### Waiting on others — ping (1)") || !strings.Contains(out, "to the rota") {
		t.Fatalf("an explicit request stays on the ping list:\n%s", out)
	}
	p := actionDefaults()
	p.due = "all"
	all := resultText(h.runMyActions(context.Background(), p, ""))
	if !strings.Contains(all, "bob reacted :eyes:") {
		t.Fatalf("due=all shows the acknowledging reaction:\n%s", all)
	}
}

// ADR 163: the same templated request posted on several days is one item.
func TestRunMyActions_CollapsesRecurringPosts(t *testing.T) {
	f := uaNewFakeSlack(t)
	f.On("auth.test", uaAuthOK)
	f.uaUsers(map[string]string{"U3": "bob"})
	oldTS := uaTS(-74*3600, 100)
	midTS := uaTS(-50*3600, 200)
	newTS := uaTS(-26*3600, 300)
	text := func(n string) string {
		return "dashboard 1 · report " + n + " · traffic in the thread Pls Review and Assign <@U3>\nsecond line " + n
	}
	f.uaSearchByQuery(t, map[string][]map[string]any{
		"from:me": {
			uaHit("C1", "general", newTS, "U1", text("03.12"), "https://x.slack.com/archives/C1/p3"),
			uaHit("C1", "general", midTS, "U1", text("02.12"), "https://x.slack.com/archives/C1/p2"),
			uaHit("C1", "general", oldTS, "U1", text("01.12"), "https://x.slack.com/archives/C1/p1"),
			uaHit("C1", "general", oldTS[:len(oldTS)-1]+"9", "U1", "dashboard 2 is down, pls check <@U3>", ""),
		},
	})
	h := uaHub(t, f)
	out := resultText(h.runMyActions(context.Background(), actionDefaults(), ""))
	if n := strings.Count(out, "traffic in the thread"); n != 1 {
		t.Fatalf("a recurring post is listed once, got %d:\n%s", n, out)
	}
	if !strings.Contains(out, "report 03.12") || !strings.Contains(out, "(+2 earlier)") {
		t.Fatalf("the newest copy is kept and counts the older ones:\n%s", out)
	}
	if !strings.Contains(out, "dashboard 2 is down") {
		t.Fatalf("a different request is not folded in:\n%s", out)
	}
}

func TestTemplateLine(t *testing.T) {
	a := templateLine("Dashboard 1 ·  12.01 traffic\nmore")
	b := templateLine("dashboard 7 · 13.01   traffic")
	if a != b || a == "" {
		t.Fatalf("%q != %q", a, b)
	}
}
