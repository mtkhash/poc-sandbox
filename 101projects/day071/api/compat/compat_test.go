// day71 ステップ5: 新しい版の Post を、今の board.v1.Post（古いクライアント）でバイナリと JSON から読む
package compat

import (
	"fmt"
	"math"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	boardv1 "github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1"
	compatv1 "github.com/mtkhash/poc-sandbox/day071/api/gen/compat/v1"
)

const id = "019a1b2c-3d4e-7f00-8a1b-2c3d4e5f6a7b"

func show(p *boardv1.Post) string {
	return fmt.Sprintf("title=%q body=%q authorName=%q commentCount=%d unknown=%dB", p.GetTitle(), p.GetBody(), p.GetAuthorName(), p.GetCommentCount(), len(p.ProtoReflect().GetUnknown()))
}

func TestOldClientReadsNew(t *testing.T) {
	cases := []struct {
		name string
		msg  proto.Message
	}{
		{"A 名前の変更", &compatv1.PostRenamed{Id: id, Title: "題", Body: "本文", DisplayName: "mtk", CommentCount: 5}},
		{"B 番号の変更", &compatv1.PostRenumbered{Id: id, Title: "題", Body: "本文", AuthorName: "mtk", CommentCount: 5}},
		{"C 番号の使い直し", &compatv1.PostReused{Id: id, Title: "題", Summary: "要約です", AuthorName: "mtk", CommentCount: 5}},
		{"D int32→int64（小さい値）", &compatv1.PostWidened{Id: id, Title: "題", Body: "本文", AuthorName: "mtk", CommentCount: 5}},
		{"D' int32→int64（2^31 を超える値）", &compatv1.PostWidened{Id: id, Title: "題", Body: "本文", AuthorName: "mtk", CommentCount: math.MaxInt32 + 10}},
		{"E 欄を足す", &compatv1.PostAdded{Id: id, Title: "題", Body: "本文", AuthorName: "mtk", CommentCount: 5, Pinned: true}},
	}
	for _, c := range cases {
		b, _ := proto.Marshal(c.msg)
		var pb boardv1.Post
		errB := proto.Unmarshal(b, &pb)
		j, _ := protojson.Marshal(c.msg)
		var pj boardv1.Post
		// connect-go の JSON の読み手と同じ設定（DiscardUnknown: true）
		errJ := protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(j, &pj)
		var pjStrict boardv1.Post
		errS := protojson.Unmarshal(j, &pjStrict)
		fmt.Printf("%s\n  バイナリ: %s err=%v\n  JSON:     %s err=%v\n  JSON（知らない欄を弾く）: err=%v\n  送った JSON: %s\n", c.name, show(&pb), errB, show(&pj), errJ, errS, j)
	}
}
