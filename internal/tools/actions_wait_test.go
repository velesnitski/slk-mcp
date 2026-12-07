package tools

import (
	"context"
	"strings"
	"testing"
)

// ADR 164: "I am waiting on a third party" in a DM is not an ask of the
// operator; an ask whose writer then names another source is settled.
func TestRunMyActions_WaitingOnThirdParty(t *testing.T) {
	f := uaNewFakeSlack(t)
	f.On("auth.test", uaAuthOK)
	f.uaUsers(map[string]string{"U2": "alice"})
	waitTS := uaTS(-30*3600, 100)
	srcTS := uaTS(-30*3600+60, 200)
	askTS := uaTS(-26*3600, 300)
	srcTS2 := uaTS(-26*3600+90, 400)
	f.uaSearchByQuery(t, map[string][]map[string]any{
		"to:me": {
			uaHit("D2", "U2", waitTS, "U2", "я жду финальные договора чтобы направить", ""),
			uaHit("D2", "U2", askTS, "U2", "жду от тебя подписанные акты", ""),
		},
	})
	f.uaHistory(t, map[string][]map[string]any{
		"D2": {
			uaMsg(srcTS2, "U2", "хотя нет, осталось получить от the vendor", nil),
			uaMsg(askTS, "U2", "жду от тебя подписанные акты", nil),
			uaMsg(srcTS, "U2", "мы уже все правки внесли – осталось только получить от the vendor", nil),
			uaMsg(waitTS, "U2", "я жду финальные договора чтобы направить", nil),
		},
	})
	h := uaHub(t, f)
	p := actionDefaults()
	p.due = "all"
	out := resultText(h.runMyActions(context.Background(), p, ""))
	if strings.Contains(out, "On you") || strings.Contains(out, "договора") || strings.Contains(out, "акты") {
		t.Fatalf("waiting on a third party is not on you:\n%s", out)
	}
	if !strings.Contains(out, "1 done or answered") {
		t.Fatalf("the ask whose source is someone else is settled:\n%s", out)
	}
}

// ADR 164: "could we pls add @alice / @bob" is done once both are members.
func TestRunMyActions_AddRequestDoneWhenMembers(t *testing.T) {
	addTS := uaTS(-30*3600, 100)
	otherTS := uaTS(-29*3600, 200)
	run := func(members string) (string, *uaFakeSlack) {
		f := uaNewFakeSlack(t)
		f.On("auth.test", uaAuthOK)
		f.uaUsers(map[string]string{"U2": "alice", "U3": "bob"})
		f.uaSearchByQuery(t, map[string][]map[string]any{
			"from:me": {
				uaHit("C1", "general", addTS, "U1", "could we pls add <@U2> / <@U3>", ""),
				uaHit("C1", "general", otherTS, "U1", "pls invite <@U2> to the sync", ""),
			},
		})
		if members != "" {
			f.On("conversations.members", `{"ok":true,"members":[`+members+`],"response_metadata":{"next_cursor":""}}`)
		} else {
			f.OnError("conversations.members", "missing_scope")
		}
		return resultText(uaHub(t, f).runMyActions(context.Background(), actionDefaults(), "")), f
	}
	out, f := run(`"U1","U2","U3"`)
	if strings.Contains(out, "could we pls add") || !strings.Contains(out, "2 done or answered") {
		t.Fatalf("everyone mentioned is a member: done:\n%s", out)
	}
	if n := f.CountOf("conversations.members"); n != 1 {
		t.Fatalf("members read %d times, want once per channel", n)
	}
	out, _ = run(`"U1","U2"`)
	if !strings.Contains(out, "could we pls add") || strings.Contains(out, "invite") {
		t.Fatalf("only the request whose people are all members is done:\n%s", out)
	}
	out, _ = run("")
	if !strings.Contains(out, "could we pls add") || !strings.Contains(out, "invite") {
		t.Fatalf("a failed members read leaves the items open:\n%s", out)
	}
}
