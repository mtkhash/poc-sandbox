# day72: 決済（Stripe のテストモード・webhook の署名と冪等）

## ステータス

完了

小さな店（Go + PostgreSQL、stripe-go v85.2.0）で、注文 → Stripe Checkout → webhook で paid にする流れを Stripe の sandbox で動かす。Stripe はカード番号を持つ責任（PCI DSS）と 3DS などを引き受ける代わりに、「払えた」が自分の外で決まり、webhook（at-least-once・順不同・偽造されうる）で後から知らされる。それを署名と冪等で受ける。

1=準備と Checkout（success_url と webhook の順）、2=署名、3=受け手の冪等、4=送り手の冪等（Idempotency-Key）、5=届かない時（Postman の公開 URL で Stripe の再送を見る）、6=まとめ。

```sh
cd day072 && cp .env.example .env   # STRIPE_SECRET_KEY（sandbox の sk_test_）を書く
stripe login                        # Stripe CLI 1.55.17
echo "STRIPE_WEBHOOK_SECRET=$(stripe listen --print-secret)" >> .env
docker compose up -d --wait         # DB（127.0.0.1:5472）。テーブルは db/init.sql
stripe listen --all-snapshot --forward-to localhost:8072/webhook   # 新しい CLI は転送するイベントの指定が必須
(set -a; . ./.env; set +a; cd shop && go run .)                    # 店 :8072
npm ci && npx playwright install chromium && node step1.mjs 5      # ステップ1
stripe trigger checkout.session.completed                          # 店を LAB_CAPTURE=1 で起動しておくと、最後の配信を logs/captured.json に残す
cd shop && (set -a; . ../.env; set +a; go run ./cmd/step2)        # ステップ2: 署名を崩した10通りを送る
./step3.sh                                                         # ステップ3: 方式 A〜D で同じ checkout.session.completed を10通
cd shop && (set -a; . ../.env; set +a; go run ./cmd/step4)        # ステップ4: Idempotency-Key（素の HTTP で PaymentIntent を作って確定）
cloudflared tunnel --url http://localhost:8072                     # ステップ5: 公開の URL。Stripe の送り先に API で登録し、送り先の whsec を STRIPE_ENDPOINT_SECRET に
./step5-shop.sh                                                    # 店を LAB_FAIL=1 で起動（logs/fail があれば checkout.session.completed に 500）
cd shop && (set -a; . ../.env; set +a; go run ./cmd/reconcile -fix)  # 突き合わせ: Stripe で paid の Checkout と注文を比べる
```

## ステップ1: success_url と webhook のどちらが先に来るか

[shop/main.go](shop/main.go) の `/success` は届いた時刻を `arrivals` に残すだけで、paid にするのは webhook（`checkout.session.completed`）だけ。[step1.mjs](step1.mjs) で 4242 のカードを5回払った（新しい Checkout は入力欄を Elements の iframe の中に置く）。

| 回 | 「支払う」→ success_url | webhook − success_url |
|---|---|---|
| 1〜5 | 3,498〜4,422 ms | **−1,526〜−1,644 ms**（5回とも webhook が先） |

予想は「success_url が先」（ユーザー）・「ほぼ同時・まちまち」（Claude）。Checkout は確定の後に完了の演出を見せてからブラウザを戻すので、ブラウザの道が約1.6秒長い。それでも success_url で paid にしてはいけない（タブを閉じれば来ない・URL は誰でも開ける・webhook が遅れれば pending と出る）。

- **SDK とアカウントの API の版のずれで、webhook が全部落ちた**: アカウントのイベントは `2026-11-18.endive`、stripe-go v85.2.0 は `2026-05-27.dahlia`。`ConstructEvent` は署名が正しくても断り、5通とも 400、**払ったのに注文は pending** のまま。署名と時刻は確かめ、版の違いだけ許す（`IgnoreAPIVersionMismatch`）にして、読む欄を `id`・`payment_status`・`payment_intent` に絞った
- **1回の購入で webhook は5通**（`charge.succeeded`・`payment_intent.created`・`payment_intent.succeeded`・`checkout.session.completed`、約1.6秒後に `charge.updated`）。`charge.succeeded` が `payment_intent.created` より先に届いた

## ステップ2: 署名をどう崩すと通るか

店（`ConstructEvent`、許容300秒）に、本物の配信（`charge.updated`、4,399 B）を元に崩した10通りを送った（[shop/cmd/step2/main.go](shop/cmd/step2/main.go)）。署名は `HMAC-SHA256(whsec, "{t}.{生の本文}")` で、自分で作れる。

| # | 送ったもの | 結果 |
|---|---|---|
| a | 今の `t` で正しく署名 | **200** |
| b | 本文の1バイトを変える | 400 |
| c | JSON を読んで書き直す（4,399 → 3,049 B） | 400 |
| d | 301秒前の `t` | 400（`timestamp wasn't within tolerance`） |
| e | 本物の配信をそのまま55秒後に | **200** |
| f | 別の `whsec` | 400 |
| g | ヘッダーなし | 400 |
| h | `v1=` を2つ（偽・正） | **200** |
| i | 301秒先の `t` | **200** |
| j | `v0=` だけ | 400 |

