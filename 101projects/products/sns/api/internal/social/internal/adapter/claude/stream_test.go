package claude

import (
	"strings"
	"testing"
)

// 答えの JSON を1バイトずつ流しても、渡した文字をつなぐと summary の全文になる（day67 ステップ2）
func TestSummaryStreamerByteByByte(t *testing.T) {
	answer := `{"summary":"ラーメン屋は\"濃厚\"で行列。\n替え玉は後悔 🍜 あ","postIds":["x"]}`
	want := "ラーメン屋は\"濃厚\"で行列。\n替え玉は後悔 🍜 あ"
	var got strings.Builder
	s := &summaryStreamer{onText: func(x string) { got.WriteString(x) }}
	for i := 0; i < len(answer); i++ {
		s.feed(answer[i : i+1])
	}
	if got.String() != want {
		t.Fatalf("got %q, want %q", got.String(), want)
	}
}

// 15 字に満たない答え（呼び直すもの）は、何も渡さない
func TestSummaryStreamerShortAnswer(t *testing.T) {
	n := 0
	s := &summaryStreamer{onText: func(string) { n++ }}
	s.feed(`{"summary":"x","postIds":[]}`)
	if n != 0 {
		t.Fatalf("短い答えを %d 回渡した", n)
	}
}

func TestPartialSummary(t *testing.T) {
	for raw, want := range map[string]string{
		`{"postIds":[],"summ`:           "",
		`{"summary":"あい\`:               "あい",
		`{"summary":"あい\u30`:            "あい",
		`{"summary":"a\ud83c`:           "a",
		`{"summary":"a🍜`:                "a🍜",
		`{"summary": "done", "postIds"`: "done",
	} {
		if got := partialSummary(raw); got != want {
			t.Errorf("partialSummary(%q) = %q, want %q", raw, got, want)
		}
	}
}
