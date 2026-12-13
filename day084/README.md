# day84 はてなブログと WordPress の運用

リポジトリの Markdown を、はてなブログ（AtomPub）と手元の WordPress（REST API）に下書きとして送り、WordPress を自分で動かす時の運用（更新・総当たり・バックアップ・キャッシュ）を day6・day17 と比べる。

ステップ: 1=はてなブログに AtomPub、2=WordPress に REST、3=更新、4=総当たり、5=バックアップと復元、6=キャッシュ、7=まとめ

```sh
# はてな ID・ブログ ID・API キー（設定 → 詳細設定 → AtomPub）は、リポジトリの外のファイルに置く
set -a; . ~/.config/day84/hatena.env; set +a   # HATENA_ID・HATENA_BLOG_ID・HATENA_API_KEY
node tools/hatena.mjs post posts/hello-atompub.md   # 素直に POST
node tools/hatena.mjs sync posts/sync-test.md       # 前付けの hatena_id があれば PUT、なければ POST して書き戻す
node tools/hatena.mjs list
```

## ステップ1: はてなブログに AtomPub

[tools/hatena.mjs](tools/hatena.mjs) で、前付け（題・カテゴリ）付きの Markdown を `<content type="text/x-markdown">`・`<app:draft>yes</app:draft>` の Atom の entry にして、`https://blog.hatena.ne.jp/{ID}/{ブログID}/atom/entry` へ Basic 認証（ID と API キー）で送った。ブログの編集モードは Markdown。

| 送り方 | 応答 | 下書きの件数 |
|---|---|---|
| 同じファイルを `post` で 2 回 | 201・201（ID が別） | 2 件（題も本文も同じ） |
| `sync` を 3 回（2・3 回目は本文を直して） | POST 201 → PUT 200 → PUT 200 | 1 件 |

- 記事の ID は、はてなが POST の応答の `Location` で振る。はてなは題や本文が同じでも別の記事として作る。POST は冪等でなく、手元が ID を覚えない限り、2 回目の送信を同じ記事だと判断できない
- 公開時の URL は作った日時で決まり、同じ秒に作った 2 件目は `…/141545_1` と後ろに番号が付いた
- `sync` は、最初の POST で返った ID を前付けの `hatena_id` に書き戻し、次から `PUT /atom/entry/{ID}` で直す。day81 の Idempotency-Key と違い、送る前に ID を作れない（サーバーが振る）ので、POST が届いて応答が失われると、送り直しで 2 件になりうる
- 保存されるのは Markdown のまま（`<content type="text/x-markdown">`）。はてなが変換した HTML が `<hatena:formatted-content>` で返り、コードブロックは `lang-go` と色付け、`` `<b>` `` と `&` は文字として表示された。Atom の XML に入れる時に `&`・`<`・`>` をエスケープするのは送る側の仕事
- 1 回の POST・PUT は 250〜370 ms
