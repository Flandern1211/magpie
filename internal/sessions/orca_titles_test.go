package sessions

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

// orcaSchema is agent_session_records as Orca's agent-session-domain store
// makes it (app.asar's src/main/persistence/agent-session-domain): the whole
// record as JSON, and the native session it runs under as a generated
// column, so a row is found by the id the CLI sent.
const orcaSchema = `CREATE TABLE agent_session_records (
  session_id TEXT PRIMARY KEY,
  record_json TEXT NOT NULL,
  adopted_native_id TEXT GENERATED ALWAYS AS (
    CASE WHEN json_valid(record_json) THEN COALESCE(
      json_extract(record_json,'$.providerHandleChain[#-1].handle.nativeId'),
      json_extract(record_json,'$.providerHandleChain[#-1].handle.sessionId'),
      json_extract(record_json,'$.providerHandleChain[#-1].handle.threadId')) END
  ) VIRTUAL
);
CREATE INDEX agent_session_records_adopted_native ON agent_session_records(adopted_native_id)`

// orcaChat is one chat of Orca's, as its store keeps it.
type orcaChat struct {
	id     string
	record string
}

// orcaChatOf is a chat of Orca's, as its store keeps it: the CLI session it
// runs under, the name it goes by, and whether the user gave that name.
func orcaChatOf(t *testing.T, id, agent, native, name, source string, updated int64) orcaChat {
	t.Helper()
	handle := "sessionId"
	if agent == "codex" {
		handle = "threadId"
	}
	rec := map[string]any{
		"schemaVersion": 2,
		"sessionId":     id,
		"provider":      agent,
		"providerHandleChain": []any{map[string]any{
			"linkId": agent + "-2-" + id,
			"handle": map[string]any{"provider": agent, handle: native},
			"origin": "created",
		}},
		"conversationName": name,
		"createdAt":        updated - 1000,
		"updatedAt":        updated,
	}
	if source != "" {
		rec["conversationNameSource"] = source
	}
	b, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	return orcaChat{id: id, record: string(b)}
}

// newOrcaStore makes Orca's store at path, with the chats given, and keeps
// it open in WAL mode as a running Orca has it.
func newOrcaStore(t *testing.T, path string, chats []orcaChat) *sql.DB {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1) // one connection, so the log stays open
	t.Cleanup(func() { db.Close() })
	for _, q := range []string{"PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0", orcaSchema} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	for _, c := range chats {
		if _, err := db.Exec(`INSERT INTO agent_session_records (session_id, record_json) VALUES (?, ?)`, c.id, c.record); err != nil {
			t.Fatalf("%s: %v", c.id, err)
		}
	}
	return db
}

// Orca keeps the name a chat goes by in its own store, not in the CLI's
// transcript: what the user sees in Orca is the name magpie shows, so it
// reads that store (its conversationName, found by the id the CLI sent).
func TestOrcaTitlesNameItsChats(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Orca", "agent-session-domain.db")
	newOrcaStore(t, path, []orcaChat{
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000001", "claude", "11111111-2222-3333-4444-555555555555", "飞书 CLI 会议日历与员工邀请", "", 200),
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000002", "codex", "01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd", "Codex 的名字", "", 200),
		// the name the user gave in Orca wins over one Orca made
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000003", "claude", "dup-0001", "自动起的名字", "", 300),
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000004", "claude", "dup-0001", "用户改的名字", "user", 100),
		// between two names Orca made, the newer row wins
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000005", "claude", "dup-0002", "旧名字", "", 100),
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000006", "claude", "dup-0002", "新名字", "", 400),
		// a blank name, and one of another agent's chat, are no name
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000007", "claude", "blank-0001", "   ", "", 200),
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000008", "opencode", "other-0001", "别的代理的名字", "", 200),
		// a row that isn't JSON has no native id, and is left out
		{id: "a1000000-0000-0000-0000-000000000009", record: `{"sessionId":"a1`},
	})

	got := orcaTitlesAt(path, []string{
		"claude:11111111-2222-3333-4444-555555555555",
		"codex:01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd",
		"claude:dup-0001",
		"claude:dup-0002",
		"claude:blank-0001",
		"claude:other-0001",
		"codex:other-0001",
		"claude:unknown-0001",
	})
	want := map[string]string{
		"claude:11111111-2222-3333-4444-555555555555": "飞书 CLI 会议日历与员工邀请",
		"codex:01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd":  "Codex 的名字",
		"claude:dup-0001": "用户改的名字",
		"claude:dup-0002": "新名字",
	}
	if len(got) != len(want) {
		t.Fatalf("titles %v, want %v", got, want)
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s titled %q, want %q", k, got[k], w)
		}
	}
}

