package gateway

import (
	"bytes"
	"sort"
	"strings"

	"github.com/tidwall/gjson"
)

// geminiTypeLists is body with every tool schema's type list ("type":
// ["number", "null"]) written as the one type it holds, a null beside it
// as nullable, for a Gemini model whoever serves it. Google's Schema takes
// one type a node and refuses a list ("Proto field is not repeating,
// cannot start list", #9460). The model is keyed by name, not the provider:
// a relay can serve system.ai.gemini-… behind an OpenAI Responses, Chat or
// Anthropic endpoint.
func geminiTypeLists(body []byte) []byte {
	if !strings.Contains(strings.ToLower(topGet(body, "model").String()), "gemini") ||
		!bytes.Contains(body, []byte(`"type"`)) {
		return body
	}
	tools := topGet(body, "tools")
	if !tools.IsArray() || tools.Index <= 0 {
		return body
	}
	var edits []typeListEdit
	for _, tool := range tools.Array() {
		for _, at := range []string{"function.parameters", "parameters", "input_schema"} {
			if root := tool.Get(at); root.IsObject() {
				collectTypeLists(body, root, &edits)
			}
		}
	}
	if len(edits) == 0 {
		return body
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var out bytes.Buffer
	last := 0
	for _, e := range edits {
		if e.start < last {
			continue
		}
		out.Write(body[last:e.start])
		out.WriteString(e.text)
		last = e.end
	}
	out.Write(body[last:])
	return out.Bytes()
}

type typeListEdit struct {
	start, end int
	text       string
}

// collectTypeLists adds where each type list under node starts and ends in
// body, and the single type it is written as instead.
func collectTypeLists(body []byte, node gjson.Result, edits *[]typeListEdit) {
	switch {
	case node.IsArray():
		node.ForEach(func(_, v gjson.Result) bool {
			collectTypeLists(body, v, edits)
			return true
		})
	case node.IsObject():
		if v := node.Get("type"); v.IsArray() {
			if start := keyBefore(body, v.Index, `"type"`); start >= 0 {
				if text, ok := geminiTypeText(v); ok {
					*edits = append(*edits, typeListEdit{start, v.Index + len(v.Raw), text})
				}
			}
		}
		node.ForEach(func(key, v gjson.Result) bool {
			switch key.String() {
			case "properties", "$defs", "definitions", "dependentSchemas", "patternProperties":
				v.ForEach(func(_, s gjson.Result) bool {
					collectTypeLists(body, s, edits)
					return true
				})
			case "items", "additionalProperties", "contains", "propertyNames", "not", "if", "then", "else", "allOf", "anyOf", "oneOf", "prefixItems", "unevaluatedProperties", "unevaluatedItems", "contentSchema":
				collectTypeLists(body, v, edits)
			}
			return true
		})
	}
}

// geminiTypeText is the one non-null type a list holds, with nullable true
// when null was one of them, or false when the list names no usable type.
func geminiTypeText(types gjson.Result) (string, bool) {
	nullable, one := false, ""
	for _, t := range types.Array() {
		if s := t.String(); s == "null" {
			nullable = true
		} else if one == "" {
			one = s
		}
	}
	if one == "" {
		return "", false
	}
	text := `"type":"` + one + `"`
	if nullable {
		text += `,"nullable":true`
	}
	return text, true
}
