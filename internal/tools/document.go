package tools

import (
	"context"
	"encoding/base64"
	"fmt"
	"html"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	goslack "github.com/slack-go/slack"
	"github.com/velesnitski/slk-mcp/internal/export"
)

// docMaxChars caps how much of a document is returned inline. Proposals
// and exported pages routinely run past a model's useful window, and a
// silent flood is worse than an explicit truncation note.
const docMaxChars = 40_000

// registerDocumentTools wires read_document — the textual counterpart of
// view_image. Slack conversations carry decisions as attachments (an
// exported HTML proposal, a .md spec, a .csv export), and without this
// the only readable attachments were pictures and audio: a colleague's
// "tell me what you think" about an .html file could not be answered
// without leaving the session.
func (h *Hub) registerDocumentTools(s *server.MCPServer) {
	if h.cfg.IsDisabled("read_document") {
		return
	}
	s.AddTool(
		mcp.NewTool("read_document",
			mcp.WithDescription("Read attachments from a Slack message and return their contents inline: text (HTML, Markdown, TXT, CSV, JSON, source files, and .log/.conf/.ovpn artifacts Slack serves as octet-stream) and .xlsx workbooks, which are flattened per sheet WITH their cell comments — a spreadsheet sent for review carries the review in its comments. HTML is converted to plain text; credential-shaped spans are redacted. Pass a permalink, or channel + timestamp, or just a channel/DM to grab its newest document. list_only shows every attachment, marking the ones that are not text. Use view_image for pictures and transcribe_audio for voice notes."),
			mcp.WithString("permalink", mcp.Description("Slack message permalink (…/archives/…/p…) OR a Slack file URL (…/files/…/F…/name) — either resolves the attachment on its own")),
			mcp.WithString("channel", mcp.Description("Channel name or ID, or a DM as @handle (optional if permalink is provided). With no timestamp, the newest matching attachment in this conversation is used.")),
			mcp.WithString("timestamp", mcp.Description("Message ts holding the document (optional if permalink is provided)")),
			mcp.WithString("from", mcp.Description("Restrict latest-mode to one author: a @handle, or \"me\" for your own last document. Ignored when a permalink/timestamp is given.")),
			mcp.WithString("match", mcp.Description("Pick by filename instead of recency: case-insensitive substring of the attachment name (e.g. \"playbook\"). Use when two documents were posted together and you need the earlier one.")),
			mcp.WithNumber("limit", mcp.Description("How many recent documents to return (default: 1). Raise it to read several attachments from one conversation in a single call.")),
			mcp.WithBoolean("list_only", mcp.Description("List the recent documents (name, type, size, timestamp) without downloading them, so you can choose which to read.")),
			mcp.WithNumber("max_chars", mcp.Description("Per-document inline cap (default: 40000). Truncation is reported explicitly, never silent.")),
			mcp.WithBoolean("keep_file", mcp.Description("Save the attachment unchanged to a local temp file and return its path instead of converting it to text. Use when the converted text is empty or wrong — e.g. a self-contained HTML page whose content is built by JavaScript — or for any attachment that is not text (.zip archives, binaries). The file is NOT redacted; it stays on local disk.")),
			mcp.WithString("workspace", mcp.Description(workspaceArgSingle)),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return h.runReadDocument(ctx,
				req.GetString("workspace", ""),
				req.GetString("channel", ""),
				req.GetString("timestamp", ""),
				permalinkArg(req),
				req.GetString("from", ""),
				req.GetString("match", ""),
				req.GetInt("limit", 1),
				req.GetBool("list_only", false),
				req.GetInt("max_chars", docMaxChars),
				req.GetBool("keep_file", false)), nil
		},
	)
}

