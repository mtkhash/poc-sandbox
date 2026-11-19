# day60: SNS: 退会とセッションの終わり

## ステータス

完了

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
LAB_ERASE_FAIL=storage docker compose … up -d api api2                     # B の api（この口はまとめで外した。ステップ2のコミット c726c43 にある）
TAG=d node setup1.mjs > out2/setupd.json && TAG=d bash step2.sh fail     # B: 1回目はストレージの所で失敗
node ui2.mjs                                                               # 画面から退会
# ステップ3（db/migrations/018・019 を流してから）
bash step3a.sh h      # A: quit60h を作る → dump → 退会 → sns を dump から戻す → 消し直されるまで
bash step3b.sh g      # B: quit60g を作る → dump → 退会 → dump を sns_restore に戻して audit
bash step3perf.sh     # B の速さ（平文 → backfill → 覚えなし → 覚え 30s）。暗号の列への移し替えは go run ./cmd/datakey backfill|plain|audit
# ステップ5（db/migrations/020_used_once.sql を流してから）。偽の IdP を 8199 で起こし、Go を向ける
node step5-idp.mjs &
OIDC_ISSUER=http://host.docker.internal:8199 GOOGLE_CLIENT_ID=lab-client.day60 docker compose … up -d api api2   # ステップ1の起動に足す
node step5-replay.mjs after; node step5-logout.mjs a
TAG=d LABEL=after bash step6.sh   # ステップ6: もう1つの端末の組を持ったまま2段目を有効にする（TAG は毎回替える）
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
- 失敗を入れる口 `LAB_ERASE_FAIL=storage`: 1回目（attempts=0）だけ、ストレージを消す前に失敗させる（まとめで外し、単体テストの偽のストレージに置き換えた）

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

## ステップ3: バックアップに残る分（戻したら消し直す・暗号シュレッディング）

日本の個人情報保護法や GDPR（17 条）でも、バックアップをすぐ書き換えることまでは求められない。使わない状態に置き、決めた保持期間で消えればよい。条件は、戻した時に退会者を生き返らせないこと。そこで、戻した後に消し直す形（A）と、鍵を消して読めなくする形（B）を比べた。

