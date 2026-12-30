package tools

import (
	"strings"
	"unicode"

	goslack "github.com/slack-go/slack"
)

// searchTerms is the free text of a Slack search query: words and quoted
// phrases, without operators (from:, in:, after:…), exclusions (-word)
// and the boolean words. Used to tell whether a hit's shared message is
// what matched. Pure.
func searchTerms(q string) []string {
	var out []string
	for _, tok := range splitQuery(q) {
		if strings.HasPrefix(tok, `"`) {
			if p := strings.TrimSpace(strings.Trim(tok, `"`)); p != "" {
				out = append(out, p)
			}
			continue
		}
		switch {
		case tok == "", strings.HasPrefix(tok, "-"), strings.Contains(tok, ":"):
			continue
		case tok == "AND" || tok == "OR" || tok == "NOT":
			continue
		}
		if t := strings.Trim(tok, "*"); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// wordFormHint is the line added to an empty result when the searched
// words are Cyrillic: Slack matches whole words there, so a stem or
// another inflection finds nothing (ADR 171). Operators do not count.
// Empty for any other query. Pure.
func wordFormHint(q string) string {
	for _, t := range searchTerms(q) {
		if strings.ContainsFunc(t, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) {
			return "\nhint: Slack matches whole words, not stems – try other full forms of the word"
		}
	}
	return ""
}

// splitQuery splits on spaces, keeping a "quoted phrase" as one token.
// Pure.
func splitQuery(q string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for _, r := range q {
		switch {
		case r == '"':
			inQuote = !inQuote
			cur.WriteRune(r)
		case (r == ' ' || r == '\t' || r == '\n') && !inQuote:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// hasFromFilter reports whether q filters by author with a name that may
// need resolving: from:@x or from:x, but not from:me or an existing
// from:<@U…>. Pure.
func hasFromFilter(q string) bool {
	low := strings.ToLower(q)
	for i := strings.Index(low, "from:"); i >= 0; {
		if fromTokenStart(q, i) {
			rest := q[i+len("from:"):]
			if rest != "" && !strings.HasPrefix(rest, "<") && !isFromMe(rest) {
				return true
			}
		}
		next := strings.Index(low[i+1:], "from:")
		if next < 0 {
			break
		}
		i += 1 + next
	}
	return false
}

func fromTokenStart(q string, i int) bool {
	return i == 0 || q[i-1] == ' ' || q[i-1] == '-' || q[i-1] == '\t'
}

// isFromMe reports whether the from: value is Slack's own "me".
// leadingWord takes the whole handle-shaped word, so "mei" or "me.x" is
// not "me". Pure.
func isFromMe(rest string) bool {
	return strings.EqualFold(leadingWord(strings.TrimPrefix(rest, "@")), "me")
}

// rewriteFromFilters turns every from:@Name / from:Name / from:"Full
// Name" in q into from:<@U…>, resolving Name against the roster the same
// way post_message resolves @mentions: handle, display name or real
// name, case-insensitive, longest name first (ADR 137). Slack's own
// from: only knows handles, so a display name returned nothing at all
// (ADR 162).
//
// A name two people share is left as typed and reported with the
// candidates; a name nobody has is left as typed and reported, so Slack
// still gets the chance to match it. notes says what was done. Pure.
func rewriteFromFilters(q string, users []goslack.User) (string, []string) {
	names, label := mentionIndex(users)
	var notes []string
	var b strings.Builder
	low := strings.ToLower(q)
	i := 0
	for i < len(q) {
		if !strings.HasPrefix(low[i:], "from:") || !fromTokenStart(q, i) {
			b.WriteByte(q[i])
			i++
			continue
		}
		start := i + len("from:")
		rest := q[start:]
		if rest == "" || strings.HasPrefix(rest, "<") || isFromMe(rest) {
			b.WriteString(q[i:start])
			i = start
			continue
		}
		at := 0
		if strings.HasPrefix(rest, "@") {
			at = 1
		}
		body := rest[at:]
		var n int
		var ids []string
		var typed string
		if strings.HasPrefix(body, `"`) {
			end := strings.IndexByte(body[1:], '"')
			if end < 0 {
				b.WriteString(q[i:start])
				i = start
				continue
			}
			typed = body[1 : 1+end]
			n = end + 2
			ids = exactNameIDs(typed, names)
		} else {
			n, ids = longestName(body, names)
			typed = body[:n]
			if n == 0 {
				typed = leadingWord(body)
				n = len(typed)
			}
		}
		consumed := start + at + n
		switch {
		case len(ids) == 1:
			b.WriteString("from:" + mentionToken(ids[0]))
			notes = append(notes, "from:@"+typed+" → "+label[ids[0]])
		case len(ids) > 1:
			who := make([]string, 0, len(ids))
			for _, id := range ids {
				who = append(who, label[id]+" (<@"+id+">)")
			}
			notes = append(notes, "from:@"+typed+" is ambiguous – candidates: "+strings.Join(who, ", ")+"; query sent unchanged, pass from:<@U…> to pick one")
			b.WriteString(q[i:consumed])
		default:
			if typed != "" {
				notes = append(notes, "no user named "+typed+" in the roster; from: sent unchanged")
			}
			b.WriteString(q[i:consumed])
		}
		i = consumed
	}
	return b.String(), notes
}

// exactNameIDs lists every user whose handle, display name or real name
// equals name, case-insensitive. Pure.
func exactNameIDs(name string, names []mentionName) []string {
	var ids []string
	for _, nm := range names {
		if strings.EqualFold(nm.name, strings.TrimSpace(name)) && !containsString(ids, nm.id) {
			ids = append(ids, nm.id)
		}
	}
	return ids
}