// runReadDocument downloads the matching attachments into a private temp
// dir, renders each as plain text, and removes the files before
// returning — unlike download_audio, nothing here needs to outlive the
// call, so no artifact is left on disk.
func (h *Hub) runReadDocument(ctx context.Context, workspace, channel, timestamp, permalink, from, match string, limit int, listOnly bool, maxChars int, keepFile bool) *mcp.CallToolResult {
	if maxChars <= 0 {
		maxChars = docMaxChars
	}
	// keep_file: hand back the bytes, not an interpretation of them. A
	// converter can only guess at formats it does not know; the raw file
	// lets the caller open it with the right tool (ADR 114).
	if keepFile {
		// Nothing is converted, so the readable-document filter does not
		// apply: an archive or a binary is exactly what keep_file is for
		// (ADR 167). Only files hosted outside Slack are refused.
		saved, skipped, wsName, errRes := h.fetchFiles(ctx, workspace, channel, timestamp, permalink, from, os.TempDir(), "slk-doc", isKeepableFile)
		if errRes != nil {
			return errRes
		}
		return mcp.NewToolResultText(renderKeptFiles(saved, skipped, h.wsLabel(wsName)))
	}
	// Selector mode. "The newest attachment" is the wrong answer when two
	// documents were posted seconds apart and the caller wants the
	// earlier one — reachable before only by hunting down its timestamp.
	// A permalink or timestamp still names an exact message and wins.
	if strings.TrimSpace(permalink) == "" && strings.TrimSpace(timestamp) == "" &&
		strings.TrimSpace(channel) != "" &&
		(strings.TrimSpace(match) != "" || listOnly || limit > 1) {
		return h.readRecentDocuments(ctx, workspace, channel, from, match, limit, listOnly, maxChars)
	}

	// Text files are deleted straight after rendering, but a PDF has to
	// survive the call so the caller can open it — so this writes into
	// the shared temp dir rather than one we remove wholesale.
	saved, skipped, wsName, errRes := h.fetchFiles(ctx, workspace, channel, timestamp, permalink, from, os.TempDir(), "slk-doc", isReadableDocument)
	if errRes != nil {
		return errRes
	}

	body := renderDocuments(saved, h.wsLabel(wsName), maxChars)
	if len(skipped) > 0 {
		body += fmt.Sprintf("\nnot a document, skipped: %s\n", strings.Join(skipped, ", "))
	}
	return mcp.NewToolResultText(body)
}

// renderKeptFiles lists files saved by keep_file: where each one is and
// what it is. Nothing is read or removed. Pure.
func renderKeptFiles(saved []savedFile, skipped []string, wsLabel string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d file(s) kept%s:\n", len(saved), wsLabel)
	for _, f := range saved {
		fmt.Fprintf(&b, "- %s (%s, %d bytes)\n  saved to: %s\n", displayName(f.Path), f.Mimetype, f.Size, f.Path)
	}
	if len(skipped) > 0 {
		fmt.Fprintf(&b, "not a document, skipped: %s\n", strings.Join(skipped, ", "))
	}
	b.WriteString("Raw bytes, not redacted — delete the file when done.\n")
	return b.String()
}

// docScanLimit caps how many document-bearing messages the selector
// considers. Generous enough to cover a working day in a busy channel,
// bounded so a quiet `match` typo cannot walk the whole history.
const docScanLimit = 25

// docCandidate pairs an attachment with the message that carries it, so
// a listing can hand back the timestamp needed to fetch it exactly.
type docCandidate struct {
	File goslack.File
	TS   string
}

