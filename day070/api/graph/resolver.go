package graph

import "github.com/mtkhash/poc-sandbox/day070/api/store"

// Resolver は resolver の共通の依存を持つ。
// ステップ1の仮の resolver（届いた値を返すだけ）は、Store が nil の時に使う（validation_test.go）。
type Resolver struct {
	Store *store.Store
}
