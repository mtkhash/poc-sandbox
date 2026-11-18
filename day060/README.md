# day60: SNS: 退会とセッションの終わり

## ステータス

進行中

SNS（[products/sns/](https://github.com/mtkhash/poc-sandbox/tree/day60/products/sns/)）に退会を足す。暗号シュレッディング・派生データ・モジュールをまたぐ削除（SNS の改善案「退会とデータの削除」）と、nonce を使用済みにする・Back-Channel Logout・2段目を有効にしたらほかのセッションを止める（SNS の改善案「認証・認可」）。

## 進め方

1=今のまま1人を消して残りを数える、2=モジュールをまたぐ退会、3=暗号シュレッディング、4=派生データの棚卸し、5=nonce の使用済み・Back-Channel Logout、6=2段目を有効にしたらほかのセッションを止める、7=まとめ。

```sh
cd day060/lab && ln -sfn ../../day057/lab/node_modules node_modules   # Playwright は day57 のもの
cd ../../products/sns
ANTHROPIC_API_KEY= GO_API_URL=http://lb:8080 RATE_REDIS_URL=redis://redis:6379 NOTICE_REDIS_URL=redis://redis:6379 \
  CACHE_REDIS_URL=redis://redis:6379 OTEL_EXPORTER_OTLP_ENDPOINT=http://lgtm:4318 API_TRACES_SAMPLER=parentbased_always_on \
  docker compose --profile web --profile lb --profile trace up -d --build --wait
cd ../../day060/lab
TAG=b node setup1.mjs > out1/setupb.json          # quit60b と friend60b。投稿・画像・フォロー・いいね・API キー・画面のログイン
bash count.sh quit60b <id> out1/backup.sql        # 置き場所ごとの痕跡（UPLOAD_ID で画像の id を渡す）
TAG=b bash step1.sh                               # ロールで消す → superuser で消す → 入口を試す
```

## ステップ1: 今のまま1人を消して、残りを数える

[setup1.mjs](lab/setup1.mjs) で quit60b に痕跡を残し、`pg_dump` を取ってから消した。数えたのは [count.sh](lab/count.sh)、消したのは [step1.sh](lab/step1.sh)。

| 置き場所 | 消す前 | 消した後 |
|---|---|---|
| sns の表（users・refresh_tokens・api_keys・follows・posts・likes・moderations・uploads・自分宛ての notifications） | 13 行 | 0 |
| 他人宛ての `notifications.data`（`{"by": "quit60b", …}`） | 1 | 1 |
| BFF の `bff_sessions` | 1 | 0（画面を開いた時に BFF が消した） |
| Redis（`rl:login:name:…`・`sns:tag:user:…`・`sns:tag:posts:…`） | 3 | 3 |
| RustFS（`sns-media/<利用者の id>/<画像の id>/` の display・thumb） | 3 | 3 |
| Tempo（`url.path` が `/users/quit60b/follow`） | 1 | 1 |
| Loki（Go のログ） | 0 | 0 |
| edge のアクセスログ（標準出力） | 1 | 1 |
| `pg_dump` の行 | 12 | 12 |

| 入口 | 消す前 | 消した後 |
|---|---|---|
| JWT（`GET /me`） | 200 | 401 |
| API キー（`GET /v2/me`） | 200 | 401 |
| リフレッシュトークン | ― | 401 |
| 画面（BFF の Cookie） | 200 | 1回目は 200 で見出しに名前、2回目はログインの画面 |
| 画像の署名付きの URL | 200 | 200（期限 2 時間まで） |

- **1行の `DELETE FROM users` は、この DB では外部キーで止まった**: `post_media_upload_id_fkey` の違反。users を消すと、CASCADE の引き金が OID の順に動く。この DB では uploads の引き金（17261）が posts（17632）より先で、画像の行を消した時点では、まだ投稿の側の `post_media` が残っていた。`post_media → uploads` は CASCADE でない（既定の NO ACTION）ので、そこで止まる。uploads の外部キーを作り直して順を入れ替えると、同じ DELETE が通った（ROLLBACK で確かめた）。posts の外部キーは day59 の expand/contract で作り直されたので、番号が新しい。同じマイグレーションでも、表の作り直しの経緯で通るかが変わる。投稿を先に消すと、1回で通った（7.4ms）
- **モジュールのロールでは消せない**: `sns_account`・`sns_social` とも `permission denied for table users`
- **入口は、行が消えればすぐ閉じる**: JWT は世代を引く所（`checkNotRevoked`）で `ErrUserGone`、API キー・リフレッシュトークンは行ごと消えた。BFF のセッションは別の DB にあって CASCADE が届かないが、次に画面を開いた時、Go の 401 を受けて BFF が自分の行を消した。その1回の画面は、BFF のセッションにある名前で見出しを描いた
- **DB の外は全部残る**: Redis・RustFS・Tempo・edge のログ・バックアップ。Go のログ（Loki）は利用者の名前や id を書かないので 0 だった。Tempo のスパンは id でなく、URL の名前で残る。他人宛ての知らせの JSON は外部キーで辿れないので、CASCADE では消えない
