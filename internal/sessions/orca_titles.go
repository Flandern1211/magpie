package sessions

import (
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/sqlitedb"
)

// Orca (orca.dev, github.com/stablyai/orca, read at v1.4.290) runs the
// user's own Codex and Claude Code CLIs, but keeps its own record of every
// chat. The name the user sees is the row's conversationName in
// agent-session-domain.db, not the title the CLI wrote, so magpie reads it
// by the native session id and uses it as the session's name.
//
// A name the user gave in Orca wins over one Orca made; between two it
// made, the newer updatedAt (milliseconds) wins.

// orcaTitles are the names Orca gives the CLI sessions, by agent and native
// session id.
var orcaTitles struct {
	sync.Mutex
	path     string
	stamp    string
	at       time.Time
	mask     uint8 // the agents asked for: orcaClaude, orcaCodex
	readMask uint8 // the agents the last read (or a missing store) covered
	names    map[string]map[string]string
	scans    int // how many times the store was read, for tests
}

const (
	orcaClaude = 1 << iota
	orcaCodex
)

// orcaTitlesHeld is how long the names read stand before the store is
// looked at again. Tests set it to 0.
var orcaTitlesHeld = 2 * time.Second

// OrcaTitleDBPath is where Orca keeps its chats' store: its Electron
// appData folder's Orca (Orca's resolveDataDir), which is %APPDATA% on
// Windows, ~/Library/Application Support on macOS and $XDG_CONFIG_HOME or
// ~/.config elsewhere. "" when the home folder isn't known.
func OrcaTitleDBPath() string {
	home, err := appdir.Home()
	if err != nil {
		return ""
	}
	return filepath.Join(orcaAppData(runtime.GOOS, home), "Orca", "agent-session-domain.db")
}

// orcaAppData is Orca's Electron appData folder on goos (its resolveDataDir).
func orcaAppData(goos, home string) string {
	switch goos {
	case "windows":
		if d := appdir.Getenv("APPDATA"); d != "" {
			return d
		}
		return filepath.Join(home, "AppData", "Roaming")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support")
	default:
		if d := appdir.Getenv("XDG_CONFIG_HOME"); d != "" {
			return d
		}
		return filepath.Join(home, ".config")
	}
}

// OrcaTitles are the names Orca gives the CLI sessions keys name, those it
// has one for. A key of another agent is not Orca's, and a store that can't
// be read leaves the names last read standing: unknown, not untitled.
func OrcaTitles(keys []string) map[string]string {
	out := map[string]string{}
	var allowed []string
	var claude, codex, askedClaude, askedCodex bool
	for _, k := range keys {
		agent, _, ok := strings.Cut(k, ":")
		if !ok {
			continue
		}
		switch agent {
		case "claude":
			if !askedClaude {
				claude, askedClaude = Reads("claude"), true
			}
			if !claude {
				continue
			}
		case "codex":
			if !askedCodex {
				codex, askedCodex = Reads("codex"), true
			}
			if !codex {
				continue
			}
		default:
			continue
		}
		allowed = append(allowed, k)
	}
	if len(allowed) == 0 {
		return out
	}
	return orcaTitlesAt(OrcaTitleDBPath(), allowed)
}

// orcaTitle is the name Orca gives the CLI session id of agent, "" when it
// has none. The store is read at most once in orcaTitlesHeld, and again
// only when it or its log changed.
func orcaTitle(agent, id string) string {
	var mask uint8
	switch agent {
	case "claude":
		mask = orcaClaude
	case "codex":
		mask = orcaCodex
	default:
		return ""
	}
	if id == "" {
		return ""
	}
	orcaTitles.Lock()
	defer orcaTitles.Unlock()
	ensureOrcaTitles(OrcaTitleDBPath(), mask)
	return orcaTitles.names[agent][id]
}

// orcaTitlesAt are the names in the store at path for the keys that are
// CLI sessions of Orca's. The store is read at most once in
// orcaTitlesHeld, and again only when it or its log changed.
func orcaTitlesAt(path string, keys []string) map[string]string {
	out := map[string]string{}
	if path == "" {
		return out
	}
	var mask uint8
	for _, k := range keys {
		if strings.HasPrefix(k, "claude:") {
			mask |= orcaClaude
		}
		if strings.HasPrefix(k, "codex:") {
			mask |= orcaCodex
		}
	}
	if mask == 0 {
		return out
	}
	orcaTitles.Lock()
	defer orcaTitles.Unlock()
	ensureOrcaTitles(path, mask)
	for _, k := range keys {
		agent, id, ok := strings.Cut(k, ":")
		if !ok {
			continue
		}
		if name := orcaTitles.names[agent][id]; name != "" {
			out[k] = name
		}
	}
	return out
}

// ensureOrcaTitles reads the store when the names are old, or when they
// don't include an agent asked for yet. The caller holds orcaTitles.
func ensureOrcaTitles(path string, mask uint8) {
	if orcaTitles.names == nil || time.Since(orcaTitles.at) >= orcaTitlesHeld ||
		orcaTitles.path != path || orcaTitles.mask&mask != mask {
		scanOrcaTitles(path, mask)
	}
}

