# day81 悪条件でも使える UI

SNS（`products/sns/`）で、遅い回線・瞬断・古い端末（CPU を遅くする）を再現し、タイムラインを読む・投稿する・いいねするが最後までできるかを、対策の前後で測る。

ステップ: 1=遅い回線で読む、2=JS が届く前の操作、3=瞬断の中の投稿（対策の前）、4=対策（下書き・Idempotency-Key・送り直し・オフラインの表示）、5=いいねを先に出す（useOptimistic）と戻し、6=まとめ

回線は Playwright の Chromium に CDP の `Network.emulateNetworkConditions` で付ける（DevTools の Network の制限と同じ。ブラウザの中で遅らせる）。CPU は `Emulation.setCPUThrottlingRate`。

| 名前 | RTT | 下り | 上り |
|---|---|---|---|
| 遅い 4G | 150ms | 1.6Mbps | 750kbps |
| 遅い 3G | 400ms | 400kbps | 400kbps |

```sh
cd products/sns && docker compose --profile web up -d --build
cd day081 && npm install && node step1.mjs   # 利用者 d81a を作り、投稿を 20 件にしてから測る
```

## ステップ1: 遅い回線で読む

ホームを開いて、投稿が見えるまでと、投稿のボタンに React が付く（hydration が済む）までを、画面の中の `performance.now()` で測った（[step1.mjs](step1.mjs)。各 3 回の中央の値）。

| 回線 | CPU | TTFB | 投稿が見える | ボタンが効く | 差 |
|---|---|---|---|---|---|
| 手元 | 1 倍 | 20ms | 84ms | 377ms | 294ms |
| 遅い 4G | 1 倍 | 151ms | 364ms | 1162ms | 798ms |
| 遅い 3G | 1 倍 | 401ms | 905ms | 4078ms | 3173ms |
| 手元 | 4 倍 | 15ms | 107ms | 403ms | 295ms |
| 遅い 3G | 4 倍 | 401ms | 925ms | 4134ms | 3213ms |

- 届く量は HTML 12.6KB と JS 146.6KB（gzip。元は約 600KB、8 本）。投稿は HTML の流し込みに入っているので JS を待たずに見え、遅い 3G でもほぼ 2 往復（0.9 秒）で出る。ボタンが効くまでの差は、ほぼ JS の転送の時間（146.6KB ÷ 毎秒 50KB ≒ 2.9 秒）だった
- 手元でも約 300ms の差があり、CPU を 4 倍遅くしても変わらない（長いタスクは 0 か 50ms が 1 つ）。Suspense の外にある `/login` のボタンは、JS が届いてから約 30ms で効く。ホームの投稿のフォームは `<Suspense>` の中にあり、その分さらに約 300ms 待つ。React の `FALLBACK_THROTTLE_MS = 300`（Suspense の中身を出す時に、前の表示から空ける時間）と同じ値
- この SNS では、CPU を 4 倍遅くしても差は 30ms ほどしか増えない。効くのは回線（JS の大きさ ÷ 下りの速さ）だった

## ステップ2: JS が届く前の操作

遅い 3G で、投稿が見えた直後（hydration の前）に押した（[step2.mjs](step2.mjs)、各 3 回）。

| ボタン | HTML の form | 押した後 | 結果 |
|---|---|---|---|
| いいね | `method="POST"`・`multipart/form-data`・隠しの欄 `$ACTION_REF_1` など | 普通のフォームの送信で POST し、ページを丸ごと描き直す | 3/3 で数が増えた。押してから約 1 秒 |
| 投稿 | `action="javascript:throw new Error('React form unexpectedly submitted.')"` | 止めて、hydration の後に fetch の Action で送る | 3/3 で DB にできた。文は送れた後に消える |
| 投稿を 2 回・3 回押す | 同上 | 押した回数だけ貯まる | **2 件・3 件**できた |

