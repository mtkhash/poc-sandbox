package graph

// 件数を掛ける複雑さの点数（day70 ステップ5）。
// gqlgen の既定は「欄1つにつき1点、子の点数を足すだけ」で、first: 100 も first: 1 も同じ点になる。
// リストの欄は「子の点数 × 取る件数」にする（first の既定はスキーマの 20）。
func countListSize(first *int32) int {
	if first == nil {
		return 20
	}
	return int(*first)
}

// UseListSizeComplexity は Config に、リストの欄の点数の関数を入れる
func UseListSizeComplexity(c *Config) {
	c.Complexity.Query.Posts = func(child int, first *int32, _ *string) int { return 1 + child*countListSize(first) }
	c.Complexity.Post.Comments = func(child int, first *int32, _ *string) int { return 1 + child*countListSize(first) }
}
