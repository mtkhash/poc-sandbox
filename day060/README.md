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
# ステップ2（db/migrations/017_erasure.sql を流してから）
TAG=e node setup1.mjs > out2/setupe.json && TAG=e bash step2.sh          # A: 失敗なし
LAB_ERASE_FAIL=storage docker compose … up -d api api2                     # B の api（ステップ1と同じ起動に足す）
TAG=d node setup1.mjs > out2/setupd.json && TAG=d bash step2.sh fail     # B: 1回目はストレージの所で失敗
node ui2.mjs                                                               # 画面から退会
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

## ステップ2: モジュールをまたぐ退会

退会を「すぐ閉じる」と「後で消す」の2段に分けた。

```
DELETE /me {password} ─▶ account（1つのトランザクション）: deleted_at・世代 +1・リフレッシュと API キーの revoke・erasures に pending ─▶ 202
消す係（起動の時・ERASE_EVERY=10s ごと・受け付けの直後）: erasures を FOR UPDATE SKIP LOCKED で1件
 ├ social: 相手の名前を集める → post_media → posts → likes・follows → 画像（ストレージ → uploads の行）→ 他人宛ての知らせ（data->>'by'）→ 作り置きの札
 └ account: 同じトランザクションで users を DELETE（残りは CASCADE）・done。失敗したらロールバックして attempts+1・last_error
```

- 表: [017_erasure.sql](https://github.com/mtkhash/poc-sandbox/blob/day60/products/sns/db/migrations/017_erasure.sql)。`erasures` は users への外部キーを持たない（消した後も、済んだ記録として残す）。`sns_account` に users の DELETE、`sns_social` に notifications の DELETE を渡した
- 受け付け: [pg/erasure.go](https://github.com/mtkhash/poc-sandbox/blob/day60/products/sns/api/internal/account/internal/adapter/pg/erasure.go)・[core/erasure](https://github.com/mtkhash/poc-sandbox/blob/day60/products/sns/api/internal/account/internal/core/erasure/)。ログイン・世代・Google・パスキー・リセット・メールの確認の SQL に `deleted_at IS NULL` を足した
- social の消し方: [core/erase](https://github.com/mtkhash/poc-sandbox/blob/day60/products/sns/api/internal/social/internal/core/erase/)・[pg/erase.go](https://github.com/mtkhash/poc-sandbox/blob/day60/products/sns/api/internal/social/internal/adapter/pg/erase.go)。account と social は互いを import せず、`wire.go` が `soc.Erase` を account に渡す
- 失敗を入れる口 `LAB_ERASE_FAIL=storage`: 1回目（attempts=0）だけ、ストレージを消す前に失敗させる

| 入口 | 202 の直後 | 消し終えた後 |
|---|---|---|
| `DELETE /me` | 202（0.06〜0.08 秒） | ― |
| JWT・API キー・名前とパスワードのログイン・リフレッシュ | 401 | 401 |
| 画像の署名付きの URL | A は 404（もう消えていた）、B は 200 | 404 |
| 画面（curl の Cookie） | 200・見出しに名前 | ログインの画面 |
| 画面のフォームから退会 | `/login?withdrawn=1` へ 113ms、セッションも消える | ― |
| 同じ名前で登録 | ― | 201 |

| 置き場所 | 消す前 | A の後 | B の1回目の後 | B の2回目の後 |
|---|---|---|---|---|
| users | 1 | 0 | 1 | 0 |
| refresh_tokens・api_keys | 2・1 | 0・0 | 2・1（revoke 済み） | 0・0 |
| follows・posts・likes・moderations | 2・2・1・2 | 0 | 0 | 0 |
| uploads・自分宛ての知らせ | 1・1 | 0・0 | 1・1 | 0・0 |
| 他人宛ての知らせの名前 | 1 | 0 | 1 | 0 |
| RustFS | 3 | 0 | 3 | 0 |
| Redis | 3 | 3 | 3 | 3 |
| edge のログ・Tempo | 1・1 | 1・1 | 1・1 | 1・1 |

| 回 | erasures | 係の1回 |
|---|---|---|
| A | done・attempts 1 | 92ms |
| B の1回目 | pending・attempts 1・last_error「実験: ストレージを消す所で失敗させました」 | 7ms |
| B の2回目 | done・attempts 2（受け付けから 5.7 秒。もう1台の api2 が自分の 10 秒ごとの回で拾った） | 81ms |

- **202 の直後に、入口は全部閉じた**: 行が残っていても、世代と revoke と `deleted_at` で断る。消す作業は、閉じた後でいつ終わってもよい
- **失敗してからやり直しても、1回で済んだ時と同じになった**: A の後と B の2回目の後は、名前と id を置き換えると同じ。画像は uploads の行から辿り、ストレージ → 行の順に消すので、ストレージで失敗しても行が残り、次の回に物を見失わない（`sns-media/<id>/` を一覧にする形をやめた）。social の DB の削除は1回目で済んでいて、2回目は「もう無い」で通った
- **係の1回は 81〜92ms**（予想は 50ms 以内）。ストレージの削除と、作り置きの札を進める BFF への知らせの往復が入る
- **Redis の作り置きの札（`sns:tag:user:…`・`sns:tag:posts:…`）は消さない**: 札は「この時刻より前の作り置きは使えない」の印で、TTL がない。消すと古い作り置きが使える扱いに戻るので、時刻を進めた（中身は退会の時刻になった）。名前は札のキーに残る。`rl:login:name:…` は 642 秒の TTL で消える
- **curl の Cookie では、1回目の画面に名前が出る**: ステップ1と同じ。画面のフォームから退会すれば、BFF がセッションを消すので出ない
