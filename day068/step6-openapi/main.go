// OpenAPI の仕様から MCP の道具を自動で作る、汎用の stdio のサーバー（day68 ステップ6）。
//
//	API_TOKEN=sns_… go run . -spec ../../products/sns/api/oapi/v2.yaml -base http://127.0.0.1:8101/v2 -scopes read
//
// 操作1つ＝道具1つ。名前は operationId、説明は summary＋description、入力はパス・クエリ・ヘッダーの引数と本文（body の下）。
// 範囲（-scopes）に入らない操作は道具にしない（day37 ステップ6の「道具を出さない」守りを、仕様の security で保つ）。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	spec := flag.String("spec", "", "OpenAPI の仕様のファイルか URL")
	base := flag.String("base", "", "API の基底 URL（空なら仕様の servers[0]）")
	scopes := flag.String("scopes", "", "持っている範囲（カンマ区切り）。security が要る範囲がここに含まれない操作は出さない")
	flag.Parse()
	log.SetOutput(os.Stderr) // stdout は JSON-RPC 専用

	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	var doc *openapi3.T
	var err error
	if u, e := url.Parse(*spec); e == nil && (u.Scheme == "http" || u.Scheme == "https") {
		doc, err = loader.LoadFromURI(u)
	} else {
		doc, err = loader.LoadFromFile(*spec)
	}
	if err != nil {
		log.Fatal(err)
	}
	if *base == "" && len(doc.Servers) > 0 {
		*base = doc.Servers[0].URL
	}
	have := strings.Split(*scopes, ",")

	s := mcp.NewServer(&mcp.Implementation{Name: "auto", Version: "0.1.0"}, nil)
	api := &client{base: strings.TrimSuffix(*base, "/"), token: os.Getenv("API_TOKEN")}
	n := 0
	for _, path := range doc.Paths.InMatchingOrder() {
		item := doc.Paths.Value(path)
		for method, op := range item.Operations() {
			if !allowed(doc, op, have) {
				continue
			}
			t, params, hasBody := tool(method, path, item, op)
			s.AddTool(t, handler(api, method, path, params, hasBody, t.InputSchema.(map[string]any)))
			n++
		}
	}
	log.Printf("道具 %d 個（範囲 %q）", n, *scopes)
	if err := s.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}

// allowed は、操作の security（なければルートの）のどれか1つを、持っている範囲で満たせるか。security: [] は誰でも。
func allowed(doc *openapi3.T, op *openapi3.Operation, have []string) bool {
	reqs := doc.Security
	if op.Security != nil {
		reqs = *op.Security
	}
	if len(reqs) == 0 {
		return true
	}
	for _, req := range reqs {
		ok := true
		for _, need := range req {
			for _, sc := range need {
				if !slices.Contains(have, sc) {
					ok = false
				}
			}
		}
		if ok {
			return true
		}
	}
	return false
}

var nonWord = regexp.MustCompile(`[^A-Za-z0-9_]+`)

// tool は、操作から道具の定義を作る。本文は "body" の下に置く（パスの引数と名前がぶつからず、本文のスキーマをそのまま写せる）
func tool(method, path string, item *openapi3.PathItem, op *openapi3.Operation) (*mcp.Tool, []*openapi3.Parameter, bool) {
	name := op.OperationID
	if name == "" {
		name = strings.Trim(nonWord.ReplaceAllString(strings.ToLower(method)+"_"+path, "_"), "_")
	}
	desc := strings.TrimSpace(op.Summary + "\n\n" + op.Description)

	props := map[string]any{}
	var required []string
	var params []*openapi3.Parameter
	for _, list := range []openapi3.Parameters{item.Parameters, op.Parameters} { // パス共通の引数と、操作の引数
		for _, pr := range list {
			p := pr.Value
			if p.In == "cookie" {
				continue
			}
			sch := expand(p.Schema)
			if p.Description != "" {
				sch["description"] = p.Description
			}
			props[p.Name] = sch
			if p.Required {
				required = append(required, p.Name)
			}
			params = append(params, p)
		}
	}
	hasBody := false
	if rb := op.RequestBody; rb != nil && rb.Value != nil {
		if mt := rb.Value.Content.Get("application/json"); mt != nil {
			props["body"] = expand(mt.Schema)
			hasBody = true
			if rb.Value.Required {
				required = append(required, "body")
			}
		}
	}
	sort.Strings(required)
	in := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		in["required"] = required
	}
	t := &mcp.Tool{Name: name, Title: op.Summary, Description: desc, InputSchema: in}
	if method == http.MethodGet {
		t.Annotations = &mcp.ToolAnnotations{ReadOnlyHint: true}
	}
	return t, params, hasBody
}

