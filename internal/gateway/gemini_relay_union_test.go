package gateway

import (
	"net/http"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// iridite (#9460): a Gemini model behind a custom OpenAI Responses relay
// (Databricks AI Gateway serving system.ai.gemini-4-neon) is sent a tool
// schema with a list of types ("type": ["string", "null"]), and the relay
// turns it into a list of Google's own, which its Proto API refuses
// ("Proto field is not repeating, cannot start list"). The list goes as
// the one type it holds, a null beside it as nullable.
func TestGeminiRelayTypeListGoesAsOneType(t *testing.T) {
	f := &fake{t: t, reply: sse(
		`data: {"type":"response.created","response":{"id":"r1","model":"system.ai.gemini-4-neon"}}`,
		`data: {"type":"response.completed","response":{"id":"r1","output":[],"usage":{"input_tokens":5,"output_tokens":2}}}`)}
	f.refuse = func(body []byte) (int, string) {
		if strings.Contains(string(body), `"type":[`) {
			return http.StatusBadRequest, `{"error":{"code":400,"message":"Invalid JSON payload received. Unknown name \"type\" at 'tools[0].function_declarations[0].parameters.properties[0].value': Proto field is not repeating, cannot start list.","status":"INVALID_ARGUMENT"}}`
		}
		return 0, ""
	}
	up := setup(t, provider.Responses, f)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k",
		Responses: up.URL + "/v1", Models: []string{"system.ai.gemini-4-neon"}}); err != nil {
		t.Fatal(err)
	}
	code, body := post(t, "/v1/responses", `{"model":"relay/system.ai.gemini-4-neon","stream":true,"input":"hi",`+
		`"tools":[{"type":"function","name":"grep","parameters":{"type":"object","properties":{"pattern":{"type":["string","null"]}}}}]}`)
	if code != 200 {
		t.Fatalf("status %d: %s", code, body)
	}
	if strings.Contains(string(f.got), `"type":[`) {
		t.Fatalf("the relay was sent a list of types: %s", f.got)
	}
	if !strings.Contains(string(f.got), `"type":"string"`) {
		t.Fatalf("the relay was sent no type: %s", f.got)
	}
	if !strings.Contains(string(f.got), `"nullable":true`) {
		t.Fatalf("the relay was sent no nullable beside the type: %s", f.got)
	}
}

// A model that does not name a Gemini keeps the client's type list: the
// one-type rule is Google's, not a rewrite of every relay's schema.
func TestGeminiRelayTypeListUntouchedForOtherModels(t *testing.T) {
	f := &fake{t: t, reply: sse(
		`data: {"type":"response.created","response":{"id":"r1","model":"relay/other-model"}}`,
		`data: {"type":"response.completed","response":{"id":"r1","output":[],"usage":{"input_tokens":5,"output_tokens":2}}}`)}
	up := setup(t, provider.Responses, f)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k",
		Responses: up.URL + "/v1", Models: []string{"other-model"}}); err != nil {
		t.Fatal(err)
	}
	code, body := post(t, "/v1/responses", `{"model":"relay/other-model","stream":true,"input":"hi",`+
		`"tools":[{"type":"function","name":"grep","parameters":{"type":"object","properties":{"pattern":{"type":["string","null"]}}}}]}`)
	if code != 200 {
		t.Fatalf("status %d: %s", code, body)
	}
	if !strings.Contains(string(f.got), `"type":["string","null"]`) {
		t.Fatalf("a non-Gemini relay's type list was rewritten: %s", f.got)
	}
	if strings.Contains(string(f.got), `"nullable"`) {
		t.Fatalf("a non-Gemini relay got a nullable it did not ask for: %s", f.got)
	}
}
