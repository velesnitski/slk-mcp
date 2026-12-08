package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/velesnitski/slk-mcp/internal/slack"
)

// Muting a get_my_actions item: the operator decided to leave a ping alone,
// so it is hidden until its thread or conversation gets a new message after
// the mute; then it is listed again on its own. Mutes live in a small local
// file next to the Slack preferences (same state directory, same atomic
// owner-only writer), keyed by channel and message ts. See ADR 165.

// storedMutes is the mute file's content: item key → when it was muted.
type storedMutes struct {
	Mutes map[string]time.Time `json:"mutes"`
}

// muteMaxAge drops mutes older than get_my_actions' widest window (30
// days): their items can no longer be listed.
const muteMaxAge = 31 * 24 * time.Hour

var mutesMu sync.Mutex

func (h *Hub) mutesPath() string {
	if h.cfg.StateDir == "" {
		return ""
	}
	return filepath.Join(h.cfg.StateDir, "slack-mutes.json")
}

// readMutes is the stored mutes; a missing or unreadable file is none.
func readMutes(path string) map[string]time.Time {
	out := map[string]time.Time{}
	if path == "" {
		return out
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	var sm storedMutes
	if json.Unmarshal(raw, &sm) == nil {
		for k, at := range sm.Mutes {
			out[k] = at
		}
	}
	return out
}

// itemKey names one message: "C123/1700000000.000100". A channel ID with
// a microsecond ts identifies a message on its own, and the key can be
// read off a permalink, which names no workspace.
func itemKey(channel, ts string) string { return channel + "/" + ts }

func (it *actionItem) key() string { return itemKey(it.channel(), it.hit.Timestamp) }

var (
	keyChanRe = regexp.MustCompile(`^[CDG][A-Z0-9]+$`)
	keyTSRe   = regexp.MustCompile(`^\d+\.\d{6}$`)
)

// parseItemKey reads an item key or a message permalink.
func parseItemKey(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if strings.Contains(ref, "/archives/") {
		pl, err := slack.ParseSlackPermalink(ref)
		if err != nil || pl == nil || !keyChanRe.MatchString(pl.ChannelID) || !keyTSRe.MatchString(pl.TS) {
			return "", false
		}
		return itemKey(pl.ChannelID, pl.TS), true
	}
	ch, ts, ok := strings.Cut(ref, "/")
	if !ok || !keyChanRe.MatchString(ch) || !keyTSRe.MatchString(ts) {
		return "", false
	}
	return itemKey(ch, ts), true
}

// updateMutes stores the mute and unmute refs (keys or permalinks) and
// returns the mutes now in force with a line saying what changed. With
// nothing to change it only reads.
func (h *Hub) updateMutes(mute, unmute []string, now time.Time) (map[string]time.Time, string, error) {
	path := h.mutesPath()
	if len(mute) == 0 && len(unmute) == 0 {
		return readMutes(path), "", nil
	}
	if path == "" {
		return nil, "", fmt.Errorf("mute needs local state, which is off (SLACK_STATE_DIR=off)")
	}
	var bad []string
	parse := func(refs []string) []string {
		var keys []string
		for _, r := range refs {
			if k, ok := parseItemKey(r); ok {
				keys = append(keys, k)
			} else {
				bad = append(bad, r)
			}
		}
		return keys
	}
	muteKeys, unmuteKeys := parse(mute), parse(unmute)
	if len(bad) > 0 {
		return nil, "", fmt.Errorf("not an item key (C123/1700000000.000100) or message permalink: %s", strings.Join(bad, ", "))
	}

	mutesMu.Lock()
	defer mutesMu.Unlock()
	mutes := readMutes(path)
	for k, at := range mutes {
		if now.Sub(at) > muteMaxAge {
			delete(mutes, k)
		}
	}
	for _, k := range muteKeys {
		mutes[k] = now.UTC()
	}
	unmuted := 0
	for _, k := range unmuteKeys {
		if _, ok := mutes[k]; ok {
			delete(mutes, k)
			unmuted++
		}
	}
	if err := writeStateFile(path, storedMutes{Mutes: mutes}); err != nil {
		return nil, "", err
	}
	var parts []string
	if len(muteKeys) > 0 {
		parts = append(parts, fmt.Sprintf("muted %s – hidden until a new message in its thread or conversation", strings.Join(muteKeys, ", ")))
	}
	if len(unmuteKeys) > 0 {
		parts = append(parts, fmt.Sprintf("unmuted %d of %d", unmuted, len(unmuteKeys)))
	}
	return mutes, "_" + strings.Join(parts, " · ") + "_", nil
}

// isMuted reports whether an item is muted and nothing was written in its
// thread or conversation since: a later message lifts the mute.
func isMuted(it *actionItem, mutes map[string]time.Time) bool {
	at, ok := mutes[it.key()]
	if !ok {
		return false
	}
	latest := it.latest
	if latest < it.ts {
		latest = it.ts
	}
	return latest <= float64(at.UnixNano())/1e9
}
