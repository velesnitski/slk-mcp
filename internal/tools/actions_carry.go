package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	goslack "github.com/slack-go/slack"

	"github.com/velesnitski/slk-mcp/internal/actions"
)

// Carrying open items forward: a commitment older than the search window,
// or past the search page limit, used to leave get_my_actions without a
// word while still open. Each run now remembers where its open items are
// and the next one re-reads those the search no longer returns, so an item
// leaves the list only when it is settled, deleted or carryMaxAge old. The
// file holds references, never message text. See ADR 168.

// carryMaxAge is how long an open item is carried, counted from its
// message: get_my_actions' widest window, as for mutes.
const carryMaxAge = muteMaxAge

// carriedRef is where one open item is: what a search hit has and a
// re-read message lacks.
type carriedRef struct {
	Name      string `json:"name,omitempty"` // channel name, or the peer's ID in a DM
	MPIM      bool   `json:"mpim,omitempty"`
	Permalink string `json:"permalink,omitempty"` // carries the thread root
}

// storedOpenItems is the file's content: workspace → item key → ref.
type storedOpenItems struct {
	Open map[string]map[string]carriedRef `json:"open"`
}

var openItemsMu sync.Mutex

func (h *Hub) openItemsPath() string {
	if h.cfg.StateDir == "" {
		return ""
	}
	return filepath.Join(h.cfg.StateDir, "slack-open-items.json")
}

// readOpenItems is the stored refs; a missing or unreadable file is none.
func readOpenItems(path string) storedOpenItems {
	var s storedOpenItems
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(raw, &s)
		}
	}
	if s.Open == nil {
		s.Open = map[string]map[string]carriedRef{}
	}
	return s
}

// loadCarried is this workspace's open items from earlier runs.
func (h *Hub) loadCarried(now time.Time) map[string]carriedRef {
	out := map[string]carriedRef{}
	for k, ref := range readOpenItems(h.openItemsPath()).Open[h.workspaceName()] {
		_, ts, _ := strings.Cut(k, "/")
		sec, err := strconv.ParseFloat(ts, 64)
		if err == nil && now.Sub(time.Unix(int64(sec), 0)) <= carryMaxAge {
			out[k] = ref
		}
	}
	return out
}

// saveCarried replaces this workspace's open items.
func (h *Hub) saveCarried(open map[string]carriedRef) {
	path := h.openItemsPath()
	if path == "" {
		return
	}
	openItemsMu.Lock()
	defer openItemsMu.Unlock()
	s := readOpenItems(path)
	if len(open) == 0 && len(s.Open[h.workspaceName()]) == 0 {
		return
	}
	s.Open[h.workspaceName()] = open
	if err := writeStateFile(path, s); err != nil {
		h.log.Warn("open items not saved", "err", err)
	}
}

// rereadCarried fetches the carried messages the searches did not return,
// shaped as search hits so they are classified and judged like any other.
// unread are the keys that could not be read; a deleted message is in
// neither.
func (h *Hub) rereadCarried(ctx context.Context, carried map[string]carriedRef, found map[string]bool) (hits []goslack.SearchMessage, unread []string) {
	jobs := make(chan func(), len(carried))
	pending := map[string]bool{}
	var mu sync.Mutex
	for k, ref := range carried {
		if found[k] {
			continue
		}
		pending[k] = true
		channel, ts, _ := strings.Cut(k, "/")
		jobs <- func() {
			m, err := h.Messages().MessageAt(ctx, channel, ts)
			gone := err != nil && (strings.Contains(err.Error(), "no message found") || strings.Contains(err.Error(), "thread_not_found"))
			if err != nil && !gone {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			delete(pending, k)
			if gone {
				return
			}
			hit := goslack.SearchMessage{User: m.User, Text: m.Text, Timestamp: ts, Permalink: ref.Permalink}
			hit.Channel.ID, hit.Channel.Name, hit.Channel.IsMPIM = channel, ref.Name, ref.MPIM
			hits = append(hits, hit)
		}
	}
	close(jobs)
	runJobs(ctx, jobs)
	for k := range pending {
		unread = append(unread, k)
	}
	return hits, unread
}

// openToCarry is what the next run must not lose: items listed now, open
// items due later, and those already carried that nobody has answered.
func openToCarry(items []*actionItem, p actionParams, selfID string, carried map[string]carriedRef) map[string]carriedRef {
	out := map[string]carriedRef{}
	today := midnightOf(p.now)
	for _, it := range items {
		if it.outcome.Status.IsClosed() {
			continue
		}
		_, before := carried[it.key()]
		b := bucketFor(it, p, selfID)
		if b == bucketDue || b == bucketPing || it.due.Day.After(today) || (before && it.outcome.Status == actions.Open) {
			out[it.key()] = carriedRef{Name: it.hit.Channel.Name, MPIM: it.hit.Channel.IsMPIM, Permalink: it.hit.Permalink}
		}
	}
	return out
}

// carryNote says what the search alone would have hidden. Pure.
func carryNote(reread, unread, overLimit, limit int) string {
	var parts []string
	if reread > 0 {
		parts = append(parts, fmt.Sprintf("%d known item(s) outside the search re-checked", reread))
	}
	if unread > 0 {
		parts = append(parts, fmt.Sprintf("%d known open item(s) could not be re-read, kept for the next run", unread))
	}
	if overLimit > 0 {
		parts = append(parts, fmt.Sprintf("%d older commitment(s) past limit=%d not checked – raise limit to include them", overLimit, limit))
	}
	return strings.Join(parts, " · ")
}
