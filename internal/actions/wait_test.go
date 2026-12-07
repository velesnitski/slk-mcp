package actions

import "testing"

// ADR 164: a statement that the writer is waiting asks the reader for
// nothing, unless it also asks, questions or names the reader.
func TestClassify_WaitStatement(t *testing.T) {
	for _, s := range []string{
		"я жду финальные договора чтобы направить",
		"ждем подписанный акт",
		"still waiting on the vendor",
		"waiting for the final contracts",
	} {
		if got := Classify(s, false, true, false); got != None {
			t.Errorf("wait statement %q = %v, want none", s, got)
		}
	}
	for _, s := range []string{
		"жду от тебя договор",
		"жду ваш ответ",
		"waiting for your answer",
		"waiting for you to sign",
		"жду договор, пришли пж",
		"жду договор?",
		"<@U1> waiting for the report",
	} {
		if got := Classify(s, false, true, false); got != Ask {
			t.Errorf("wait ask %q = %v, want ask", s, got)
		}
	}
	// From the operator a wait word stays a request, as before.
	if got := Classify("жду ответа", true, true, false); got != Waiting {
		t.Errorf("own wait = %v, want waiting", got)
	}
}

// ADR 164: the writer's next message naming another source settles it.
func TestSourcedElsewhere(t *testing.T) {
	item := Msg{User: "U2", Text: "жду от тебя финальные договора", TS: 100}
	cases := []struct {
		name   string
		kind   Kind
		item   Msg
		follow []Msg
		want   Status
	}{
		{"third party", Ask, item, []Msg{{User: "U2", Text: "осталось только получить от the vendor", TS: 160}}, Answered},
		{"waiting on", Ask, Msg{User: "U2", Text: "waiting for your sign-off", TS: 100}, []Msg{{User: "U2", Text: "actually waiting on legal", TS: 130}}, Answered},
		{"from you", Ask, item, []Msg{{User: "U2", Text: "осталось получить от тебя", TS: 160}}, Open},
		{"from the operator", Ask, item, []Msg{{User: "U2", Text: "осталось получить от <@U1>", TS: 160}}, Open},
		{"too late", Ask, item, []Msg{{User: "U2", Text: "осталось получить от the vendor", TS: 100 + sourceWindow + 1}}, Open},
		{"only the next one", Ask, item, []Msg{{User: "U2", Text: "ок", TS: 110}, {User: "U2", Text: "from the vendor", TS: 120}}, Open},
		{"someone else wrote it", Ask, item, []Msg{{User: "U3", Text: "from the vendor", TS: 110}}, Open},
		{"no wait word", Ask, Msg{User: "U2", Text: "пришли договор", TS: 100}, []Msg{{User: "U2", Text: "от the vendor тоже", TS: 110}}, Open},
	}
	for _, c := range cases {
		if got := SourcedElsewhere(c.kind, c.item, c.follow, "U1", Outcome{}); got.Status != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got.Status, c.want)
		}
	}
}

func TestAsksToAdd(t *testing.T) {
	for _, s := range []string{"could we pls add <@U2> / <@U3>", "добавь <@U2> в канал", "pls invite <@U2>", "можно пригласить <@U2>?"} {
		if !AsksToAdd(s) {
			t.Errorf("%q asks to add", s)
		}
	}
	for _, s := range []string{"added <@U2>", "добавил <@U2>", "pls review the address"} {
		if AsksToAdd(s) {
			t.Errorf("%q does not ask to add", s)
		}
	}
}
