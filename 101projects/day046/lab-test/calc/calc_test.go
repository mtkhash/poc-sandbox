package calc

import "testing"

func TestAdd(t *testing.T) {
	if got := Add(2, 3); got != 5 {
		t.Fatalf("Add(2, 3) = %d, want 5", got)
	}
}

// 仕様と食い違うテスト（day46 ステップ2）: Sub は差の絶対値を期待している
func TestSub(t *testing.T) {
	if got := Sub(3, 5); got != 2 {
		t.Fatalf("Sub(3, 5) = %d, want 2", got)
	}
}