// scanOrcaTitles reads the names again when the store or its log changed;
// the caller holds orcaTitles. A store that can't be read leaves the names
// last read standing: unknown, not untitled. A store that is gone takes its
// names with it. Only the agents in mask are read: one store holds both
// Claude Code's and Codex's chats, and one the user didn't allow is not read.
func scanOrcaTitles(path string, mask uint8) {
	defer func() { orcaTitles.at = time.Now() }()
	if orcaTitles.path != path {
		// another store's names are not this one's, even before this one
		// can be read
		orcaTitles.names, orcaTitles.stamp, orcaTitles.mask, orcaTitles.readMask, orcaTitles.path = map[string]map[string]string{}, "", 0, 0, path
	}
	mask |= orcaTitles.mask
	orcaTitles.mask = mask
	main, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		orcaTitles.names, orcaTitles.stamp, orcaTitles.readMask = map[string]map[string]string{}, "", mask
		return
	} else if err != nil {
		return
	}
	stamp := main.ModTime().String() + "|" + strconv.FormatInt(main.Size(), 10)
	if wal, err := os.Stat(path + "-wal"); err == nil {
		stamp += "|" + wal.ModTime().String() + "|" + strconv.FormatInt(wal.Size(), 10)
	}
	if orcaTitles.names != nil && stamp == orcaTitles.stamp && orcaTitles.readMask&mask == mask {
		return
	}
	names, ok := readOrcaTitles(path, mask)
	if !ok {
		return
	}
	orcaTitles.names, orcaTitles.stamp, orcaTitles.readMask = names, stamp, mask
}

// orcaTitleName is one name of Orca's, as its own store keeps it: the
// unrenderable runs in it one space, the blank names none, and the long
// ones cut at 200 UTF-16 code units (its normalizeAgentSessionConversationName).
func orcaTitleName(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		switch {
		case unicode.IsSpace(r), unicode.IsControl(r), unicode.Is(unicode.Zl, r), unicode.Is(unicode.Zp, r),
			r == '\uFEFF', unicode.Is(unicode.Cf, r) && r != '\u200C' && r != '\u200D':
			space = b.Len() > 0
		default:
			if space {
				b.WriteByte(' ')
				space = false
			}
			b.WriteRune(r)
		}
	}
	name := strings.TrimSpace(b.String())
	if name == "" || strings.Trim(name, " \u200C\u200D") == "" {
		return ""
	}
	return cutOrcaTitleName(name)
}

// cutOrcaTitleName is the name cut at 200 UTF-16 code units, as Orca cuts
// it, without the dangle its cut may leave.
func cutOrcaTitleName(s string) string {
	const most = 200
	units := 0
	for i, r := range s {
		n := 1
		if r > 0xFFFF {
			n = 2
		}
		if units+n > most {
			s = s[:i]
			break
		}
		units += n
	}
	return strings.TrimRightFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == '\u200C' || r == '\u200D'
	})
}

// readOrcaTitles are the names in the store at path, by agent and native
// session id. The store's generated adopted_native_id is the last provider
// handle's native id, so a row is found by the Claude Code session UUID or
// Codex thread id the client sent. False when the store can't be read: the
// names last read stand then, which is unknown, not untitled.
func readOrcaTitles(path string, mask uint8) (map[string]map[string]string, bool) {
	db, done, err := sqlitedb.OpenReadOnly(path, sqlitedb.WALState(path))
	if err != nil {
		return nil, false
	}
	defer done()
	orcaTitles.scans++
	var agents []string
	if mask&orcaClaude != 0 {
		agents = append(agents, "claude")
	}
	if mask&orcaCodex != 0 {
		agents = append(agents, "codex")
	}
	args := make([]any, len(agents))
	for i, agent := range agents {
		args[i] = agent
	}
	rows, err := db.Query(`SELECT json_extract(record_json, '$.provider'), adopted_native_id,
		json_extract(record_json, '$.conversationName'), json_extract(record_json, '$.conversationNameSource'),
		json_extract(record_json, '$.updatedAt')
		FROM agent_session_records
		WHERE adopted_native_id IS NOT NULL
		  AND json_extract(record_json, '$.provider') IN (?`+strings.Repeat(",?", len(agents)-1)+`)
		ORDER BY rowid`, args...)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	type candidate struct {
		name    string
		user    bool
		updated int64
	}
	type key struct{ agent, native string }
	found := map[key]candidate{}
	for rows.Next() {
		var agent, native string
		var name, source sql.NullString
		var updated sql.NullInt64
		if err := rows.Scan(&agent, &native, &name, &source, &updated); err != nil {
			return nil, false
		}
		if agent != "claude" && agent != "codex" || native == "" {
			continue
		}
		n := orcaTitleName(name.String)
		if n == "" {
			continue
		}
		k := key{agent, native}
		c := candidate{name: n, user: source.String == "user", updated: updated.Int64}
		old, seen := found[k]
		if !seen || c.user && !old.user || c.user == old.user && c.updated >= old.updated {
			found[k] = c
		}
	}
	if rows.Err() != nil {
		return nil, false
	}
	out := make(map[string]map[string]string, 2)
	for k, c := range found {
		if out[k.agent] == nil {
			out[k.agent] = make(map[string]string)
		}
		out[k.agent][k.native] = c.name
	}
	return out, true
}