// readRecentDocuments resolves several documents from one conversation
// and either lists them or reads the first `limit`.
func (h *Hub) readRecentDocuments(ctx context.Context, workspace, channel, from, match string, limit int, listOnly bool, maxChars int) *mcp.CallToolResult {
	scoped, wsName, errRes := h.scopedWorkspace(workspace)
	if errRes != nil {
		return errRes
	}
	channelID, cerr := scoped.resolveConversation(ctx, channel)
	if cerr != nil {
		return h.scopeResult(wsName, cerr)
	}
	fromID, ferr := scoped.resolveAuthor(ctx, from)
	if ferr != nil {
		return h.scopeResult(wsName, ferr)
	}
	// A listing must show everything the messages carry. Filtering it to
	// readable files makes an incomplete list look complete: the caller
	// sees the documents, concludes that is all there is, and never learns
	// the logs posted beside them exist. Reads still filter.
	accept := isReadableDocument
	if listOnly {
		accept = anyFile
	}
	msgs, merr := scoped.Messages().RecentFileMessages(ctx, channelID, accept, fromID, docScanLimit)
	if merr != nil {
		return h.scopeResult(wsName, merr)
	}

	candidates := collectDocuments(msgs, match, accept)
	if len(candidates) == 0 {
		if strings.TrimSpace(match) != "" {
			return mcp.NewToolResultError(fmt.Sprintf("no recent document matches %q in this conversation — call again with list_only=true to see what is there", match))
		}
		return mcp.NewToolResultError("no recent document in this conversation")
	}
	if listOnly {
		return mcp.NewToolResultText(renderDocumentList(candidates, h.wsLabel(wsName)))
	}
	if limit <= 0 {
		limit = 1
	}
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}

	// Refuse external documents before the fetch. Downloading one
	// produces a 401 from the third party that is indistinguishable from
	// a Slack permissions failure, and sends the reader hunting through
	// tokens and channel membership for a problem that is neither.
	var external []string
	local := make([]docCandidate, 0, len(candidates))
	for _, c := range candidates {
		if isExternalFile(c.File) {
			external = append(external, externalFileNote(c.File))
			continue
		}
		local = append(local, c)
	}
	if len(local) == 0 {
		return mcp.NewToolResultError(strings.Join(external, "\n\n"))
	}
	candidates = local

	files := make([]goslack.File, 0, len(candidates))
	for _, c := range candidates {
		files = append(files, c.File)
	}
	saved, _, derr := downloadFiles(ctx, scoped.Messages(), files, os.TempDir(), "slk-doc", isReadableDocument)
	if derr != nil {
		return mcp.NewToolResultError(derr.Error())
	}
	out := renderDocuments(saved, h.wsLabel(wsName), maxChars)
	if len(external) > 0 {
		out += "\n\nSkipped:\n" + strings.Join(external, "\n\n")
	}
	return mcp.NewToolResultText(out)
}

// anyFile accepts every attachment — the listing filter. Pure.
func anyFile(goslack.File) bool { return true }

// isKeepableFile is what keep_file accepts: any attachment Slack hosts,
// whatever its type — archives and binaries included. External files
// are refused because Slack credentials cannot fetch them (ADR 094).
// Pure.
func isKeepableFile(f goslack.File) bool { return !isExternalFile(f) }

// collectDocuments flattens the accepted attachments out of messages
// (already newest-first), keeping only those whose filename contains
// match when one is given. Pure.
func collectDocuments(msgs []goslack.Message, match string, accept func(goslack.File) bool) []docCandidate {
	needle := strings.ToLower(strings.TrimSpace(match))
	var out []docCandidate
	for i := range msgs {
		for _, f := range msgs[i].Files {
			if !accept(f) {
				continue
			}
			if needle != "" && !strings.Contains(strings.ToLower(f.Name), needle) {
				continue
			}
			out = append(out, docCandidate{File: f, TS: msgs[i].Timestamp})
		}
	}
	return out
}

// renderDocumentList shows what is available without spending a download
// on it, including each message ts so the caller can fetch one exactly.
// Every attachment is listed, readable or not, each marked — an omission
// here reads as "there is nothing else", which is the one thing a listing
// must never imply falsely. Pure.
func renderDocumentList(candidates []docCandidate, wsLabel string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d attachment(s)%s, newest first:\n", len(candidates), wsLabel)
	for _, c := range candidates {
		fmt.Fprintf(&b, "- %s (%s, %d bytes) ts=%s", c.File.Name, c.File.Mimetype, c.File.Size, c.TS)
		switch {
		case isExternalFile(c.File):
			host := strings.TrimSpace(c.File.ExternalType)
			if host == "" {
				host = "external"
			}
			fmt.Fprintf(&b, "  [linked %s document — not stored in Slack, cannot be read here]", host)
		case isLegacyExcelFile(c.File):
			b.WriteString("  [legacy .xls — re-save as .xlsx to read it here]")
		case !isReadableDocument(c.File):
			b.WriteString("  [not text — try view_image or transcribe_audio]")
		}
		b.WriteString("\n")
	}
	b.WriteString("\nPass one of these as timestamp=, or narrow with match=, to read it.\n")
	return b.String()
}

