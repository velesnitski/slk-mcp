package actions

import "regexp"

// lexicon is one language's phrases for each commitment category. The
// detector matches the union of every language: a workspace mixes them,
// and one message often does too (ADR 153). To add a language, add a
// table and list it in lexicons.
type lexicon struct {
	promise  []string // the writer will do something
	request  []string // the writer asks the reader to do something
	need     []string // a statement of need: an ask only with a "?", a deadline or urgency (ADR 163)
	wait     []string // the writer is waiting: an ask of the reader only with a request, a "?" or the reader named (ADR 164)
	reader   []string // words that name the reader: "you", "тебя" (ADR 164)
	busy     []string // the writer's own load: a need beside it explains, it asks nothing (ADR 166)
	done     []string // a follow-up says the work is finished
	ack      []string // a follow-up only accepts the work
	absence  []string // time off: promise verbs that commit to nothing
	thanks   []string // gratitude: a dated "thanks" is not a request
	urgent   []string // urgency words: due the day said
	polite   []string // politeness removed before judging a redirect
	redirect []string // "ask X instead"; group 1 is the target
	self     []string // targets that point back at the writer
	noAction []string // the writer says nothing is owed: FYI (ADR 161)
}

var lexicons = []lexicon{lexRU, lexEN}

func collect(pick func(lexicon) []string) []string {
	var out []string
	for _, l := range lexicons {
		out = append(out, pick(l)...)
	}
	return out
}

func join(pick func(lexicon) []string) *regexp.Regexp { return words(collect(pick)...) }

func redirects() []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, r := range collect(func(l lexicon) []string { return l.redirect }) {
		out = append(out, regexp.MustCompile(wb+r))
	}
	return out
}
