package tools

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/velesnitski/slk-mcp/internal/config"
)

// muteFixture is a request of the operator's in a DM nobody answered, so
// it is on the ping list. reply, when set, is the peer's answer-less
// follow-up written at that offset from now.
func muteFixture(t *testing.T, reply int64) (*Hub, string) {
	t.Helper()
	f := uaNewFakeSlack(t)
	f.On("auth.test", uaAuthOK)
	f.uaUsers(map[string]string{"U2": "alice"})
	waitTS := uaTS(-30*3600, 200)
	f.uaSearchByQuery(t, map[string][]map[string]any{
		"from:me": {uaHit("D0TEST002", "U2", waitTS, "U1", "Алиса, посмотри пожалуйста отчёт", "")},
	})
	hist := []map[string]any{uaMsg(waitTS, "U1", "Алиса, посмотри пожалуйста отчёт", nil)}
	if reply != 0 {
		// The operator's own nudge: new activity, but no answer.
		hist = append([]map[string]any{uaMsg(uaTS(reply, 300), "U1", "напоминаю", nil)}, hist...)
	}
	f.uaHistory(t, map[string][]map[string]any{"D0TEST002": hist})
	dir := t.TempDir()
	return uaHub(t, f, func(c *config.Config) { c.StateDir = dir }), "D0TEST002/" + waitTS
}

func callMyActions(t *testing.T, h *Hub, args map[string]any) string {
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Arguments = args
	res, err := h.handleMyActions(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return resultText(res)
}

// ADR 165: a muted item is hidden, counted, and listed with show_muted.
func TestMyActions_MuteHidesItem(t *testing.T) {
	h, key := muteFixture(t, 0)
	out := callMyActions(t, h, nil)
	if !strings.Contains(out, "key "+key) {
		t.Fatalf("each item shows its key:\n%s", out)
	}
	out = callMyActions(t, h, map[string]any{"mute": key})
	if strings.Contains(out, "посмотри") || !strings.Contains(out, "1 muted (hidden") || !strings.Contains(out, "muted "+key) {
		t.Fatalf("muted item is hidden and counted:\n%s", out)
	}
	out = callMyActions(t, h, nil)
	if strings.Contains(out, "посмотри") {
		t.Fatalf("a mute persists between calls:\n%s", out)
	}
	out = callMyActions(t, h, map[string]any{"show_muted": true})
	if !strings.Contains(out, "🔇 muted") || !strings.Contains(out, "посмотри") || strings.Contains(out, "muted (hidden") {
		t.Fatalf("show_muted lists it, marked:\n%s", out)
	}
}

// ADR 165: unmute lists the item again.
func TestMyActions_Unmute(t *testing.T) {
	h, key := muteFixture(t, 0)
	callMyActions(t, h, map[string]any{"mute": "https://example.invalid/archives/" + strings.Replace(strings.Replace(key, "/", "/p", 1), ".", "", 1)})
	if out := callMyActions(t, h, nil); strings.Contains(out, "посмотри") {
		t.Fatalf("muted by permalink:\n%s", out)
	}
	out := callMyActions(t, h, map[string]any{"unmute": key})
	if !strings.Contains(out, "посмотри") || !strings.Contains(out, "unmuted 1 of 1") {
		t.Fatalf("unmuted item is listed:\n%s", out)
	}
}

// ADR 165: a message after the mute lifts it.
func TestMyActions_NewMessageResurfaces(t *testing.T) {
	h, key := muteFixture(t, -60) // a nudge a minute ago
	if err := writeStateFile(h.mutesPath(), storedMutes{Mutes: map[string]time.Time{key: time.Now().Add(-2 * time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	if out := callMyActions(t, h, nil); !strings.Contains(out, "посмотри") || strings.Contains(out, "muted (hidden") {
		t.Fatalf("new activity after the mute lists it again:\n%s", out)
	}
	// Muted after that message: hidden.
	if out := callMyActions(t, h, map[string]any{"mute": key}); strings.Contains(out, "посмотри") {
		t.Fatalf("muted after the last message stays hidden:\n%s", out)
	}
}

func TestParseItemKey(t *testing.T) {
	for in, want := range map[string]string{
		"C0TEST001/1700000000.000100": "C0TEST001/1700000000.000100",
		"https://example.invalid/archives/C0TEST001/p1700000000000100?thread_ts=1699999999.000100": "C0TEST001/1700000000.000100",
	} {
		if got, ok := parseItemKey(in); !ok || got != want {
			t.Errorf("parseItemKey(%q) = %q, %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "C123", "x/1700000000.000100", "C0TEST001/17"} {
		if _, ok := parseItemKey(bad); ok {
			t.Errorf("parseItemKey(%q) accepted", bad)
		}
	}
}

func TestMyActions_MuteNeedsState(t *testing.T) {
	h, key := muteFixture(t, 0)
	h.cfg.StateDir = ""
	if out := callMyActions(t, h, map[string]any{"mute": key}); !strings.Contains(out, "local state") {
		t.Fatalf("mute without local state is an error:\n%s", out)
	}
}