予想は「3〜4通り・e だけ通る」（ユーザー）・「4通り・どちらも通る」（Claude）。

- **署名は「Stripe が作った」しか示さず、「1回だけ」は示さない**: e（リプレイ）は300秒の内側なら通り、店は同じ `evt_` を2回処理した。止めるのは冪等（ステップ3）
- **未来の `t` は見ていない**: stripe-go は `time.Since(t) > tolerance` だけを見る。未来の `t` の署名も `whsec` がないと作れないので、穴ではなく時計のずれの許し
- **生のバイト列が要る**: Stripe の本文は字下げ付きで、読んで書き直すと別のバイト列になり弾かれる（`express.json()` などで先に読まれる構成で起きる）
- `v1=` が複数でも1つ合えば通るのは、秘密の入れ替え（古い秘密も最長24時間有効）のため

## ステップ3: 受け手の冪等

Stripe の送り直しは `evt_` と本文が同じで、署名（`t`）だけが新しい。店に4つの書き方を足し（[shop/main.go](shop/main.go) の `fulfill`、`WEBHOOK_MODE`。発送は 50ms の外の仕事とみなす）、本物の `checkout.session.completed` を注文を pending に戻してから10通送った（[shop/cmd/step3/main.go](shop/cmd/step3/main.go)・[step3.sh](step3.sh)）。値は発送した回数（1 が正しい）。

| 方式 | 同じ evt_ 同時10 | 同じ evt_ 順に10 | 違う evt_ 同時10 |
|---|---|---|---|
| A 来るたびに発送 | 10 | 10 | — |
| B `select` で pending なら発送 | **10** | 1 | — |
| C `update ... where status='pending'` が1行なら発送 | 1 | 1 | **1** |
| D `processed_events` に `on conflict do nothing` で入れ、同じトランザクションで発送 | 1 | 1 | **10** |

予想は「B は 2〜5・D だけ 1」（ユーザー）・「B は 6〜10・どちらも 1」（Claude）。

- **B は全部すり抜ける**: `select` は1ms もかからず、最初の発送（50ms）が終わる前に10通とも pending を見る。順に送れば1回なので、1通ずつの手元の試しでは見つからない
- **C は1文で守れる**: 同じ行の `update` は先の確定を待ち、`where` を新しい値で確かめ直す（READ COMMITTED）
- **D はイベントの重複しか止めない**: 同じ注文の別のイベント（`checkout.session.async_payment_succeeded`、success ページから API を見に行く道）は止めない。注文は C で、知らせは D で守る
- **CLI の転送は送り直さない**: ログインが切れて `stripe listen` が止まった間の注文は pending のまま残り、`stripe events resend` で同じ `evt_` を届け直せた。ログインし直すと CLI の `whsec` が変わり、古い秘密では本物が 400 になった

## ステップ4: 送り手の冪等（Idempotency-Key）

店 → Stripe の向き。PaymentIntent の作成と確定（`pm_card_visa`、拒否は `pm_card_chargeDeclined`）を素の HTTP で送り、作られた数を `metadata[run]` で数えた（[shop/cmd/step4/main.go](shop/cmd/step4/main.go)）。

| # | 試したこと | 応答 | 作られた数 |
|---|---|---|---|
| a | キーなしで2回 | 200・200（別の ID） | 2 |
| b | 同じキーで2回 | 2回目は `Idempotent-Replayed: true` で同じ ID | 1 |
| c | 同じキーで金額を変える | 400 `idempotency_error` | 1 |
| d | 300ms で切り、同じキーで送り直す | 通信の失敗 → 200 replayed | 1 |
| d2 | 300ms で切り、キーなしで送り直す | 通信の失敗 → 200 | **2（二重請求）** |
| e | 同じキーで10通同時 | 200 が1通、**409 `idempotency_key_in_use`** が9通 | 1 |
| f | 拒否のカード → 同じキーで送り直す | 402 → **402 replayed**（同じ PI） | 1 |
| f' | 同じキーでカードだけ変える | 400 `idempotency_error` | — |

予想は「e は1通だけ成功・f はやり直される」（ユーザー）・「e は1通だけ成功・f は同じ拒否」（Claude）。

- **応答が切れても Stripe では済んでいる**: キーなしの送り直しは二重請求。キーは注文と試みごとに店が決めて DB に持つ（stripe-go の自動のキーは SDK の中の送り直ししか守らない）
- **同時は待たずに 409**: 少し待って同じキーで送り直すと、1回目の応答の再生がもらえる
- **失敗も覚える**: 処理を始めた依頼の結果は 402 も24時間再生され、カード会社に問い合わせ直さない。別のカードは別の試み（新しいキー）か、`requires_payment_method` で残った同じ PI を確定し直す
- **API の版で引数が違う**: 素の HTTP（アカウントの既定 `2026-11-18.endive`）では `payment_method_types` が廃止で 400。stripe-go は自分の版を送るので、ステップ1の Checkout では通った。引数の誤りの 400 も `replayed=true` で再生された

## ステップ5: 届かない時（公開の送り先と Stripe の送り直し）