// The store is read as a running Orca has it: in its log, and without a
// byte written in its folder.
func TestOrcaTitlesReadARunningStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Orca", "agent-session-domain.db")
	db := newOrcaStore(t, path, []orcaChat{
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000001", "claude", "11111111-2222-3333-4444-555555555555", "日志里的名字", "", 200),
	})
	if fi, err := os.Stat(path + "-wal"); err != nil || fi.Size() == 0 {
		t.Fatalf("the chat should be in the log, as a running Orca has it: %v", err)
	}
	before := orcaFolder(t, filepath.Dir(path))
	held := orcaTitlesHeld
	orcaTitlesHeld = 0
	t.Cleanup(func() { orcaTitlesHeld = held })
	orcaTitles.Lock()
	orcaTitles.names, orcaTitles.stamp, orcaTitles.path, orcaTitles.mask, orcaTitles.readMask, orcaTitles.scans = nil, "", "", 0, 0, 0
	orcaTitles.Unlock()

	got := orcaTitlesAt(path, []string{"claude:11111111-2222-3333-4444-555555555555"})
	if got["claude:11111111-2222-3333-4444-555555555555"] != "日志里的名字" {
		t.Fatalf("the name in the log: %v", got)
	}
	if after := orcaFolder(t, filepath.Dir(path)); after != before {
		t.Errorf("Orca's folder changed:\n%s\n→\n%s", before, after)
	}
	// the store is read once, and again only when it changed
	scans := orcaTitles.scans
	for range 3 {
		orcaTitlesAt(path, []string{"claude:11111111-2222-3333-4444-555555555555"})
	}
	if orcaTitles.scans != scans {
		t.Errorf("the store was read %d times, want %d", orcaTitles.scans, scans)
	}
	// a chat named again in Orca is read with its new name
	if _, err := db.Exec(`UPDATE agent_session_records SET record_json = ? WHERE session_id = ?`,
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000001", "claude", "11111111-2222-3333-4444-555555555555", "改过的名字", "", 300).record,
		"a1000000-0000-0000-0000-000000000001"); err != nil {
		t.Fatal(err)
	}
	got = orcaTitlesAt(path, []string{"claude:11111111-2222-3333-4444-555555555555"})
	if got["claude:11111111-2222-3333-4444-555555555555"] != "改过的名字" {
		t.Errorf("after the rename: %v", got)
	}
}