// expand は $ref を中身で置き換えた JSON Schema（map）にする。循環は $ref のまま残す
func expand(sr *openapi3.SchemaRef) map[string]any {
	return expandSeen(sr, map[*openapi3.Schema]bool{})
}

func expandSeen(sr *openapi3.SchemaRef, seen map[*openapi3.Schema]bool) map[string]any {
	if sr == nil || sr.Value == nil {
		return map[string]any{}
	}
	if seen[sr.Value] {
		return map[string]any{"description": "（循環: " + sr.Ref + "）"}
	}
	seen[sr.Value] = true
	defer delete(seen, sr.Value)
	raw, _ := json.Marshal(sr.Value) // 1段目は中身。子の $ref は下で差し替える
	var m map[string]any
	json.Unmarshal(raw, &m)
	v := sr.Value
	if len(v.Properties) > 0 {
		ps := map[string]any{}
		for k, c := range v.Properties {
			ps[k] = expandSeen(c, seen)
		}
		m["properties"] = ps
	}
	if v.Items != nil {
		m["items"] = expandSeen(v.Items, seen)
	}
	for key, list := range map[string]openapi3.SchemaRefs{"allOf": v.AllOf, "oneOf": v.OneOf, "anyOf": v.AnyOf} {
		if len(list) > 0 {
			out := make([]any, len(list))
			for i, c := range list {
				out[i] = expandSeen(c, seen)
			}
			m[key] = out
		}
	}
	if v.AdditionalProperties.Schema != nil {
		m["additionalProperties"] = expandSeen(v.AdditionalProperties.Schema, seen)
	}
	delete(m, "example") // OpenAPI の書き方。JSON Schema では examples
	return m
}

type client struct {
	base, token string
}

// handler は、引数を確かめて API を呼ぶ。2xx は本文をそのまま、4xx・5xx は状態と本文（Problem Details）を isError で
func handler(api *client, method, path string, params []*openapi3.Parameter, hasBody bool, schema map[string]any) mcp.ToolHandler {
	var resolved *jsonschema.Resolved
	raw, _ := json.Marshal(schema)
	var js jsonschema.Schema
	if err := json.Unmarshal(raw, &js); err == nil {
		resolved, _ = js.Resolve(nil)
	}
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := map[string]any{}
		if len(req.Params.Arguments) > 0 {
			if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
				return errResult("引数が JSON のオブジェクトではありません: " + err.Error()), nil
			}
		}
		if resolved != nil {
			if err := resolved.Validate(args); err != nil {
				return errResult("引数が入力のスキーマに合いません: " + err.Error()), nil
			}
		}
		p, q, h := path, url.Values{}, http.Header{}
		for _, pr := range params {
			v, ok := args[pr.Name]
			if !ok {
				continue
			}
			s := fmt.Sprint(v)
			switch pr.In {
			case "path":
				p = strings.ReplaceAll(p, "{"+pr.Name+"}", url.PathEscape(s))
			case "query":
				q.Set(pr.Name, s)
			case "header":
				h.Set(pr.Name, s)
			}
		}
		var body io.Reader
		if b, ok := args["body"]; ok && hasBody {
			j, _ := json.Marshal(b)
			body = bytes.NewReader(j)
			h.Set("Content-Type", "application/json")
		}
		u := api.base + p
		if len(q) > 0 {
			u += "?" + q.Encode()
		}
		r, err := http.NewRequestWithContext(ctx, method, u, body)
		if err != nil {
			return nil, err
		}
		r.Header = h
		if api.token != "" {
			r.Header.Set("Authorization", "Bearer "+api.token)
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		if res.StatusCode >= 400 {
			msg := res.Status + "\n" + string(out)
			if ra := res.Header.Get("Retry-After"); ra != "" {
				msg += "\nRetry-After: " + ra
			}
			return errResult(msg), nil
		}
		if len(out) == 0 {
			out = []byte(res.Status)
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(out)}}}, nil
	}
}

func errResult(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}
