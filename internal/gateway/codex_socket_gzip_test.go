package gateway

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/yetone/magpie/internal/provider"
)

// OpenCode sends every body to its gateway gzipped (opencode_gzip.go),
// including a Responses turn whose provider has socket=on. The socket's
// body reader must accept that encoding, or the turn silently goes over
// HTTP instead (#9501).
func TestOpenCodeGzipTurnGoesOverWebSocket(t *testing.T) {
	socketOn(t)
	f := &fakeSocketBackend{whole: true, path: "/v1/responses"}
	f.frames = keptReply(f)
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)

	body := []byte(`{"model":"m1","stream":true,"input":"ping"}`)
	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	if _, err := zw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := provider.Provider{ID: "relay", Key: "k", Responses: up.URL + "/v1", Socket: provider.SocketOn}
	req, err := http.NewRequestWithContext(p.Via(t.Context()), http.MethodPost, up.URL+"/v1/responses", bytes.NewReader(zipped.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Encoding", "gzip")
	res, err := codexSocket{next: http.DefaultTransport}.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil || !strings.Contains(string(b), "response.completed") {
		t.Fatalf("reply %q, %v; want a complete turn", b, err)
	}
	if posts, sockets := f.counts(); posts != 0 || sockets != 1 {
		t.Fatalf("%d HTTP posts, %d socket turns; want the gzip turn on the socket", posts, sockets)
	}
	turn := f.turn(0)
	if got := turn.header.Get("Content-Encoding"); got != "" {
		t.Errorf("handshake carries Content-Encoding %q", got)
	}
	m := gjson.ParseBytes(turn.msg)
	if m.Get("type").String() != "response.create" || m.Get("model").String() != "m1" || m.Get("input").String() != "ping" {
		t.Errorf("message %s", turn.msg)
	}
}

// OpenCode names its conversation in x-opencode-session, not Codex's
// Session-Id or Thread-Id. Without it every turn opens a new socket and a
// previous_response_id from the last one is refused (#9501).
func TestCodexKeepKeyReadsOpenCodeSession(t *testing.T) {
	body := []byte(`{"model":"m1","stream":true,"input":"ping"}`)
	req := httptest.NewRequest(http.MethodPost, "https://opencode.ai/v1/responses", strings.NewReader(string(body)))
	req.Header.Set("X-Opencode-Session", "ses_1")
	one := codexKeepKey(req, body)
	if one == "" {
		t.Fatal("OpenCode's session named no kept socket")
	}
	if got := codexKeepKey(req, body); got != one {
		t.Fatalf("the same session's key changed: %q then %q", one, got)
	}
	req.Header.Set("X-Opencode-Session", "ses_2")
	if got := codexKeepKey(req, body); got == one {
		t.Fatal("two OpenCode sessions share a kept socket")
	}
}
