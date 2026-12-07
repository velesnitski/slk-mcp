package actions

import "testing"

// ADR 163: from the operator, a statement of need without a question, a
// deadline or urgency is a remark or an explanation, not a request.
func TestClassify_OwnNeedStatementIsNoRequest(t *testing.T) {
	for _, s := range []string{
		"we need it)",
		"there's no server involved. The script sends a plain HTTPS request, it needs no extra setup",
		"для этого нужен только токен",
	} {
		if got := Classify(s, true, true, false); got != None {
			t.Errorf("statement %q = %v, want none", s, got)
		}
	}
	for _, c := range []struct {
		text  string
		dated bool
	}{
		{"need it by COB", true},
		{"do we need it?", false},
		{"could we pls add <@U2>", false},
		{"need help asap with the account", false},
		{"нужна помощь срочно", false},
		{"we need it, can you take a look", false},
	} {
		if got := Classify(c.text, true, true, c.dated); got != Waiting {
			t.Errorf("request %q = %v, want waiting", c.text, got)
		}
	}
	// Put to the operator, a need still asks: the change is for the
	// operator's own messages only.
	if got := Classify("we need the report", false, true, false); got != Ask {
		t.Errorf("incoming need = %v, want ask", got)
	}
}

// ADR 163: a reaction from an addressee acknowledges a request of the
// operator's that has no explicit request phrase.
func TestAckedByReaction(t *testing.T) {
	open := Outcome{Status: Open}
	seen := Msg{User: "U1", Text: "do we need it?", TS: 100, Reactions: map[string][]string{"eyes": {"U2"}}}
	if o := AckedByReaction(seen, []string{"U2"}, "U1", open); o.Status != Acked || o.By != "U2" || o.Reply != ":eyes:" {
		t.Errorf("an addressee's reaction acknowledges it: %+v", o)
	}
	if o := AckedByReaction(seen, nil, "U1", open); o.Status != Acked {
		t.Errorf("with no known addressee anyone but the operator counts: %+v", o)
	}
	if o := AckedByReaction(seen, []string{"U3"}, "U1", open); o.Status != Open {
		t.Errorf("a bystander's reaction acknowledges nothing: %+v", o)
	}
	own := Msg{User: "U1", Text: "do we need it?", TS: 100, Reactions: map[string][]string{"+1": {"U1"}}}
	if o := AckedByReaction(own, nil, "U1", open); o.Status != Open {
		t.Errorf("the operator's own reaction acknowledges nothing: %+v", o)
	}
	ask := Msg{User: "U1", Text: "could we pls add <@U2>", TS: 100, Reactions: map[string][]string{"eyes": {"U2"}}}
	if o := AckedByReaction(ask, []string{"U2"}, "U1", open); o.Status != Open {
		t.Errorf("an explicit request stays open whatever the reactions: %+v", o)
	}
	if o := AckedByReaction(seen, []string{"U2"}, "U1", Outcome{Status: Closed}); o.Status != Closed {
		t.Errorf("a settled outcome is kept: %+v", o)
	}
}
