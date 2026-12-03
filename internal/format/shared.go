package format

import (
	"fmt"
	"strings"

	goslack "github.com/slack-go/slack"
)

// SharedPayloadBudget caps, in runes, how much of the messages shared
// into one message a single-message read (get_message, get_thread)
// expands. Digests keep the HiddenPayloadLimit preview; a single read is
// the drill-in that preview points at, so it shows the shared message's
// text, fields and blocks whole up to this budget, and says where it cut
// beyond it. ADR 162.
const SharedPayloadBudget = 4000

// PrivateShareLabel heads a shared message whose source the reader
// cannot open: Slack copied its content into the share, but there is no
// permalink to follow, so the content shown is all there is.
const PrivateShareLabel = "↪ shared from a private conversation – no source link"

// IsPrivateShare reports whether a is a shared message whose source is
// not reachable: Slack gives no /archives/ permalink for it, or labels it
// as coming from a private conversation. Decided from the attachment
// alone, so it costs no API call per message. Pure.
func IsPrivateShare(a goslack.Attachment) bool {
	if !IsForwardedAttachment(a) {
		return false
	}
	if !strings.Contains(a.FromURL, "/archives/") {
		return true
	}
	f := strings.ToLower(a.Footer)
	return strings.Contains(f, "private conversation") || strings.Contains(f, "private channel")
}

// sharedHeader is the line that opens one expanded shared message.
func sharedHeader(a goslack.Attachment, users map[string]string) string {
	if IsPrivateShare(a) {
		return PrivateShareLabel
	}
	h := "↪ shared message"
	if name := firstNonBlank(users[a.AuthorID], a.AuthorName, a.AuthorSubname); name != "" {
		h = "↪ shared from " + name
	}
	if a.FromURL != "" {
		h += " " + a.FromURL
	}
	return h
}

// sharedLines is everything readable in one shared message, one item per
// line, in the order Slack draws it: pretext, title, text, each field as
// "Title: Value", then the blocks. Duplicates (a bot often repeats its
// text in blocks) are dropped. Fallback is used only when nothing else
// is there. Pure.
func sharedLines(a goslack.Attachment, users map[string]string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(RenderText(s, users))
		if s == "" {
			return
		}
		k := dedupKey(collapseWhitespace(s))
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, s)
	}
	add(a.Pretext)
	add(a.Title)
	add(a.Text)
	for _, f := range a.Fields {
		switch {
		case strings.TrimSpace(f.Title) == "":
			add(f.Value)
		case strings.TrimSpace(f.Value) == "":
			add(f.Title)
		default:
			add(strings.TrimSpace(f.Title) + ": " + strings.TrimSpace(f.Value))
		}
	}
	for _, s := range blocksText(a.Blocks) {
		add(s)
	}
	if len(out) == 0 {
		add(a.Fallback)
	}
	return out
}

// HasShared reports whether any attachment is a shared message. Pure.
func HasShared(atts []goslack.Attachment) bool {
	for _, a := range atts {
		if IsForwardedAttachment(a) {
			return true
		}
	}
	return false
}

// ExpandShared renders every shared message in atts in full, each under
// its header with its lines indented, or "" when there is none. budget
// caps the result in runes (<= 0: no cap); beyond it the text is cut and
// a "[truncated at N of M chars]" footer says how much is missing. Pure.
func ExpandShared(atts []goslack.Attachment, users map[string]string, budget int) string {
	var parts []string
	for _, a := range atts {
		if !IsForwardedAttachment(a) {
			continue
		}
		lines := sharedLines(a, users)
		var b strings.Builder
		b.WriteString(sharedHeader(a, users))
		for _, l := range lines {
			for _, sub := range strings.Split(l, "\n") {
				if strings.TrimSpace(sub) == "" {
					continue
				}
				b.WriteString("\n  ")
				b.WriteString(strings.TrimRight(sub, " \t\r"))
			}
		}
		if len(lines) == 0 {
			b.WriteString("\n  (no readable content)")
		}
		parts = append(parts, b.String())
	}
	out := strings.Join(parts, "\n")
	if cut, over := truncateRunes(out, budget); over > 0 {
		total := budget + over
		out = strings.TrimRight(cut, " \n") + fmt.Sprintf("\n[truncated at %d of %d chars]", budget, total)
	}
	return out
}

