# day72: 決済（Stripe のテストモード・webhook の署名と冪等）

## ステータス

進行中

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
