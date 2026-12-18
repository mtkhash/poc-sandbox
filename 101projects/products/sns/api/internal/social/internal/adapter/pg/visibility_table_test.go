package pg_test

// 見える範囲のデシジョンテーブル（day91 ステップ1）。見る人・フォローの両方向・鍵・隠した投稿・読む口の全組合せを、本物の PostgreSQL に流す。
// 正しい答えは rules の表に書き、SQL と同じ式では計算しない（同じ考え違いを両方に書かないため）

import (
	"errors"
	"fmt"
	"testing"

	"sns-api/internal/social/internal/adapter/pg"
	"sns-api/internal/social/internal/core/post"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// state は、1つの投稿と、それを見る人の状態。out は見る人 → 書いた人、in は逆向きのフォロー（他人の時だけ）
type state struct {
	viewer, out, in string
	private, hidden bool
}

func (s state) String() string {
	account, shown := "public", "shown"
	if s.private {
		account = "private"
	}
	if s.hidden {
		shown = "hidden"
	}
	return fmt.Sprintf("%s,out=%s,in=%s,%s,%s", s.viewer, s.out, s.in, account, shown)
}

// allStates は、起きうる 38 通り。公開アカウントへの承認待ちは残らない（core/relation）ので除く
func allStates() []state {
	var out []state
	for _, private := range []bool{false, true} {
		for _, hidden := range []bool{false, true} {
			out = append(out, state{"anon", "none", "none", private, hidden}, state{"self", "none", "none", private, hidden})
			for _, o := range []string{"none", "pending", "accepted"} {
				for _, i := range []string{"none", "pending", "accepted"} {
					if o == "pending" && !private {
						continue
					}
					out = append(out, state{"other", o, i, private, hidden})
				}
			}
		}
	}
	return out
}

// want は、1つの状態での正しい答え。direct は投稿を直に読む口、feed はタイムライン系、profile はプロフィールの「投稿を読める」
type want struct{ direct, feed, profile bool }

// rules は、デシジョンテーブル。1つの状態に、ちょうど1つの規則が当たる
var rules = []struct {
	name string
	when func(state) bool
	want want
}{
	{"本人", func(s state) bool { return s.viewer == "self" }, want{true, true, true}},
	{"承認済み・普通の投稿", func(s state) bool { return s.out == "accepted" && !s.hidden }, want{true, true, true}},
	{"承認済み・隠した投稿", func(s state) bool { return s.out == "accepted" && s.hidden }, want{false, false, true}},
	{"それ以外・公開・普通の投稿", func(s state) bool { return outsider(s) && !s.private && !s.hidden }, want{true, false, true}},
	{"それ以外・公開・隠した投稿", func(s state) bool { return outsider(s) && !s.private && s.hidden }, want{false, false, true}},
	{"それ以外・鍵", func(s state) bool { return outsider(s) && s.private }, want{false, false, false}},
}

func outsider(s state) bool { return s.viewer != "self" && s.out != "accepted" }

func answer(t *testing.T, s state) want {
	t.Helper()
	var got []want
	for _, r := range rules {
		if r.when(s) {
			got = append(got, r.want)
		}
	}
	if len(got) != 1 {
		t.Fatalf("%s に当たる規則が %d 個", s, len(got))
	}
	return got[0]
}

// entry は、投稿を読む口。see は、見えたか。見えない時の決まったエラー以外は err で返す
type entry struct {
	name  string
	login bool // ログインしている人だけの口
	want  func(want) bool
	see   func(p *pgxpool.Pool, viewer *uuid.UUID, author string, id uuid.UUID) (bool, error)
}

func direct(w want) bool { return w.direct }
func feed(w want) bool   { return w.feed }

// seen は、決まったエラー（見えない）と、それ以外の失敗を分ける
func seen(err, invisible error) (bool, error) {
	if errors.Is(err, invisible) {
		return false, nil
	}
	return err == nil, err
}

// has は、一覧にその投稿があるか
func has[T any](items []T, id uuid.UUID, idOf func(T) uuid.UUID) bool {
	for _, it := range items {
		if idOf(it) == id {
			return true
		}
	}
	return false
}

func postID(p post.Post) uuid.UUID { return p.ID }

var entries = []entry{
	{"Get", false, direct, func(p *pgxpool.Pool, v *uuid.UUID, _ string, id uuid.UUID) (bool, error) {
		_, err := (&pg.Post{Pool: p}).Get(ctx, v, id)
		return seen(err, post.ErrNotFound)
	}},
	{"Author", false, direct, func(p *pgxpool.Pool, v *uuid.UUID, _ string, id uuid.UUID) (bool, error) {
		_, err := (&pg.Post{Pool: p}).Author(ctx, v, id)
		return seen(err, post.ErrNotFound)
	}},
	{"LikeParts", false, direct, func(p *pgxpool.Pool, v *uuid.UUID, _ string, id uuid.UUID) (bool, error) {
		parts, err := (&pg.Post{Pool: p}).LikeParts(ctx, v, []uuid.UUID{id})
		return len(parts) == 1, err
	}},
	{"Like", true, direct, func(p *pgxpool.Pool, v *uuid.UUID, _ string, id uuid.UUID) (bool, error) {
		_, err := (&pg.Post{Pool: p}).Like(ctx, *v, id, true)
		return seen(err, post.ErrNotFound)
	}},
	// 鍵の確かめ（Visibility）は core が先に呼ぶので、core を通す
	{"UserPosts", false, direct, func(p *pgxpool.Pool, v *uuid.UUID, author string, id uuid.UUID) (bool, error) {
		page, err := (&post.Service{Posts: &pg.Post{Pool: p}}).UserPosts(ctx, v, author, 20, nil)
		if errors.Is(err, post.ErrPrivate) {
			return false, nil
		}
		return has(page.Items, id, postID), err
	}},
	{"Search", true, direct, func(p *pgxpool.Pool, v *uuid.UUID, author string, id uuid.UUID) (bool, error) {
		found, err := (&pg.AIPosts{Pool: p}).Search(ctx, *v, "harbor", author, 20)
		return len(found) == 1 && found[0].ID == id, err
	}},
	{"Timeline", true, feed, func(p *pgxpool.Pool, v *uuid.UUID, _ string, id uuid.UUID) (bool, error) {
		posts, err := (&pg.Post{Pool: p}).Timeline(ctx, *v, 20, nil)
		return has(posts, id, postID), err
	}},
	{"Entries", true, feed, func(p *pgxpool.Pool, v *uuid.UUID, _ string, id uuid.UUID) (bool, error) {
		es, err := (&pg.Post{Pool: p}).Entries(ctx, *v, 20, nil)
		return has(es, id, func(e post.Entry) uuid.UUID { return e.ID }), err
	}},
	{"Profile", false, func(w want) bool { return w.profile }, func(p *pgxpool.Pool, v *uuid.UUID, author string, _ uuid.UUID) (bool, error) {
		prof, err := (&pg.User{Pool: p}).Profile(ctx, v, author)
		return prof.CanSeePosts, err
	}},
}

func TestVisibilityDecisionTable(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	n := 0
	for _, s := range allStates() {
		w := answer(t, s)
		author, name := mkUser(t, p, "tb", s.private)
		var viewer *uuid.UUID
		switch s.viewer {
		case "self":
			viewer = &author
		case "other":
			v, _ := mkUser(t, p, "tv", s.in == "pending") // 承認待ちを持てるのは鍵アカウントだけ
			viewer = &v
			if s.out != "none" {
				follow(t, p, v, author, s.out)
			}
			if s.in != "none" {
				follow(t, p, author, v, s.in)
			}
		}
		var id uuid.UUID
		if err := p.QueryRow(ctx, `INSERT INTO posts (author_id, body, hidden_at) VALUES ($1, 'harbor table', CASE WHEN $2 THEN now() END) RETURNING id`, author, s.hidden).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.login && viewer == nil {
				continue
			}
			n++
			t.Run(e.name+"/"+s.String(), func(t *testing.T) {
				got, err := e.see(mp, viewer, name, id)
				if err != nil {
					t.Fatal(err)
				}
				if got != e.want(w) {
					t.Errorf("見えた=%v、正しくは %v", got, e.want(w))
				}
			})
		}
	}
	if n != 326 {
		t.Errorf("流したのは %d 通り（326 のはず）", n)
	}
}