// renderDocuments turns downloaded files into the inline text body
// shared by both resolution paths. Everything that yields text is read,
// rendered and then deleted — nothing needs to outlive the call.
//
// A PDF is flattened by extractPDFText first. Leaving it unflattened
// cost more than the missing text: a PDF was the only document type
// that outlived its call, so every contract and report ever opened
// accumulated in the temp dir, and it was the only type that never
// reached export.Redact below — a PDF carrying key material handed back
// a path to a file that still contained it. A PDF with no extractable
// text layer still falls back to the saved path, because for those the
// file genuinely is the only way to read the content.
func renderDocuments(saved []savedFile, wsLabel string, maxChars int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d document(s)%s:\n", len(saved), wsLabel)
	for _, f := range saved {
		if isPDFMimetype(f.Mimetype) {
			raw, rerr := os.ReadFile(f.Path)
			if rerr != nil {
				fmt.Fprintf(&b, "\n--- %s: read failed: %v\n", f.Path, rerr)
				continue
			}
			pdfText, extracted, cm := extractPDFTextMode(raw)
			if !extracted {
				fmt.Fprintf(&b, "\n--- %s (%s, %d bytes) ---\nsaved to: %s\nNo extractable text layer — a scan, or fonts this extractor cannot map. Open this path with a PDF-capable reader.\n",
					displayName(f.Path), f.Mimetype, f.Size, f.Path)
				continue
			}
			// Slides that are pictures of content leave no trace in the
			// extracted text. Name them, and keep the file so they can
			// be opened — deleting it would leave the reader with a gap
			// and no way to close it. See ADR 117.
			imagePages, pageCount := pdfImageOnlyPages(raw, cm)
			if len(imagePages) == 0 {
				os.Remove(f.Path)
			}
			pdfText, secrets := export.Redact(pdfText)
			fullLen := len([]rune(pdfText))
			pdfText, truncated := truncateText(pdfText, maxChars)
			fmt.Fprintf(&b, "\n--- %s (%s, %d bytes", displayName(f.Path), f.Mimetype, f.Size)
			if pageCount > 0 {
				fmt.Fprintf(&b, ", %d pages", pageCount)
			}
			b.WriteString(")")
			if secrets > 0 {
				fmt.Fprintf(&b, " — %d secret(s) redacted", secrets)
			}
			if truncated {
				b.WriteString(truncationNote(maxChars, fullLen))
			}
			b.WriteString(" — text extracted, check exact figures against the document ---\n")
			if len(imagePages) > 0 {
				fmt.Fprintf(&b, "NOT IN THE TEXT: %d page(s) with little or no text that draw images — likely pictures of tables or charts (some may be title slides): %s. Read them visually; file kept at: %s\n",
					len(imagePages), pdfPageRanges(imagePages), f.Path)
			}
			b.WriteString(pdfText)
			b.WriteString("\n")
			continue
		}
		raw, rerr := os.ReadFile(f.Path)
		os.Remove(f.Path)
		if rerr != nil {
			fmt.Fprintf(&b, "\n--- %s: read failed: %v\n", f.Path, rerr)
			continue
		}
		var text string
		var sheetsCut bool
		if isLegacyExcelPath(f.Mimetype, f.Path) {
			fmt.Fprintf(&b, "\n--- %s (%s, %d bytes) ---\n%s\n",
				displayName(f.Path), f.Mimetype, f.Size, legacyExcelNote(raw))
			continue
		}
		if isSpreadsheetMimetype(f.Mimetype) || ooxmlSpreadsheetExtensions[fileExtension(f.Path)] {
			var xerr error
			text, sheetsCut, xerr = xlsxToText(raw)
			if xerr != nil {
				fmt.Fprintf(&b, "\n--- %s (%s, %d bytes): %v\n", displayName(f.Path), f.Mimetype, f.Size, xerr)
				continue
			}
		} else {
			text = documentToText(string(raw), f.Mimetype)
		}
		// Before truncation, not after: a cap that happens to bisect a
		// private key still spills half of one. Reading a .ovpn or a .conf
		// is now in scope, so the key material in them must not reach the
		// transcript verbatim.
		text, secrets := export.Redact(text)
		fullLen := len([]rune(text))
		text, truncated := truncateText(text, maxChars)
		fmt.Fprintf(&b, "\n--- %s (%s, %d bytes)", displayName(f.Path), f.Mimetype, f.Size)
		if secrets > 0 {
			fmt.Fprintf(&b, " — %d secret(s) redacted", secrets)
		}
		if sheetsCut {
			b.WriteString(" — TRUNCATED at the workbook cell cap")
		}
		if truncated {
			b.WriteString(truncationNote(maxChars, fullLen))
		}
		b.WriteString(" ---\n")
		b.WriteString(text)
		b.WriteString("\n")
	}
	return b.String()
}

