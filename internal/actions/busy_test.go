package actions

import (
	"testing"
	"time"
)

// ADR 166: a need beside the writer's own load explains it; it asks the
// operator for nothing.
func TestClassify_BusyNeedIsNoAsk(t *testing.T) {
	for _, s := range []string{
		"сегодня p0 от команды, нужно пару пунктов сделать – не могу отвлекаться сегодня",
		"у меня релиз, надо закрыть два бага, я занят до вечера",
		"swamped today, need to finish the migration first",
	} {
		if got := Classify(s, false, true, false); got != None {
			t.Errorf("busy %q = %v, want none", s, got)
		}
	}
	for _, s := range []string{
		"я занят, нужно чтобы ты посмотрел логи",       // the reader is named
		"не могу отвлекаться, можешь глянуть?",         // an explicit request
		"busy today, could you take the review please", // an explicit request
		"нужен доступ к репозиторию",                   // no load stated
	} {
		if got := Classify(s, false, true, false); got != Ask {
			t.Errorf("ask %q = %v, want ask", s, got)
		}
	}
}

// ADR 166: an urgency word hyphenated onto the next word names a kind of
// work, not the message's deadline.
func TestDue_HyphenatedUrgencyIsNoDeadline(t *testing.T) {
	at := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	for _, s := range []string{"сегодня много asap-задач", "two p0-tickets in the queue"} {
		if d := DueOfRequest(s, at); d.Urgent {
			t.Errorf("%q read as urgent: %+v", s, d)
		}
	}
	for _, s := range []string{"нужно asap", "fix it asap - the site is down", "p0: login is broken"} {
		if d := DueOfRequest(s, at); !d.Urgent {
			t.Errorf("%q not urgent", s)
		}
	}
}

// ADR 166: the operator's own request put as a question is settled by an
// answer, as an ask of the operator is.
func TestResolve_OwnQuestionRequestAnswered(t *testing.T) {
	item := Msg{User: "U1", Text: "подскажи, пожалуйста, можно ли перенести встречу на вторник?", TS: 100}
	for _, reply := range []string{
		"привет, перенесем",
		"да, все перенесем, без проблем",
		"привет! эти вакансии теперь ведет коллега из соседней команды, я передам ей",
	} {
		if o := Resolve(Waiting, item, []Msg{{User: "U2", Text: reply, TS: 200}}, "U1"); o.Status != Answered {
			t.Errorf("reply %q = %v, want answered", reply, o.Status)
		}
	}
	// Accepting the work leaves it to do.
	work := Msg{User: "U1", Text: "можешь прислать отчет?", TS: 100}
	if o := Resolve(Waiting, work, []Msg{{User: "U2", Text: "ок, сделаю", TS: 200}}, "U1"); o.Status != Acked {
		t.Errorf("acceptance = %v, want acked", o.Status)
	}
	// A request that is no question still waits for the work.
	plain := Msg{User: "U1", Text: "пришли отчет пж", TS: 100}
	if o := Resolve(Waiting, plain, []Msg{{User: "U2", Text: "завтра", TS: 200}}, "U1"); o.Status != Acked {
		t.Errorf("plain request = %v, want acked", o.Status)
	}
}
