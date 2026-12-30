package format

import (
	"strings"
	"testing"

	goslack "github.com/slack-go/slack"
)

// A thread reply also sent to the conversation arrives both as a
// top-level message and as a reply; it is printed once (ADR 171).
func TestChannelDigest_BroadcastReplyIsShownOnce(t *testing.T) {
	msg := func(ts, root, sub, text string) goslack.Message {
		var m goslack.Message
		m.Timestamp, m.ThreadTimestamp, m.SubType, m.User, m.Text = ts, root, sub, "U1", text
		return m
	}
	const root = "1700000000.000100"
	parent := msg(root, root, "", "question")
	parent.ReplyCount = 2
	both := msg("1700000200.000100", root, "thread_broadcast", "the answer")
	plain := msg("1700000100.000100", root, "", "looking")
	replies := map[string][]goslack.Message{root: {plain, both}}

	for name, top := range map[string][]goslack.Message{
		"parent in the window": {both, parent},
		"parent older":         {both},
	} {
		out := ChannelDigest("#alpha", top, nil, 0, WithThreadReplies(replies))
		if strings.Count(out, "the answer") != 1 || !strings.Contains(out, "also sent here") {
			t.Errorf("%s: want the reply once, marked:\n%s", name, out)
		}
		if !strings.Contains(out, "looking") {
			t.Errorf("%s: the other reply was lost:\n%s", name, out)
		}
	}
	if len(replies[root]) != 2 {
		t.Error("the caller's replies were modified")
	}
	// Hidden by max_show: the copy under the parent is the only one left.
	if out := ChannelDigest("#alpha", []goslack.Message{parent, both}, nil, 1, WithThreadReplies(replies)); strings.Count(out, "the answer") != 1 {
		t.Errorf("a hidden top-level copy must stay in the thread:\n%s", out)
	}
}