// displayName trims the temp-dir prefix off a saved path so the rendered
// header shows the attachment, not our scratch layout. Pure.
func displayName(path string) string {
	i := strings.LastIndex(path, string(os.PathSeparator))
	if i < 0 {
		return path
	}
	return path[i+1:]
}

// documentFiletypes are Slack `filetype` values that are textual even
// when the mimetype is missing or generic — Slack snippets and posts
// routinely arrive that way.
var documentFiletypes = map[string]bool{
	"text": true, "markdown": true, "md": true, "html": true, "htm": true,
	"json": true, "csv": true, "tsv": true, "yaml": true, "yml": true,
	"xml": true, "log": true, "diff": true, "patch": true, "sql": true,
	"javascript": true, "js": true, "ts": true, "go": true, "python": true,
	"py": true, "shell": true, "sh": true, "php": true, "ruby": true,
	"java": true, "c": true, "cpp": true, "css": true, "post": true,
}

// documentMimetypes are the non-"text/" mimetypes that still carry text.
var documentMimetypes = map[string]bool{
	"application/json": true, "application/xml": true,
	"application/xhtml+xml": true, "application/javascript": true,
	"application/x-yaml": true, "application/yaml": true,
	"application/x-sh": true, "application/sql": true,
}

// genericMimetypes carry no information: Slack falls back to them for any
// upload it cannot classify. They are not a statement that the bytes are
// binary, so the filename is allowed to decide instead.
var genericMimetypes = map[string]bool{
	"":                         true,
	"application/octet-stream": true,
	"binary/octet-stream":      true,
	"application/binary":       true,
}

// documentExtensions are filename suffixes that carry text. Last tier and
// the one that decides in practice: Slack serves an OpenVPN client log as
// application/octet-stream, so mimetype and filetype both said "not a
// document" and the file was skipped — silently, which is what made it
// dangerous. Operational evidence arrives as .log and .conf far more often
// than as anything Slack has a filetype for.
var documentExtensions = map[string]bool{
	"txt": true, "log": true, "out": true, "err": true,
	"md": true, "markdown": true, "html": true, "htm": true,
	"json": true, "csv": true, "tsv": true, "yaml": true, "yml": true,
	"xml": true, "ini": true, "toml": true, "properties": true,
	"conf": true, "cfg": true, "ovpn": true, "diff": true, "patch": true,
	"sql": true, "sh": true, "bash": true, "zsh": true, "py": true,
	"go": true, "js": true, "ts": true, "css": true, "rb": true,
	"php": true, "java": true, "c": true, "h": true, "cpp": true,
}

