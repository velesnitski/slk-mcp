package tools

import (
	"net/http"
	"testing"
)

func TestEditMessage_ReplacesTheTextAndResolvesMentions(t *testing.T) {
	f := newFakeSlack(t)
	tmChannelList(f, map[string]string{"alpha": "C1"})
	f.On("users.list", `{"ok":true,"members":[{"id":"U0PAT","name":"pat"}]}`)
	var channel, ts, text string
	f.OnFunc("chat.update", func(r *http.Request) string {
		channel, ts, text = r.Form.Get("channel"), r.Form.Get("ts"), r.Form.Get("text")
		return `{"ok":true,"channel":"C1","ts":"` + tmRootTS + `","text":"x"}`
	})
	s := tmThreadServer(t, newFakeHub(t, f))

	out := resultText(tmCall(t, s, "edit_message", map[string]any{
		"channel": "#alpha", "timestamp": tmRootTS, "text": "@pat fixed",
	}))

	tmWant(t, out, "edited message "+tmRootTS+" in #alpha", "pat")
	if channel != "C1" || ts != tmRootTS || text != "<@U0PAT> fixed" {
		t.Fatalf("payload: channel=%q ts=%q text=%q", channel, ts, text)
	}
	if f.Called("chat.postMessage") || f.Called("chat.delete") {
		t.Fatalf("an edit must not post or delete, calls=%v", f.Calls())
	}
}

func TestEditMessage_PermalinkOfAReplyEditsTheReply(t *testing.T) {
	f := newFakeSlack(t)
	var ts string
	f.OnFunc("chat.update", func(r *http.Request) string {
		ts = r.Form.Get("ts")
		return `{"ok":true,"channel":"C0ALPHA001","ts":"1700000500.000200"}`
	})
	s := tmThreadServer(t, newFakeHub(t, f))

	tmCall(t, s, "edit_message", map[string]any{
		"permalink": tmHost + "/archives/C0ALPHA001/p1700000500000200?thread_ts=" + tmRootTS,
		"text":      "fixed",
	})

	if ts != "1700000500.000200" {
		t.Fatalf("edited %q, want the reply and not its thread root", ts)
	}
}

func TestEditMessage_SlackErrorsGetAnActionableHint(t *testing.T) {
	for code, want := range map[string]string{
		"cant_update_message": "only edit messages",
		"edit_window_closed":  "post a correction",
		"message_not_found":   "no message at that",
	} {
		f := newFakeSlack(t)
		f.OnError("chat.update", code)
		s := tmThreadServer(t, newFakeHub(t, f))

		res := tmCall(t, s, "edit_message", map[string]any{
			"permalink": tmHost + "/archives/C0ALPHA001/p1700000000000100", "text": "fixed",
		})
		if !res.IsError {
			t.Fatalf("%s should error, got %q", code, resultText(res))
		}
		tmWant(t, resultText(res), code, want)
	}
}

func TestEditMessage_BadInputIsRejectedBeforeAnyCall(t *testing.T) {
	for want, args := range map[string]map[string]any{
		"text is required":    {"channel": "alpha", "timestamp": tmRootTS, "text": "  "},
		"provide a permalink": {"channel": "alpha", "text": "fixed"},
	} {
		f := newFakeSlack(t)
		s := tmThreadServer(t, newFakeHub(t, f))
		res := tmCall(t, s, "edit_message", args)
		if !res.IsError {
			t.Fatalf("%q should error, got %q", want, resultText(res))
		}
		tmWant(t, resultText(res), want)
		if len(f.Calls()) != 0 {
			t.Fatalf("validation must precede every Slack call, got %v", f.Calls())
		}
	}
}
