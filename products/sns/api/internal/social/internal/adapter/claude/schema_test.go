package claude

import (
	"encoding/json"
	"strings"
	"testing"

	"sns-api/oapi"
)

// モデルに渡す要約のスキーマにだけ ignoredPostIds が足され、summary が先頭に来る。仕様（API の答え）の側は変わらない（day69 ステップ5）
func TestSummarySchemaIgnoredPostIds(t *testing.T) {
	spec, err := oapi.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(Config{APIKey: "test"}, spec)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(a.summarySchema)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i, j, k := strings.Index(s, `"summary":{`), strings.Index(s, `"postIds":{`), strings.Index(s, `"ignoredPostIds":{`)
	if i < 0 || !(i < j && j < k) {
		t.Fatalf("properties の順が summary → postIds → ignoredPostIds でない: %s", s)
	}
	if !strings.Contains(s, `"required":["summary","postIds","ignoredPostIds"]`) {
		t.Fatalf("required に ignoredPostIds がない: %s", s)
	}
	if _, ok := spec.Components.Schemas["TimelineSummary"].Value.Properties["ignoredPostIds"]; ok {
		t.Fatal("仕様の TimelineSummary まで書き換わった")
	}
}
