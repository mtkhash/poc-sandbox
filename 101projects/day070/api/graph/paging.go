package graph

import (
	"fmt"

	"github.com/google/uuid"
	"github.com/mtkhash/poc-sandbox/day070/api/graph/model"
)

const maxFirst = 100 // day14 の limit の上限。GraphQL のスキーマには書けないので、コードに書く

// pageArgs は first（既定 20 はスキーマの既定値で入る）と after（カーソル = UUID）を確かめる
func pageArgs(first *int32, after *string) (int, *uuid.UUID, error) {
	n := 20
	if first != nil {
		n = int(*first)
	}
	if n < 1 || n > maxFirst {
		return 0, nil, fmt.Errorf("first は 1〜%d", maxFirst)
	}
	if after == nil {
		return n, nil, nil
	}
	id, err := uuid.Parse(*after)
	if err != nil {
		return 0, nil, fmt.Errorf("after が正しいカーソルではありません")
	}
	return n, &id, nil
}

func postConnection(ps []*model.Post, more bool) *model.PostConnection {
	c := &model.PostConnection{Edges: make([]*model.PostEdge, len(ps)), PageInfo: &model.PageInfo{HasNextPage: more}}
	for i, p := range ps {
		cur := p.ID.String()
		c.Edges[i] = &model.PostEdge{Cursor: cur, Node: p}
		c.PageInfo.EndCursor = &cur
	}
	return c
}

func commentConnection(cs []*model.Comment, more bool) *model.CommentConnection {
	c := &model.CommentConnection{Edges: make([]*model.CommentEdge, len(cs)), PageInfo: &model.PageInfo{HasNextPage: more}}
	for i, cm := range cs {
		cur := cm.ID.String()
		c.Edges[i] = &model.CommentEdge{Cursor: cur, Node: cm}
		c.PageInfo.EndCursor = &cur
	}
	return c
}