// withoutShared returns atts minus the shared messages, for a renderer
// that expands those separately. Pure.
func withoutShared(atts []goslack.Attachment) []goslack.Attachment {
	var out []goslack.Attachment
	for _, a := range atts {
		if !IsForwardedAttachment(a) {
			out = append(out, a)
		}
	}
	return out
}

// HiddenPayloadOwn is HiddenPayload without the shared messages a
// message carries — for get_message, which expands those on their own.
func HiddenPayloadOwn(msg goslack.Message) string {
	msg.Attachments = withoutShared(msg.Attachments)
	if len(msg.Attachments) == 0 && len(msg.Blocks.BlockSet) == 0 {
		return ""
	}
	return renderHiddenPayloadMarker(msg, nil, 0)
}

// MessageLineExpanded is the line a single-message read (get_thread)
// prints: the message itself, short or full per fullText, with any
// shared message expanded beneath it under SharedPayloadBudget instead of
// the one-line preview a digest shows. Pure.
func MessageLineExpanded(msg goslack.Message, userName string, users map[string]string, fullText bool) string {
	if !HasShared(msg.Attachments) {
		return messageLineImpl(msg, userName, users, fullText, 0)
	}
	own := msg
	own.Attachments = withoutShared(msg.Attachments)
	line := strings.TrimRight(messageLineImpl(own, userName, users, fullText, 0), " ")
	exp := ExpandShared(msg.Attachments, users, SharedPayloadBudget)
	return line + "\n" + indentLines(exp, "    ")
}

// firstNonBlank returns the first string with non-space content. Pure.
func firstNonBlank(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// indentLines prefixes every line of s. Pure.
func indentLines(s, prefix string) string {
	return prefix + strings.ReplaceAll(s, "\n", "\n"+prefix)
}

// SharedMatch returns a labelled excerpt of the shared messages in atts
// when their text contains every term (case-insensitive), or "" when it
// does not. Search ranks a hit by its own text; the text a hit carries
// from a shared message — often the very words searched for, from a
// conversation the reader cannot open — was never shown. The excerpt is
// centred on the first term and capped at limit runes (<= 0: whole).
// Pure.
func SharedMatch(atts []goslack.Attachment, terms []string, users map[string]string, limit int) string {
	if len(terms) == 0 {
		return ""
	}
	for _, a := range atts {
		if !IsForwardedAttachment(a) {
			continue
		}
		text := collapseWhitespace(strings.Join(sharedLines(a, users), " · "))
		low := strings.ToLower(text)
		all := true
		for _, t := range terms {
			if !strings.Contains(low, strings.ToLower(t)) {
				all = false
				break
			}
		}
		if !all {
			continue
		}
		return sharedHeader(a, users) + ": " + excerpt(text, strings.ToLower(terms[0]), limit)
	}
	return ""
}

// excerpt cuts text to at most limit runes around the first occurrence
// of term, marking cut ends with "…". Pure.
func excerpt(text, term string, limit int) string {
	r := []rune(text)
	if limit <= 0 || len(r) <= limit {
		return text
	}
	at := 0
	if i := strings.Index(strings.ToLower(text), term); i >= 0 {
		at = len([]rune(text[:i]))
	}
	start := at - limit/4
	if start < 0 {
		start = 0
	}
	end := start + limit
	if end > len(r) {
		end = len(r)
		start = end - limit
	}
	out := string(r[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(r) {
		out += "…"
	}
	return out
}