// fileExtension returns a filename's lowercase extension without the dot.
// Pure.
func fileExtension(name string) string {
	i := strings.LastIndex(name, ".")
	if i < 0 || i == len(name)-1 {
		return ""
	}
	return strings.ToLower(name[i+1:])
}

// isDocumentFile reports whether a Slack attachment is text this tool can
// render, in three tiers: mimetype, then Slack's own filetype (snippets
// and posts often ship with an empty mimetype), then the filename.
//
// The filename tier is consulted ONLY when the mimetype is generic. An
// explicit image/audio/video/zip mimetype is a statement about the bytes,
// and a misleading extension must not be able to override it. Pure.
func isDocumentFile(f goslack.File) bool {
	m := strings.ToLower(strings.TrimSpace(f.Mimetype))
	if strings.HasPrefix(m, "text/") || documentMimetypes[m] {
		return true
	}
	if documentFiletypes[strings.ToLower(strings.TrimSpace(f.Filetype))] {
		return true
	}
	if !genericMimetypes[m] {
		return false
	}
	return documentExtensions[fileExtension(strings.TrimSpace(f.Name))]
}

// ooxmlSpreadsheetExtensions are the Excel formats that are a ZIP of
// XML parts, so the .xlsx reader handles them unchanged: macro-enabled
// workbooks and templates differ from .xlsx in what they may contain,
// not in how the cells are stored.
var ooxmlSpreadsheetExtensions = map[string]bool{
	"xlsx": true, "xlsm": true, "xltx": true, "xltm": true,
}

// isSpreadsheetMimetype reports whether a mimetype names an OOXML
// workbook. Pure.
func isSpreadsheetMimetype(mimetype string) bool {
	m := strings.ToLower(mimetype)
	return strings.Contains(m, "spreadsheetml.sheet") ||
		strings.Contains(m, "spreadsheetml.template") ||
		strings.Contains(m, "ms-excel.sheet.macroenabled") ||
		strings.Contains(m, "ms-excel.template.macroenabled")
}

// isLegacyExcelFile reports whether an attachment is a pre-2007 .xls
// workbook. That format is not a ZIP of XML but an OLE2 container of
// binary BIFF records — a different parser entirely, deliberately not
// written: a partial BIFF reader emits plausible but wrong numbers,
// which is worse than declining. Recognising it still matters, so the
// caller can be told what it is instead of being pointed at
// view_image. Pure.
func isLegacyExcelFile(f goslack.File) bool {
	m := strings.ToLower(f.Mimetype)
	if strings.Contains(m, "vnd.ms-excel") && !strings.Contains(m, "macroenabled") {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(f.Filetype), "xls") {
		return true
	}
	return fileExtension(strings.TrimSpace(f.Name)) == "xls"
}

// isPDFMimetype reports whether a mimetype names a PDF. Pure.
func isPDFMimetype(mimetype string) bool {
	return strings.Contains(strings.ToLower(mimetype), "pdf")
}

// isPDFFile reports whether an attachment is a PDF. PDFs are documents
// in every sense that matters — decks, proposals and reports circulate
// as PDF — but they are binary, so this tool fetches them rather than
// flattening them to text. Pure.
func isPDFFile(f goslack.File) bool {
	return isPDFMimetype(f.Mimetype) ||
		strings.EqualFold(strings.TrimSpace(f.Filetype), "pdf")
}

// isSpreadsheetFile reports whether an attachment is an .xlsx workbook.
// Binary like a PDF, but unlike a PDF it flattens to useful text, so it
// is rendered inline rather than handed back as a path. Pure.
func isSpreadsheetFile(f goslack.File) bool {
	if strings.Contains(strings.ToLower(f.Mimetype), "spreadsheetml.sheet") {
		return true
	}
	if ooxmlSpreadsheetExtensions[strings.ToLower(strings.TrimSpace(f.Filetype))] {
		return true
	}
	return ooxmlSpreadsheetExtensions[fileExtension(strings.TrimSpace(f.Name))]
}