- 投稿が残るのは、React が HTML の流し込みの最後の近く（65KB 中の 63KB の所）に入れる小さなスクリプトのため。`javascript:throw` の action の form の submit を `preventDefault` し、`new FormData(form, submitter)` を `document.$$reactFormReplay` に貯め、hydration の後に React がやり直す
- 貯めている間は、ボタンが押せないようにも「送っています」にもならない（`pending` は React が動いてから）。約 3 秒、押しても何も変わらないので押し直すと、同じ投稿がその数だけできる。Go の `POST /posts` は同じ要求をまとめない
- いいねは押し直しても値（`on=true`）が bind で決まっているので、何回送っても 1 つ

## ステップ3: 瞬断の中の投稿（対策の前）

hydration の後に投稿し、Server Action の fetch（`POST /`、ヘッダー `Next-Action`）を `page.route` で切った（[step3.mjs](step3.mjs)、各 3 回）。A は送る前に `abort("internetdisconnected")`、B は `route.fetch()` で BFF に届けて Go が書いた後に `abort("connectionreset")`。その後、利用者が「もう一度」を押し、文を書き直して送る。

| 切る所 | 画面 | 文 | 切った後の DB | 送り直した後の DB |
|---|---|---|---|---|
| A（届かない） | `error.tsx`「いま表示できません」 | フォームごと消える | 0 件 | 1 件 |
| B（書いた後、返事が届かない） | 同上 | 同上 | **1 件** | **2 件** |

- どちらも 3/3 で同じ。ブラウザの `TypeError: Failed to fetch` で Server Action の Promise が reject され、`useActionState` から一番近い `error.tsx` まで上がって、ページを置き換える。`guard()` が文にできるのはサーバーの中の失敗だけで、ブラウザの通信の失敗は画面からは A と B の区別がつかない
- 書いた文は React の state と DOM の中だけにあるので、置き換わると残らない

## ステップ4: 対策を足して測り直す

| 対策 | どこで | 中身 |
|---|---|---|
| Idempotency-Key | Go・DB | 表 `post_requests`（書いた人, 鍵 → 投稿, 本文と画像の id の sha256）を投稿と同じトランザクションで `INSERT … ON CONFLICT DO NOTHING`。同じ鍵の 2 回目は 1 回目の投稿を返す（AI の判定も呼ばない）。中身が違えば 422 |
| 鍵をサーバーで描く | Next.js | ページを描く時に `crypto.randomUUID()` を隠しの欄に入れる。送れたらブラウザが次の鍵に替える |
| 送り直し | ブラウザ | Server Action の `TypeError` を受け、同じ鍵で 1・2・4 秒あけて 3 回。圏外なら `online` を待つ |
| 下書き | ブラウザ | 本文と鍵を `localStorage` に置き、送れたら消す。送れなかった時は、React が form を空にした後に戻す |

同時に送った時は、後のトランザクションが先の確定を待ってから DO NOTHING になる。先の投稿は同じ文の中では見えない（待つ前のスナップショットのまま）ので、トランザクションを戻してから、新しい文で読み直して返す。本物の DB で同じ鍵を同時に 8 本送り、投稿は 1 件だった（`TestCreateWithTheSameKeyConcurrentlyMakesOnePost`）。

ステップ2・3と同じ手順で測り直した（[step4.mjs](step4.mjs)）。

| 場面 | 対策の前 | 対策の後 |
|---|---|---|
| hydration の前に 1・2・3 回押す | 1・2・3 件 | 1・1・1 件 |
| A を 1 回切る | エラーの画面、文が消える、送り直して 1 件 | 「送り直しています」→ 1.2 秒で 1 件 |
| B を 1 回切る | エラーの画面、文が消える、DB 1 件 → 送り直して 2 件 | 1.1 秒で 1 件 |
| A を 4 回切る（送り直しも全部） | — | 7.1 秒で「送れたか分かりません」、文が残る、DB 0 件 → 押して 1 件 |
| B を 4 回切る | — | 7.4 秒で同じ文、DB 1 件 → 押しても 1 件 |
| 圏外で押し、10 秒後に戻す | — | 「つながったら送ります」と出て待ち、戻ってから 0.8 秒で 1 件 |
| 書きかけで開き直す | 消える | 文と鍵が戻る |

