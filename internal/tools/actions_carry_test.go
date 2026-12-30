package tools

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/velesnitski/slk-mcp/internal/config"
)

const carryText = "Алиса, посмотри пожалуйста отчёт"

// carryFixture is an unanswered request that the search returns only
// while *inSearch is true.
func carryFixture(t *testing.T) (f *uaFakeSlack, h *Hub, key string, inSearch *bool) {
	t.Helper()
	f = uaNewFakeSlack(t)
	f.On("auth.test", uaAuthOK)
	f.uaUsers(map[string]string{"U2": "alice"})
	ts := uaTS(-30*3600, 200)
	on := true
	hit := uaJSON(t, map[string]any{"ok": true, "messages": map[string]any{
		"matches": []map[string]any{uaHit("D0TEST002", "U2", ts, "U1", carryText, "")},
		"total":   1, "paging": map[string]any{"pages": 1},
	}})
	f.OnFunc("search.messages", func(r *http.Request) string {
		if on && strings.Contains(r.Form.Get("query"), "from:me") {
			return hit
		}
		return `{"ok":true,"messages":{"matches":[],"total":0,"paging":{"pages":0}}}`
	})
	f.uaHistory(t, map[string][]map[string]any{"D0TEST002": {uaMsg(ts, "U1", carryText, nil)}})
	dir := t.TempDir()
	return f, uaHub(t, f, func(c *config.Config) { c.StateDir = dir }), "D0TEST002/" + ts, &on
}

// ADR 168: an open item the search no longer returns is still listed, and
// the state file holds no message text.
func TestMyActions_CarriesOpenItem(t *testing.T) {
	_, h, key, inSearch := carryFixture(t)
	callMyActions(t, h, nil)
	raw, err := os.ReadFile(h.openItemsPath())
	if err != nil || !strings.Contains(string(raw), key) || strings.Contains(string(raw), "отчёт") {
		t.Fatalf("state holds the key and no text: %v\n%s", err, raw)
	}
	*inSearch = false
	for run := 1; run <= 2; run++ {
		out := callMyActions(t, h, nil)
		if !strings.Contains(out, "посмотри") || !strings.Contains(out, "you asked alice") || !strings.Contains(out, "1 known item(s) outside the search") {
			t.Fatalf("run %d: open item vanished:\n%s", run, out)
		}
	}
}

// ADR 168: an answer settles a carried item and forgets it.
func TestMyActions_CarriedItemSettles(t *testing.T) {
	f, h, key, inSearch := carryFixture(t)
	callMyActions(t, h, nil)
	*inSearch = false
	_, ts, _ := strings.Cut(key, "/")
	root := uaMsg(ts, "U1", carryText, nil)
	full := uaJSON(t, map[string]any{"ok": true, "messages": []map[string]any{uaMsg(uaTS(-3600, 300), "U2", "готово", nil), root}})
	only := uaJSON(t, map[string]any{"ok": true, "messages": []map[string]any{root}})
	f.OnFunc("conversations.history", func(r *http.Request) string {
		if r.Form.Get("latest") == ts {
			return only
		}
		return full
	})
	if out := callMyActions(t, h, nil); strings.Contains(out, "посмотри") {
		t.Fatalf("an answered item is not listed:\n%s", out)
	}
	if got := h.loadCarried(time.Now()); len(got) != 0 {
		t.Fatalf("a settled item is forgotten, got %v", got)
	}
}

// ADR 168: a deleted message is forgotten; a failed read is kept and said.
func TestMyActions_CarriedReadFailures(t *testing.T) {
	f, h, _, inSearch := carryFixture(t)
	callMyActions(t, h, nil)
	*inSearch = false
	f.OnError("conversations.history", "internal_error")
	if out := callMyActions(t, h, nil); !strings.Contains(out, "could not be re-read") || len(h.loadCarried(time.Now())) != 1 {
		t.Fatalf("a failed read keeps the item and says so:\n%s", out)
	}
	f.On("conversations.history", `{"ok":true,"messages":[]}`)
	f.OnError("conversations.replies", "thread_not_found")
	callMyActions(t, h, nil)
	if got := h.loadCarried(time.Now()); len(got) != 0 {
		t.Fatalf("a deleted message is forgotten, got %v", got)
	}
}

func TestLoadCarried_DropsOld(t *testing.T) {
	_, h, key, _ := carryFixture(t)
	h.saveCarried(map[string]carriedRef{key: {}})
	if len(h.loadCarried(time.Now())) != 1 || len(h.loadCarried(time.Now().Add(carryMaxAge))) != 0 {
		t.Fatal("an item is carried until carryMaxAge")
	}
}

// ADR 168: the limit says what it left out.
func TestRunMyActions_LimitIsNotSilent(t *testing.T) {
	f := uaNewFakeSlack(t)
	f.On("auth.test", uaAuthOK)
	f.uaUsers(map[string]string{"U2": "alice", "U3": "bob"})
	a, b := uaTS(-30*3600, 1), uaTS(-40*3600, 2)
	f.uaSearchByQuery(t, map[string][]map[string]any{"from:me": {
		uaHit("D2", "U2", a, "U1", carryText, ""), uaHit("D3", "U3", b, "U1", carryText, ""),
	}})
	f.uaHistory(t, map[string][]map[string]any{"D2": {uaMsg(a, "U1", carryText, nil)}, "D3": {uaMsg(b, "U1", carryText, nil)}})
	p := actionDefaults()
	p.limit = 1
	if out := resultText(uaHub(t, f).runMyActions(context.Background(), p, "")); !strings.Contains(out, "1 older commitment(s) past limit=1") {
		t.Fatalf("missing limit note:\n%s", out)
	}
}