// isReadableDocument is what read_document accepts: text it can render
// inline, spreadsheets it flattens, plus PDFs it hands back as a local
// path. Pure.
// isExternalFile reports whether the attachment lives outside Slack —
// a Google Drive, Dropbox or Box item linked into a conversation rather
// than uploaded to it.
//
// Slack returns full metadata for these (name, mimetype, size), so they
// are indistinguishable from real uploads until you try to fetch one:
// url_private points at the third-party document, and Slack's own
// credentials mean nothing there. The download then fails with a bare
// 401 that reads exactly like a permissions problem on the Slack side,
// which is the wrong place to go looking. See ADR 094.
func isExternalFile(f goslack.File) bool {
	return f.IsExternal || strings.TrimSpace(f.ExternalType) != ""
}

// externalFileNote explains an external attachment and hands back the
// link, so the caller can open it with credentials that apply. Pure.
func externalFileNote(f goslack.File) string {
	host := strings.TrimSpace(f.ExternalType)
	if host == "" {
		host = "external"
	}
	url := strings.TrimSpace(f.URLPrivate)
	msg := fmt.Sprintf(
		"%s is not stored in Slack: it is a linked %s document. Slack holds only its metadata, so no Slack token can fetch the contents.",
		f.Name, host)
	if url != "" {
		msg += "\nOpen it where it lives: " + url
	}
	return msg
}

func isReadableDocument(f goslack.File) bool {
	return isDocumentFile(f) || isPDFFile(f) || isSpreadsheetFile(f)
}

// expectsTextBody reports whether an attachment is *supposed* to contain
// text. It exists to keep downloadFiles' sign-in-page guard honest: that
// guard rejects any download whose first bytes are HTML, which is exactly
// right for audio/video/images but would reject a genuine .html
// attachment as a scope failure. Pure.
func expectsTextBody(f goslack.File) bool {
	return isDocumentFile(f) && !isSpreadsheetFile(f)
}