- 押す前の `setNote` は、action の遷移の中なので、action が終わるまで画面に出なかった（圏外で押しても「つながったら送ります」が出ない）。`await` の後の `setNote`（送り直しの回数）は出る。圏外の知らせは `pending` と `offline` から描くように直した
- `oasdiff` で v1・v2 とも互換は壊していない（任意のヘッダーを足しただけ）
- 払ったもの: 表が 1 つと、投稿の時に読む行が 1 つ（鍵がある時）。鍵の行は投稿を消すまで残る（期限で消す係は作っていない）。下書きは共有の端末に残る。hydration の前の押し直しは 1 件にまとまったが、押しても約 3 秒ボタンが変わらないことは変わらない

## ステップ5: いいねを先に出す（useOptimistic）と戻し

いいねを Server Action を直に渡す form から、Client Component の [LikeButton](https://github.com/mtkhash/poc-sandbox/blob/day81/products/sns/web/src/components/LikeButton.tsx)（`useOptimistic` で数を先に変え、`TypeError` はそばに一言）に替えた。遅い 3G・hydration の後に押した（[step5.mjs](step5.mjs)。画面の値の変化を MutationObserver で記録）。

| 場面 | 前（返事を待つ） | 後（先に出す） |
|---|---|---|
| 押してから数が変わるまで（3 回） | 652・654・630ms | 32・32・32ms |
| 返事の大きさ | 5.9KB | 5.4KB |
| A（届かない） | エラーの画面。DB は 0 | 28ms で ♥1 → 86ms で ♥0 に戻る。DB は 0 |
| B（書いた後、返事が切れる） | エラーの画面。DB は 1 | 35ms で ♥1 → 89ms で ♥0 に戻る。**DB は 1** |
| 返事の前に 2 回押す | 1145ms で ♥1。DB は付いたまま（2 回とも「付ける」） | ♥1 → ♥0。DB は外れた（付けて外す） |

- 前の 0.64 秒は、RTT 400ms と、描き直したページのデータ（gzip で 5.9KB、約 0.12 秒）の転送
- B では、画面は戻るのに DB は付いている。いいねは「付ける・外す」の値を送る（PUT・DELETE）ので、もう一度押せば付ける側が送られてそろう。投稿のように数が増える書き込みではないので、鍵が要らない
- 払ったもの: JS がないと押せない（ステップ2の、普通の POST で届く作りではなくなった。hydration の前に押した分は React が貯めて後で送る）。失敗すると一度見えた ♥ が消える

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 予想（あなた / Claude） | 結果 |
|---|---|---|
| 遅い 3G で、投稿が見えてからボタンが効くまでの差 | 1〜5 秒 / 1〜5 秒（JS 150KB ÷ 毎秒 50KB） | 3.2 秒。ほぼ JS の転送の時間 |
| hydration の前に押した、いいね・投稿が残るか | どちらも残る / いいねだけ | どちらも残る（投稿は React が貯めてやり直す）。押し直すと投稿は 2 件・3 件になる |
| 書いた後に返事が切れた時の画面 | 何も起きない / エラーの画面で文が消える | エラーの画面で文が消える（DB には 1 件、送り直すと 2 件） |
| 対策の後、hydration の前の 3 回押し・書いた後に切れる、の件数 | どちらも 1 件 / どちらも 1 件 | どちらも 1 件（貯めた FormData には、HTML に入れた最初の鍵が入っている） |
| 遅い 3G で、今のいいねが押してから変わるまで | 0.5 秒未満 / 0.5〜2 秒 | 0.65 秒（RTT 0.4 秒と、描き直したデータ 5.9KB の転送）。useOptimistic で 32ms |