// A store that isn't there is no name, and one that can't be read leaves the
// names last read standing: unknown, not untitled.
func TestOrcaTitlesWithoutAStore(t *testing.T) {
	dir := t.TempDir()
	held := orcaTitlesHeld
	orcaTitlesHeld = 0
	t.Cleanup(func() { orcaTitlesHeld = held })
	orcaTitles.Lock()
	orcaTitles.names, orcaTitles.stamp, orcaTitles.path, orcaTitles.mask, orcaTitles.readMask = nil, "", "", 0, 0
	orcaTitles.Unlock()

	if got := orcaTitlesAt(filepath.Join(dir, "Orca", "agent-session-domain.db"), []string{"claude:11111111-2222-3333-4444-555555555555"}); len(got) != 0 {
		t.Fatalf("no store, no names: %v", got)
	}
	// a file that isn't a database at all
	path := filepath.Join(dir, "Orca", "agent-session-domain.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not a database"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := orcaTitlesAt(path, []string{"claude:11111111-2222-3333-4444-555555555555"}); len(got) != 0 {
		t.Fatalf("an unreadable store, no names: %v", got)
	}
}

// Orca's own name for a chat is the one its store keeps: the unrenderable
// runs in it one space, a blank name none, and a long one cut at 200 UTF-16
// code units (its normalizeAgentSessionConversationName).
func TestOrcaTitleName(t *testing.T) {
	long := strings.Repeat("字", 300)
	emoji := strings.Repeat("😀", 120)
	for _, c := range []struct {
		in, want string
	}{
		{"名字", "名字"},
		{"  名字  ", "名字"},
		{"名字\n\t中间的空白", "名字 中间的空白"},
		{"名字\x00中间", "名字 中间"},
		{"名字\u200B中间", "名字 中间"},
		{"名字\u200C中间", "名字\u200C中间"},
		{"   ", ""},
		{"\u200C\u200D", ""},
		{long, strings.Repeat("字", 200)},
		{emoji, strings.Repeat("😀", 100)},
	} {
		if got := orcaTitleName(c.in); got != c.want {
			t.Errorf("orcaTitleName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// A session of Orca's goes by the name Orca gives it, not by the name the
// CLI wrote: what the user sees in Orca is what magpie shows.
func TestOrcaTitleNamesTheSessions(t *testing.T) {
	claude, _ := setup(t)
	dir := filepath.Dir(claude)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "appdata"))
	path := filepath.Join(dir, "appdata", "Orca", "agent-session-domain.db")
	newOrcaStore(t, path, []orcaChat{
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000001", "claude", "11111111-2222-3333-4444-555555555555", "飞书 CLI 会议日历与员工邀请", "", 200),
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000002", "codex", "01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd", "图谱构建：Workflow 还是 Agent？", "", 200),
	})
	held := orcaTitlesHeld
	orcaTitlesHeld = 0
	t.Cleanup(func() { orcaTitlesHeld = held })
	orcaTitles.Lock()
	orcaTitles.names, orcaTitles.stamp, orcaTitles.path, orcaTitles.mask, orcaTitles.readMask = nil, "", "", 0, 0
	orcaTitles.Unlock()

	ss := List(0)
	if len(ss) != 2 {
		t.Fatalf("want 2 sessions, got %d: %+v", len(ss), ss)
	}
	want := map[string]string{
		"11111111-2222-3333-4444-555555555555": "飞书 CLI 会议日历与员工邀请",
		"01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd": "图谱构建：Workflow 还是 Agent？",
	}
	for _, s := range ss {
		if s.Title != want[s.ID] {
			t.Errorf("%s titled %q, want %q", s.Agent, s.Title, want[s.ID])
		}
	}
	titles := Titles([]string{"claude:11111111-2222-3333-4444-555555555555", "codex:01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd"})
	if titles["claude:11111111-2222-3333-4444-555555555555"] != "飞书 CLI 会议日历与员工邀请" {
		t.Errorf("Titles: %v", titles)
	}
	if titles["codex:01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd"] != "图谱构建：Workflow 还是 Agent？" {
		t.Errorf("Titles: %v", titles)
	}
}

// A chat of Orca's keeps its name even when the CLI's transcript is gone:
// the Routing page asks for titles by the id it saw, and the name the user
// sees in Orca is the one magpie shows.
func TestOrcaTitleWithoutTheCLIFile(t *testing.T) {
	claude, _ := setup(t)
	dir := filepath.Dir(claude)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "appdata"))
	path := filepath.Join(dir, "appdata", "Orca", "agent-session-domain.db")
	newOrcaStore(t, path, []orcaChat{
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000001", "claude", "99999999-2222-3333-4444-555555555555", "没有会话文件的聊天", "", 200),
	})
	orcaTitles.Lock()
	orcaTitles.names, orcaTitles.stamp, orcaTitles.path, orcaTitles.mask, orcaTitles.readMask = nil, "", "", 0, 0
	orcaTitles.Unlock()

	got := Titles([]string{"claude:99999999-2222-3333-4444-555555555555"})
	if got["claude:99999999-2222-3333-4444-555555555555"] != "没有会话文件的聊天" {
		t.Errorf("Titles without the CLI file: %v", got)
	}
}

// The store holds both Claude Code's and Codex's chats. One the user
// didn't allow is not read, even when the other is.
func TestOrcaTitlesRespectTheAgentRead(t *testing.T) {
	claude, _ := setup(t)
	dir := filepath.Dir(claude)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "appdata"))
	path := filepath.Join(dir, "appdata", "Orca", "agent-session-domain.db")
	newOrcaStore(t, path, []orcaChat{
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000001", "claude", "11111111-2222-3333-4444-555555555555", "Claude 的名字", "", 200),
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000002", "codex", "01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd", "Codex 的名字", "", 200),
	})
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{Asked: true, Agents: map[string]bool{"claude": true, "codex": false}}
	}); err != nil {
		t.Fatal(err)
	}
	Reset()

	got := OrcaTitles([]string{"claude:11111111-2222-3333-4444-555555555555", "codex:01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd"})
	if got["claude:11111111-2222-3333-4444-555555555555"] != "Claude 的名字" {
		t.Errorf("the allowed agent: %v", got)
	}
	if _, ok := got["codex:01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd"]; ok {
		t.Errorf("the agent that wasn't allowed: %v", got)
	}
	orcaTitles.Lock()
	mask := orcaTitles.mask
	orcaTitles.Unlock()
	if mask != orcaClaude {
		t.Errorf("read agents %d, want only Claude (%d)", mask, orcaClaude)
	}
}