var (
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	// One expression per element: a combined (script|style) pattern let a
	// <script> close at the first </style> inside its own source, and the
	// rest of the bundle leaked into the "text" (ADR 114).
	htmlScriptRe  = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)
	htmlStyleRe   = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style\s*>`)
	htmlTypeRe    = regexp.MustCompile(`(?i)\btype\s*=\s*["']?([^"'\s>]+)`)
	htmlDataRe    = regexp.MustCompile(`(?is)\sdata-[a-z0-9_-]+\s*=\s*"([^"]{` + strconv.Itoa(minEmbeddedData) + `,})"`)
	base64ShapeRe = regexp.MustCompile(`^[A-Za-z0-9+/=\s]+$`)
	htmlBreakRe   = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/li|/tr|/h[1-6]|/section|/article|/table|/ul|/ol)\b[^>]*>`)
	htmlTagRe     = regexp.MustCompile(`(?s)<[^>]*>`)
	spaceRunRe    = regexp.MustCompile(`[ \t]{2,}`)
	blankRunRe    = regexp.MustCompile(`\n{3,}`)
)

// documentToText renders a downloaded document as plain text: HTML is
// stripped, everything else passes through. The mimetype is a hint, not
// a contract — an exported page is often served as text/plain — so the
// body is sniffed too. Pure.
func documentToText(body, mimetype string) string {
	m := strings.ToLower(mimetype)
	isHTML := strings.Contains(m, "html")
	if !isHTML {
		head := strings.ToLower(strings.TrimSpace(body))
		if len(head) > 1024 {
			head = head[:1024]
		}
		isHTML = strings.HasPrefix(head, "<!doctype html") || strings.HasPrefix(head, "<html")
	}
	if isHTML {
		return htmlToText(body)
	}
	return strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
}

// htmlToText flattens an HTML document to readable plain text: comments,
// scripts and styles are dropped whole (their contents are not prose),
// block-level closers become newlines so structure survives, remaining
// tags are removed, and entities are decoded. Pure.
//
// A self-contained page (an exported viewer, a report bundle) often keeps
// its real content out of the markup: in a non-executable <script> block
// (application/json, text/markdown) or a long data-* attribute, rendered
// by JavaScript at view time. Those are content, not code, so they are
// kept — the executable scripts around them are not.
func htmlToText(s string) string {
	s = htmlCommentRe.ReplaceAllString(s, "")
	s = htmlStyleRe.ReplaceAllString(s, "")

	var embedded []string
	scriptBytes := 0
	s = htmlScriptRe.ReplaceAllStringFunc(s, func(block string) string {
		m := htmlScriptRe.FindStringSubmatch(block)
		typ := ""
		if t := htmlTypeRe.FindStringSubmatch(m[1]); t != nil {
			typ = strings.ToLower(t[1])
		}
		if isExecutableScript(typ) {
			scriptBytes += len(m[2])
			return ""
		}
		if body := strings.TrimSpace(m[2]); body != "" {
			embedded = append(embedded, fmt.Sprintf("[embedded %s]\n%s", typ, body))
		}
		return ""
	})
	for _, m := range htmlDataRe.FindAllStringSubmatch(s, -1) {
		embedded = append(embedded, "[embedded data attribute]\n"+decodeEmbedded(html.UnescapeString(m[1])))
	}

	s = htmlBreakRe.ReplaceAllString(s, "\n")
	s = htmlTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = spaceRunRe.ReplaceAllString(s, " ")

	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	s = strings.Join(lines, "\n")
	s = blankRunRe.ReplaceAllString(s, "\n\n")
	s = strings.TrimSpace(s)

	if len(embedded) > 0 {
		if s != "" {
			s += "\n\n"
		}
		s += strings.Join(embedded, "\n\n")
	}
	// Nothing static to read but a lot of code: the page builds its
	// content in the browser. Say so instead of returning a blank.
	if len([]rune(s)) < shellPageTextLimit && scriptBytes > shellPageScriptMin {
		note := fmt.Sprintf("[this page renders its content with JavaScript at view time (%d KB of script, no static text) — re-run with keep_file to get the raw file]", scriptBytes/1024)
		if s == "" {
			return note
		}
		s += "\n\n" + note
	}
	return s
}

// Thresholds for the embedded-content heuristics. A data-* attribute
// shorter than minEmbeddedData is styling or an ID, not a payload; a page
// with less than shellPageTextLimit characters of static text but more
// than shellPageScriptMin bytes of script is a JavaScript shell.
const (
	minEmbeddedData    = 200
	shellPageTextLimit = 200
	shellPageScriptMin = 20 * 1024
)

// isExecutableScript reports whether a <script> type attribute marks code
// rather than data. No type, and every JavaScript dialect, is code. Pure.
func isExecutableScript(typ string) bool {
	switch typ {
	case "", "module", "text/javascript", "application/javascript", "text/ecmascript",
		"application/ecmascript", "text/jsx", "text/babel", "text/typescript":
		return true
	}
	return false
}

// decodeEmbedded returns a data payload as text: base64 that decodes to
// valid UTF-8 is decoded, anything else is returned as is. Pure.
func decodeEmbedded(v string) string {
	v = strings.TrimSpace(v)
	if base64ShapeRe.MatchString(v) {
		if b, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(v), "")); err == nil && utf8.Valid(b) {
			return string(b)
		}
	}
	return v
}

// truncationNote says how much was cut and how to get the rest. A bare
// "TRUNCATED to 40000 chars" left the reader unable to tell a trimmed
// tail from a document twice as long. See ADR 117.
func truncationNote(maxChars, fullLen int) string {
	return fmt.Sprintf(" — TRUNCATED to %d of %d chars (pass max_chars=%d for all of it)", maxChars, fullLen, fullLen)
}

// truncateText caps s at max characters (not bytes, so multi-byte text
// is never cut mid-rune) and reports whether it had to. Pure.
func truncateText(s string, max int) (string, bool) {
	if max <= 0 {
		return s, false
	}
	r := []rune(s)
	if len(r) <= max {
		return s, false
	}
	return string(r[:max]), true
}