`stripe listen` を止め、公開の URL を Stripe の送り先（webhook endpoint）に API で登録した。Postman の webhook（公開 URL で記録・転送）は今のプランでは `suggestedAction: UPGRADE` で使えなかったので、cloudflared の quick tunnel にした。送り先ごとに `whsec` が違うので、店は CLI と送り先の2つの秘密で確かめる。

| | 試したこと | 結果 |
|---|---|---|
| a | 送り先経由で払う | paid（webhook は success_url の1秒前） |
| b | 店を止めて `stripe trigger` | トンネルが **502**、`pending_webhooks 1`。約1時間後に送り直した |
| c | 店が 500 を返す時に払う | 送り直しは **59分34秒後**。後でトンネルが消え（`Tunnel not found`）、約5時間後に未配送が0になった（打ち切り） |
| d | 30分前の本物の配信を送り直す | 400（許容の300秒を超えた） |
| e | 突き合わせ（[shop/cmd/reconcile/main.go](shop/cmd/reconcile/main.go)） | Stripe で paid・店で pending の注文8を見つけ、`-fix` で paid |
| e' | その後 c を `stripe events resend` で遅れて届ける | 方式 D では **発送2回**。C+D で1回 |

予想は「b は送り直す・c は数分〜1時間」（ユーザー）・「b は送り直さない（Postman 前提）→ 送り直す（cloudflared）・c は数分〜1時間」（Claude）。

- **送り直すかは Stripe が見た応答で決まる**: cloudflared は店に届かないと 502 を返すので送り直した。記録して 2xx を返すもの（Postman の webhook の想定）を挟むと、Stripe は届いたとみなす
- **テストモードの送り直しは約1時間おきで、約5時間で打ち切る**（本番は最長3日）。障害を直しても届き直すまで pending が残り、URL が死ねば知らせは消える
- **最後の網は突き合わせ**: 古い配信の再送は署名の時刻で弾かれる。Stripe に今の状態を聞き直して直す
- **2つの道が重なると D だけでは二重に発送する**: 突き合わせは `evt_` を通らない。D に C の条件を足した C+D（[shop/main.go](shop/main.go) の既定）で、遅れた webhook は「見た」とだけ記録して発送せず、ステップ3の違う `evt_` の10通も1回になった

## まとめ

Stripe は、カード番号を持つ責任（PCI DSS）・3DS・カード会社とのつながりを引き受け、API とテストの道具（CLI・テストカード・sandbox）も厚い。その代わり、「払えた」は自分の外で決まり、webhook で後から知らされる。webhook は偽造されうる・重複する・順不同・最後は届かないことがあるので、受け手に4つの仕事が残る。

| 受け手の仕事 | 何で守るか | 守れないもの |
|---|---|---|
| 本物か | 生の本文の HMAC と300秒の許容（SDK） | 300秒の内側のリプレイ、SDK と版のずれ（署名が正しくても断る） |
| 重複 | 処理済みの `evt_` の表（D） | 同じ注文の別の道（別のイベント・突き合わせ） |
| 注文の二重 | 状態の条件付きの更新（C） | — |
| 取りこぼし | 突き合わせ（Stripe に今の状態を聞き直す） | 古い配信の再送は署名の時刻で弾かれるので代わりにならない |

送り手の側は `Idempotency-Key` を注文と試みごとに店が決める（応答が切れた後のキーなしの送り直しは二重請求）。

| 結果の知り方 | 得るもの | 払うもの |
|---|---|---|
| success_url | すぐ画面が変わる | タブを閉じると来ない。webhook が落ちると「払ったのに pending」 |
| webhook | 後から決まる結果も届く。今回は success_url より約1.6秒先 | 署名・冪等・公開の口の運用。送り直しは約1時間おき・テストでは約5時間で打ち切り |
| 突き合わせ（ポーリング） | 確実に今の状態が分かる | 遅い。webhook の代わりではなく、取りこぼしを拾う補い |

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| success_url と webhook のどちらが先か | 5回とも webhook が約1.6秒先（Checkout が完了の演出で待たせる） |
| 署名をどう崩すと通るか | 10通りのうち4通り（正しい・55秒後のリプレイ・`v1` が2つ・未来の `t`） |
| 同じイベントが同時に来たら | `select` してからは10回発送。条件付きの更新・処理済みの表は1回。ただし `evt_` が違うと表だけでは10回 |
| `Idempotency-Key` の効き方 | キーなしの送り直しは二重請求。同時は 409、拒否の 402 も再生 |
| 届かない時の Stripe の送り直し | 約1時間おき、約5時間で打ち切り。突き合わせで直し、C+D で二重の発送を止めた |
| Postman の webhook のテスト（合わせて使う） | プランの都合（`UPGRADE`）で使えず、cloudflared で代えた |

## 後片付け

Stripe の送り先は API で削除、トンネル・店・`stripe listen` を止め、`docker compose down -v`。送り先の秘密を書いた `logs/endpoint.json` と記録した配信を消した。`.env` と Stripe の sandbox・CLI のログインは手元に残っている（CLI の `whsec` はログインし直すと変わる）。