// A store's names are its own: another path never inherits them, an
// unreadable store leaves the last good names standing, and a store gone
// takes its names with it.
func TestOrcaTitlesPathIsolationAndLastGood(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "A", "agent-session-domain.db")
	pathB := filepath.Join(dir, "B", "agent-session-domain.db")
	dbA := newOrcaStore(t, pathA, []orcaChat{
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000001", "claude", "11111111-2222-3333-4444-555555555555", "A 的名字", "", 200),
	})
	newOrcaStore(t, pathB, []orcaChat{
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000002", "claude", "11111111-2222-3333-4444-555555555555", "B 的名字", "", 200),
	})
	held := orcaTitlesHeld
	orcaTitlesHeld = 0
	t.Cleanup(func() {
		orcaTitlesHeld = held
		orcaTitles.Lock()
		orcaTitles.names, orcaTitles.stamp, orcaTitles.path, orcaTitles.mask, orcaTitles.readMask = nil, "", "", 0, 0
		orcaTitles.Unlock()
	})
	orcaTitles.Lock()
	orcaTitles.names, orcaTitles.stamp, orcaTitles.path, orcaTitles.mask, orcaTitles.readMask = nil, "", "", 0, 0
	orcaTitles.Unlock()

	keys := []string{"claude:11111111-2222-3333-4444-555555555555"}
	if got := orcaTitlesAt(pathA, keys)["claude:11111111-2222-3333-4444-555555555555"]; got != "A 的名字" {
		t.Fatalf("store A: %q", got)
	}
	// the same store unreadable keeps its last good name
	dbA.Close()
	if err := os.WriteFile(pathA, []byte("not a database"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := orcaTitlesAt(pathA, keys)["claude:11111111-2222-3333-4444-555555555555"]; got != "A 的名字" {
		t.Errorf("an unreadable store lost its last good name: %q", got)
	}
	if err := os.Remove(pathA); err != nil {
		t.Fatal(err)
	}
	if got := orcaTitlesAt(pathA, keys); len(got) != 0 {
		t.Errorf("a store gone kept its name: %v", got)
	}
	if got := orcaTitlesAt(pathB, keys)["claude:11111111-2222-3333-4444-555555555555"]; got != "B 的名字" {
		t.Fatalf("store B inherited A's name: %q", got)
	}
	// a third store that can't be read doesn't inherit B's either
	pathC := filepath.Join(dir, "C", "agent-session-domain.db")
	if err := os.MkdirAll(filepath.Dir(pathC), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathC, []byte("not a database"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := orcaTitlesAt(pathC, keys); len(got) != 0 {
		t.Fatalf("an unreadable store inherited a name: %v", got)
	}
}

// A gateway-only chat of Orca's goes by the name Orca gives it, before the
// first prompt magpie recorded, in the Sessions list and the stats.
func TestOrcaTitlesNameGatewaySessions(t *testing.T) {
	claude, _ := setup(t)
	dir := filepath.Dir(claude)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "appdata"))
	path := filepath.Join(dir, "appdata", "Orca", "agent-session-domain.db")
	newOrcaStore(t, path, []orcaChat{
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000001", "claude", "99999999-2222-3333-4444-555555555555", "没有会话文件的 Claude 聊天", "", 200),
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000002", "codex", "88888888-2222-3333-4444-555555555555", "没有会话文件的 Codex 聊天", "", 200),
	})
	Reset()

	external := []ExternalSession{
		{Agent: "claude", ID: "99999999-2222-3333-4444-555555555555", Title: "Claude 的第一句话", Last: time.Unix(3, 0)},
		{Agent: "codex", ID: "88888888-2222-3333-4444-555555555555", Title: "Codex 的第一句话", Last: time.Unix(2, 0)},
		{Agent: "pi", ID: "77777777-2222-3333-4444-555555555555", Title: "Pi 的第一句话", Last: time.Unix(1, 0)},
	}
	want := map[string]string{
		"claude:99999999-2222-3333-4444-555555555555": "没有会话文件的 Claude 聊天",
		"codex:88888888-2222-3333-4444-555555555555":  "没有会话文件的 Codex 聊天",
		"pi:77777777-2222-3333-4444-555555555555":     "Pi 的第一句话",
	}
	check := func(where string, ss []Session) {
		for _, s := range ss {
			if s.Title != want[s.Agent+":"+s.ID] {
				t.Errorf("%s: %s titled %q, want %q", where, s.Agent, s.Title, want[s.Agent+":"+s.ID])
			}
		}
	}
	check("MergeExternal", MergeExternal(nil, external))
	for _, s := range MergeExternalStats(Stats{}, nil, external).AllSessions() {
		if s.Title != want[s.Agent+":"+s.ID] {
			t.Errorf("MergeExternalStats: %s titled %q, want %q", s.Agent, s.Title, want[s.Agent+":"+s.ID])
		}
	}
}

// Codex's own thread name is not the name Orca shows: Routing and the
// Context page read CodexSessionTitles, which puts Orca's name first.
func TestCodexSessionTitlesPreferOrca(t *testing.T) {
	claude, codex := setup(t)
	dir := filepath.Dir(claude)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "appdata"))
	path := filepath.Join(dir, "appdata", "Orca", "agent-session-domain.db")
	newOrcaStore(t, path, []orcaChat{
		orcaChatOf(t, "a1000000-0000-0000-0000-000000000001", "codex", "01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd", "Orca 给 Codex 的名字", "", 200),
	})
	if err := os.WriteFile(filepath.Join(codex, "session_index.jsonl"), []byte(`{"id":"01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd","thread_name":"Codex 自己的名字","updated_at":"2026-09-23T00:27:30Z"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	Reset()

	if got := CodexSessionTitles([]string{"01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd"})["01a0bdc9-b5fd-7e63-9658-68bc8dce5ecd"]; got != "Orca 给 Codex 的名字" {
		t.Errorf("CodexSessionTitles = %q, want Orca's name", got)
	}
}

// Orca's store is in its Electron appData folder on every system, as
// Orca's resolveDataDir puts it.
func TestOrcaAppData(t *testing.T) {
	home := t.TempDir()
	t.Setenv("APPDATA", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	for goos, want := range map[string]string{
		"darwin":  filepath.Join(home, "Library", "Application Support"),
		"windows": filepath.Join(home, "AppData", "Roaming"),
		"linux":   filepath.Join(home, ".config"),
	} {
		if got := orcaAppData(goos, home); got != want {
			t.Errorf("%s: appData %q, want %q", goos, got, want)
		}
	}
	t.Setenv("APPDATA", filepath.Join(home, "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	if got := orcaAppData("windows", home); got != filepath.Join(home, "Roaming") {
		t.Errorf("windows with APPDATA: %q", got)
	}
	if got := orcaAppData("linux", home); got != filepath.Join(home, "xdg") {
		t.Errorf("linux with XDG_CONFIG_HOME: %q", got)
	}
}

// orcaFolder is each file of dir with its size, as a running Orca's folder
// is left by a reader.
func orcaFolder(t *testing.T, dir string) string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var s string
	for _, e := range es {
		fi, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		if e.Name() == "agent-session-domain.db-shm" {
			continue // SQLite's own index of the log, whose size moves as it reads
		}
		s += e.Name() + " " + itoa(int(fi.Size())) + "\n"
	}
	return s
}