- A: 退会者の id を、別の DB `ledger` の `erased_users`（名前は持たない）に、消す係が sns を確定する前に書く。`erasures.name` は消し終えたら NULL にする。消す係は毎回、台帳にいて users にもいる人を積み直す（`Requeue`。入口も閉じ直す）。[018_ledger.sql](https://github.com/mtkhash/poc-sandbox/blob/day60/products/sns/db/migrations/018_ledger.sql)
- B: 1人ごとの DEK（32 バイト）を、別の DB `keys` の `user_keys` に、`DATA_KEK` で包んで置く。投稿の本文・表示名・自己紹介を AES-256-GCM で暗号の列（`body_enc` など。expand で足した）に書く。AAD は「id＋列の名前」。読む時は、書いた人の鍵をまとめて1回引き、`DATA_KEY_CACHE`（既定 30s）だけ覚える。鍵がなければ「（退会した利用者）」「（読めない投稿）」に置き換える（行を出さない形にすると、件数とページの区切りが SQL で決まらない）。退会の時は、social を消した後に鍵を消す。[019_data_keys.sql](https://github.com/mtkhash/poc-sandbox/blob/day60/products/sns/db/migrations/019_data_keys.sql)・[shared/datakey](https://github.com/mtkhash/poc-sandbox/blob/day60/products/sns/api/internal/shared/datakey/)（shared は外のライブラリを import できないので、DB の口は `internal/adapter/keystore`）

| A: 戻したら消し直す | 1回目 | 直した後 |
|---|---|---|
| sns を dump から戻す | 2.2 秒 | 2.2 秒 |
| 戻した直後（1.4 秒）のログイン | **200** | **200** |
| 戻してから消し直し終わるまで | 10.2 秒 | 7.4 秒 |
| 消し直しの係の1回 | 1,012ms（デッドロック） | 49〜110ms |
| erasures の attempts | 1 | 2（2台がそれぞれ積み直した） |
| 消し直した後のログイン・sns の表・RustFS | 401・0・0 | 401・0・0 |
| 失われた書き込み（dump の後の友だちの投稿） | 3 | 3 |

| B: dump を戻して今の鍵で開ける | 平文 | 開けた | 開けない |
|---|---|---|---|
| 退会者の本文・表示名 | 0 | 0 | 2・1 |
| ほかの人の本文・自己紹介・表示名 | 35,490・21・2,502 | 3・0・3 | 0 |

| B の速さ（GET /timeline 500 回/秒・17 秒、2回） | p50 | p95 | p99 | keys の DB への問い合わせ |
|---|---|---|---|---|
| 平文 | 4.93・5.13 | 10.1・73.6 | 19.1・272 | 0 |
| 暗号・覚えなし | 5.18・5.23 | 10.5・86.1 | 24.3・373 | 約 9,400〜9,900（1要求に約 1.1 回） |
| 暗号・覚え 30s | 5.10・5.15 | 8.5・12.9 | 16.9・31.7 | 約 120 |

（ms。トレースを記録しない。1,000 回/秒・トレースを全部記録では3つとも頭打ちで比べられなかった。2回目の平文・覚えなしの裾の長さの原因は分からなかった）

- **A は、戻した直後の数秒は退会者が生き返る**: 消し直すまでの間、ログインが 200 だった。戻す手順の中で、Go を起こす前に台帳で消し直すまでを1つにしないと、この隙間が残る。もう1つの弱みは、台帳を作る前に退会した人（ステップ2の quit60c〜e）は消し直されないこと
- **2つの処理がロックを逆の順で取り、デッドロックした**: 積み直しは users → erasures、係は erasures → users の順でロックを取っていた。PostgreSQL が `deadlock_timeout` の 1 秒待ってから、片方を止めた。順を erasures → users にそろえると直った。2台が同じ人を積み直して2回消したが、2回目は「もう無い」で通るだけ
- **B は、戻した直後から退会者の本文と表示名が読めない**: ほかの人は全部読めた。それでも dump には、名前（users の行と、他人宛ての知らせの JSON）・id・メール・パスワードのハッシュ・フォローといいねの組が平文で残る。消えるのは「何を書いたか」だけ
- **暗号の重さは、p50 で 0.1〜0.3ms（2〜5%）**（予想は1割）。AES-GCM の計算より、keys の DB を引く往復のほうが重い。覚えなしの p99 は平文の 1.3 倍、30 秒覚えると平文と同じか速い。複数台では、消した鍵の覚えが最大 30 秒残る
- **B で失う物**: 本文の CHECK（文字数・空白だけの禁止）は平文の列にしかなく、暗号の列はアプリの検証だけが守る。AI の検索（`ILIKE`）は暗号の本文に当たらない。既存の行は `cmd/datakey backfill` で移した（2,000 人・35,229 件で 17〜19 秒）

## ステップ4: 派生データの棚卸し

DB から作られたコピーを全部並べ、期限で消える所と、消す係が消す所に分けた。期限のなかった所には期限を付けた。

| 置き場所 | 入る物 | 前 | 後 | 分け方 |
|---|---|---|---|---|
| sns の表・画像・他人宛ての知らせ | 全部 | ― | ― | 消す係（ステップ2） |
| replica | sns と同じ | ― | ― | 消す係の削除が WAL で写る |
| AI の判定（`moderations`） | 判定の理由 | ― | ― | 投稿と一緒に CASCADE |
| `rl:login:*`（Redis） | キーに名前・IP | 満杯に戻るまで＋60 秒（既定 260・660 秒） | 同じ | 期限 |
| `sns:tag:*`（Redis） | キーに名前 | **期限なし** | 2 時間（`CACHE_TAG_TTL_S`） | 期限 |
| `sns:cache:*`（Next.js の作り置き） | プロフィール・投稿 | `expire` の 3,600 秒 | 同じ | 期限（消す係は札で使えなくする） |
| BFF の `bff_sessions` | 名前・暗号化したトークン | **期限切れも残る**（189 行中 38 行） | ログインのたびに 100 行まで消す | 期限 |
| Tempo | URL の名前 | 336 時間（イメージの既定） | 同じ | 期限 |
| Loki | Go のログ（名前・id は書かない） | **期限なし**（`retention_enabled: false`） | 336 時間、消す API も開く | 期限 |
| Docker のログ（edge・lb のアクセスログ） | URL の名前 | **回さない** | 10MB × 3 本 | 期限（大きさ） |
| Mailpit | 宛先・名前・リンク | 500 通まで、**期限なし** | 7 日（`MAILPIT_MAX_AGE`） | 期限 |
| バックアップ | 全部 | ― | ― | 保持期間＋台帳（ステップ3） |
| Claude API（投稿の判定・要約） | 投稿の本文 | 提供元の保持の決まり | 同じ | 手が届かない |
| MCP の使い手・送ったメール・ブラウザ | 返した物 | ― | ― | 手が届かない |

- **期限のなかった所が4つあった**: 作り置きの札・BFF のセッション・Loki・Docker のログ（予想は札と Docker のログの2つ）。Mailpit は 500 通の上限で古い順に消えるが、期限はなかった
- **作り置きの札は、作り置きの期限より長ければ消えてよい**: 札が要るのは、札の時刻より前に作った作り置きが残っている間だけ。作り置きは長くても 3,600 秒で消えるので、2 時間にした。`expire` が札の期限より長い作り置きは、`set` で警告を出す。退会した人の札は TTL 7,189 秒になった
- **BFF の期限切れのセッションは、ログインのたびに消す**: 1回のログインで、期限切れの行が 38 → 0 になった
- **Loki は Tempo と同じ 14 日にした**: lgtm のイメージは、Loki の保持期間を切っていた。`LOKI_EXTRA_ARGS` で `-compactor.retention-enabled=true -store.retention=336h` を渡すと `retention_period: 2w` になり、消す API（`/loki/api/v1/delete`）が 404 から 200 になった
- **Docker のログは、期間でなく大きさで決まる**: 何日で消えるかは、流れる量で変わる。本番は、ログの置き場所の保持期間で決める
- **手が届かない所は、送る前に減らす**: Claude API に送った本文は、提供元の保持の決まりに従う。MCP の使い手に返した物、送ったメールも取り戻せない

## ステップ5: nonce の使用済みと Back-Channel Logout

Google は Back-Channel Logout を出さないので、Node の標準ライブラリだけで偽の IdP（[step5-idp.mjs](lab/step5-idp.mjs)）を書いた。ディスカバリー・JWKS（RS256）・ID トークン・logout token を出す。Go の `OIDC_ISSUER` をそこに向けた（Go は https を求めず、issuer が一致すればよかった）。

- 使用済みの表: [020_used_once.sql](https://github.com/mtkhash/poc-sandbox/blob/day60/products/sns/db/migrations/020_used_once.sql) の `used_once(kind, value_hash, expires_at)`。kind は `nonce`・`logout_jti`、値は SHA-256 だけを置く。`INSERT … ON CONFLICT DO NOTHING` で1行入った時だけ通す。期限を過ぎた行は、消す係が 10 秒ごとに消す
- nonce をもぐ時点: Login は利用者が見つかった後、Register はひも付けと同じトランザクション、Link は確かめの直後。初めての人は、BFF が Login の 404 の後に**同じ組**で Register を呼ぶので、確かめた直後にもぐと Google で登録できなくなる
- 受け口 `POST /backchannel-logout`（[identity.go](https://github.com/mtkhash/poc-sandbox/blob/day60/products/sns/api/internal/account/internal/core/identity/identity.go) の `BackchannelLogout`）: 確かめるのは、署名・iss・aud・iat が 10 分以内・exp（あれば）・jti・`events` の `http://schemas.openid.net/event/backchannel-logout`・nonce がないこと・sub か sid。通れば、世代 +1 とリフレッシュトークンの revoke を1トランザクションで行う。API キーは止めない（IdP のログアウトは、その人のブラウザのログインの話で、自分で発行したスクリプトのキーとは別）。sid だけ・知らない sub は、200 で何もしない（IdP の sid を覚えていないので、どのログインか引けない）。応答はいつも `Cache-Control: no-store`

| 同じ ID トークン＋nonce の組 | 直す前 | 直した後 |
|---|---|---|
| 新しい組でログイン 1回目・2回目 | 200・200 | 200・401 |
| 登録で使った組でログイン | 200 | 401 |
| 10 組をそれぞれ2回同時に（20 要求） | 200 が 20 | 200 が 10・401 が 10 |
| リフレッシュの family の数 | 24 | 12 |

| logout token | 応答 | その後の JWT・世代 |
|---|---|---|
| 正しくない9種（nonce 入り・events なし・別の event・期限切れ・別の aud・別の鍵・jti なし・exp なしで iat が 1 時間前・本物の ID トークン） | 400 | 200・0 のまま |
| sid だけ・知らない sub | 200 | 200・0 のまま |
| 正しい | 200（3.8〜4.5ms、サーバーの処理 2.4〜2.7ms） | JWT 401・リフレッシュ 401・API キー 200・世代 1 |
| 同じ token の2回目 | 200（1.9〜2.0ms） | 世代 1 のまま |

- **1回使った組は、登録で使った分も含めて二度と通らない**: 予想は「同じ組の2回目が 401」だった。登録に使った組でのログインも 401 になった。同時に送っても、行の一意の制約で片方だけが通った
- **IdP のログアウトから SNS のセッションが止まるまで、数 ms**: 今までは、ID トークンを最初に1回確かめるだけで、7 日続いていた。止めた後に Google でもう一度ログインすると、新しいセッションは通る
- **本物の ID トークンを logout token として送っても止まらない**: nonce が入っていて `events` がないので、400 になった。仕様が nonce を禁じているのは、この取り違えを防ぐため
- **画面（BFF の Cookie）は測っていない**: 偽の IdP には認可の画面がなく、BFF の Google との往復を通せない。代わりにリフレッシュの 401 で確かめた

## ステップ6: 2段目を有効にしたら、ほかのセッションを止める

それまでは、2段目（TOTP）を有効にしても、前に取ったリフレッシュトークン（7 日）と JWT が生きたままだった。先にパスワードでログインした人を締め出せない。

- 有効にする所（`POST /me/totp/confirm`、[pg/mfa.go](https://github.com/mtkhash/poc-sandbox/blob/day60/products/sns/api/internal/account/internal/adapter/pg/mfa.go) の `Confirm`）で、有効にするのと同じトランザクションで世代を +1 し、その人のリフレッシュトークンを全部止める（パスワードのリセットと同じ SQL）。API キーは止めない
- 応答（`TotpEnabled`）に、回復コードと**新しい組**（`session`）を入れる。Go は JWT からどの鎖かが分からないので、自分の鎖だけ残すより、全部止めて1本渡し直すほうが単純。BFF は `replaceSession` で今のセッション（`bff_sessions` の行か Cookie）を書き直す
- 新しい鎖は確定の後に作る。ここで失敗すると、有効にはなるがその画面もログアウトになる（ログインし直せばよい）

| 有効にした後 | 直す前 | 直した後 |
|---|---|---|
| もう1つの端末（A）の JWT・リフレッシュ | 200・200 | 401・401 |
| A の JWT が 401 になるまで | 2 秒・1711 回で 401 にならない | 1.7ms（1回目） |
| 有効にした側の古い組の JWT・リフレッシュ | 200・200 | 401・401 |
| 新しい組の JWT・リフレッシュ | ― | 200・200 |
| 画面（同じ Cookie で GET /settings） | 200・名前あり | 200・名前あり（ログインし直しなし） |
| API キー | 200 | 200 |
| パスワードだけでログイン | 202（2段目を求める） | 202 |
| confirm の時間 p50 / p90（15 人、ほかの鎖 3 本ずつ） | 3.7 / 4.6ms | 4.5 / 5.5ms |

予想どおりだった。confirm の重さは +0.8ms で、UPDATE 2本と鎖を1本作る分。同じ IP からのログインを繰り返すと 429 になるので、スクリプトは Redis の `rl:*` を消してから測る。

## まとめ

- **退会は「すぐ閉じる」と「後で消す」の2段にする**: 入口は世代・revoke・`deleted_at` で 202 の直後に閉じ、持ち物は outbox の依頼を各モジュールが消す。消す処理は「もう無い」を成功にして、失敗してもやり直せば同じ結果になる
- **DB の中は CASCADE で消えても、外のコピーは数えないと分からない**: Redis・画像・トレース・ログ・他人宛ての知らせの JSON・Mailpit・バックアップ。消す係が消す所と、期限で消える所に分け、期限のなかった4か所（作り置きの札・BFF のセッション・Loki・Docker のログ）に期限を付けた
- **バックアップは、戻した時に生き返らせないこと**: 台帳で消し直す形は、戻した直後の数秒に生き返る。鍵を消す形は戻した直後から読めないが、暗号にした列だけ。p50 の重さは 0.1〜0.3ms
- **セッションを止める口を増やした**: 退会・IdP のログアウト（Back-Channel Logout）・2段目を有効にした時。どれも、世代を +1 してリフレッシュトークンを止める、パスワードのリセットと同じ仕組み。API キーは、退会の時だけ止める
- **1回だけ通す値は、一意の制約で守る**: nonce と logout token の jti を `used_once` に入れ、同時の2本目も DB が断った。もぐ時点は「ログインや登録が成り立った所」

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 予想 | 結果 |
|---|---|---|
| 1行の DELETE で DB の中が消えるか | 通る。約 15 の表 | 外部キーの引き金の順で止まった。投稿を先に消すと通る |
| DB の外に残る所 | 7〜8 か所 | 6 か所（知らせの JSON・Redis・RustFS・Tempo・edge のログ・dump）。BFF は画面を開くと消え、Loki は 0 |
| 退会の直後の入口 | すぐ 401 | 全部 401。画面は1回だけ名前が出る |
| 途中で失敗した退会のやり直し | 同じ結果になる | 同じ。係の1回は 81〜92ms（予想は 50ms 以内） |
| 古い dump から戻した時 | 台帳で消し直せる | 7〜10 秒は生き返る。デッドロックを直した |
| 暗号シュレッディングの重さ | 1割 | p50 で 0.1〜0.3ms（2〜5%）、覚え 30s で p99 は平文と同じ |
| 期限のない派生データ | 2 か所 | 4 か所＋Mailpit。全部に期限を付けた |
| 同じ nonce の組の2回目 | 401 | 401。登録で使った組も 401、同時の 20 本は 10 本だけ通る |
| IdP のログアウトから止まるまで | 20ms 以内 | 2.4〜2.7ms（サーバーの処理） |
| 2段目を有効にした後のほかの端末 | リフレッシュも JWT も 401、今の画面は続く | そのとおり。confirm は p50 で +0.8ms |

## 後片付け

`LAB_ERASE_FAIL` を外した（テストは偽のストレージで失敗させる形にした）。lab の利用者（quit60*・friend60*・g60*・mfa60* の 61 人）・その鍵・BFF のセッションを SQL で消し、dump（約 300MB）と、トークン・Cookie の入った `out*/setup*.json`・`page*.html` も消した。`ledger`・`keys` の DB は仕組みの一部なので残す。

