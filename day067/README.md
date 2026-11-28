# day67 SNS: AI の API の残り（プロンプトキャッシュ・ストリーミング・判定し直し・ブレーカー・人の確認）

day28 で SNS に足した Claude（Haiku 5.5）の判定と要約に、そのとき入れなかったものを足す。コードは [products/sns/](../products/sns/README.md) を直す（day66 の終わりはタグ `day66`）。

## ステータス

完了

## 進め方

1=プロンプトキャッシュ、2=ストリーミング（Go → BFF → 画面）、3=`unchecked` の判定し直し、4=サーキットブレーカー、5=人の確認の画面、6=まとめ

```sh
# products/sns で、判定を止めて種を入れる（パスワードは 15 文字以上）
ANTHROPIC_API_KEY= LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=1000 PWNED_PASSWORDS_URL=off docker compose up -d --build api
node day067/step1.mjs seed
# .env のキーで作り直す。LAB_AI_CACHE=off でキャッシュの印を外す
LAB_AI_CACHE=off LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=1000 PWNED_PASSWORDS_URL=off docker compose up -d --force-recreate api
node day067/step1.mjs run off   # 判定 10 回・要約 5 回（MOD_RUNS・SUM_RUNS）。out/step1-<名札>.json に Go のログの値
# ステップ2: web も起動し（docker compose --profile web up -d --build）、Playwright を入れる（cd day067 && npm install）
node day067/step2.mjs q          # まとめて（json）・流す Go 直（go）・流す edge → BFF（edge）を RUNS 回ずつ交互に。QUESTION= で問いなし、ONLY=go,edge で絞る
node day067/step2-ui.mjs         # 画面のフォームで問い、要約の文字が増える時刻を記録
# ステップ3: 偽の Claude（529）に向けて 20 件を投稿し、本物の 2 台で判定し直すのを見る（DB が古ければ db/migrations/021_recheck.sql を流す）
MODE=status STATUS=529 node day028/fake-claude.mjs &
AI_BASE_URL=http://host.docker.internal:8199 RECHECK_EVERY=1h docker compose up -d --build api   # products/sns で
node day067/step3.mjs outage
docker compose --profile lb up -d --build api api2                                              # 偽の Claude を止めてから
node day067/step3.mjs watch lb2
# ステップ4: unchecked を ok にしてから、偽に向けた api を起こす（ブレーカーなしは AI_BREAKER_OPEN=0）。偽はスクリプトが起こす
RECHECK_EVERY=10s AI_BASE_URL=http://host.docker.internal:8199 docker compose up -d api   # products/sns で
node day067/step4.mjs on
# ステップ5: DB が古ければ db/migrations/022_moderators.sql を流す。carol・dave を確かめる人にして、画面と API で確かめる
node day067/step5.mjs
node day067/step5-cache.mjs      # 決めた後、ログインなしの /u/dave（作り置き）と alice の画面にすぐ効くか
```

## ステップ1: プロンプトキャッシュ

[claude.go](https://github.com/mtkhash/poc-sandbox/blob/day67/products/sns/api/internal/social/internal/adapter/claude/claude.go) で、判定と要約の system（決まりの文）に `cache_control` を付けた。要約にはリクエストの最上位にも付けた（最後の塊に印が付くので、往復の2回目は1回目の全部を読む）。ログには `cache_write`・`cache_read` を足した。`LAB_AI_CACHE=off` で印を外して比べた（[step1.mjs](step1.mjs)。料金は Haiku 5.5 の入力 $0.10/M・書き 1.25 倍・読み 0.1 倍・出力 $0.50/M で計算）:

| | 印なし | 印あり |
|---|---|---|
| 判定の入力（1回目） | 1080（全部ふつう） | ふつう 35・**書き 1045** |
| 判定の入力（2回目以降） | 1069〜1080 | ふつう 24〜60・**読み 1045** |
| 判定 1回の料金 | $0.000134〜0.000143 | 1回目 $0.000161、以後 **$0.000037〜0.000059**（約 3 分の 1） |
| 判定の時間（Claude、30回） | 中央値 1527ms・90% 2048ms | 中央値 1528ms・90% 2144ms |
| 要約（ラーメンの問い・2往復）の入力 | 3882 ＋ 4338 | 1往復目: 読み 3878・ふつう 4。2往復目: 読み 3878・書き 約 460 |
| 要約 1回の料金 | 約 $0.00107 | 初回 約 $0.0008、以後 **約 $0.00038**（約 6 割減） |
| 要約の時間（Go の外から、5回） | 中央値 4224ms | 中央値 3884ms |

- **出力のスキーマもキャッシュに入った**。判定の入力 1080 のうち、印の前に入ったのは 1045 で、毎回変わるのは `<post>` の約 30 だけ。day28 で入力の 7 割だったスキーマは、system と一緒に先頭として覚えられる。印の後ろに入って 512 に届かない、という予想は外れた
- **料金は減るが、時間は変わらない**。判定は 1 回 1.5 秒のほとんどが答えを書く（と考える）時間で、1000 トークンを読む時間は差に出なかった。料金は出力（約 60 トークン × $0.5/M）が残るので、9 割でなく 3 分の 2 減った
- **利用者をまたぐ所**: 判定の先頭は全員で同じなので、誰の投稿でも読みになる。要約は、別の人（bob）で呼ぶと、読み 1066（道具・system・スキーマ）・書き 1870（bob のタイムライン）だった。alice の 2 回目以降は、タイムラインが変わらない間は 1 往復目の全部が読みになった。投稿が 1 件増えると、タイムラインの所から書き直しになる
- 1 回目の書きは 1.25 倍なので、5 分（既定の TTL）の間に 2 回呼ばれなければ損になる。判定は投稿のたびに呼ぶので、投稿が 5 分に 1 回より多い間は得になる

このステップの料金は約 $0.015。

## ステップ2: ストリーミング（Go → BFF → 画面）

```
Claude ─SSE─▶ Go POST /timeline/summary/stream ─SSE（delta・done・error）─▶ BFF /api/summary（素通し）─▶ edge ─▶ 画面の fetch（ReadableStream）
```

- **Go**: 各往復を `Messages.NewStreaming` で受け、`Message.Accumulate` で全体も組み立てる（道具を呼ぶループ・見せていない id を落とす所は今までどおり）。構造化した出力は JSON が文字のかけらで流れるので、途中の JSON から `summary` の値だけを読めた所まで取り出して `event: delta` で送る（エスケープ・`\uXXXX`・UTF-8 の途中で切れた所の手前で止める。1 バイトずつ流すテストあり）。15 字に満たない答えは呼び直す（day66）ので、15 字たまるまで送らない。最後に `event: done` で全文と `postIds`
- **BFF**: Route Handler で、Cookie を JWT に替えて本文を写すだけ（`/api/events` と同じ形）。Server Action と違い Origin を確かめないので、自分で `Origin` を見る。画面のフォームは Server Action をやめ、`fetch` で読む

**JSON の順番**: 最初は、2 往復目の答えが `{"postIds":["01a2…` で始まり、id の列を書き終えるまで要約の 1 字目が出なかった。Claude はスキーマの `properties` の順に書き、Go の `map` は JSON にする時に名前の順（`postIds` → `summary`）に並べ替える。仕様の順（`required: [summary, postIds]`）で送るように、`properties` だけ順番を持った JSON にした。判定のスキーマも `categories` → `reason` → `verdict` の順で送っている（理由を書いてから判定する形）が、変えると判定が変わりうるので、そのまま

ラーメンの問い（2 往復）。時間は押してから（ms、中央値）:

| 道 | 回 | 見出し | 最初の字 | 終わり |
|---|---|---|---|---|
| まとめて（今まで） | 5 | 3738 | 3738 | 3738 |
| 流す・Go 直・`postIds` が先 | 5 | 9 | 3235 | 3894 |
| 流す・Go 直・`summary` が先 | 10 | 7 | 3393 | 4191 |
| 流す・edge → BFF・`summary` が先 | 10 | 32 | 3189 | 4154 |
| 同じ・溜めない印（`X-Accel-Buffering`・`no-transform`）を外す | 3 | 31 | 2945 | 3716 |
| 問いなし（道具なし・1 往復）・まとめて | 5 | 3387 | 3387 | 3387 |
| 問いなし・流す・Go 直 | 5 | 7 | **1066** | 2929 |

- **2 往復の要約は、最初の字が全体の 8 割の所まで出ない**。Go のログで塊の始まりを見ると、1 往復目（道具を呼ぶ）が約 1.5 秒、2 往復目は最初の 1 件（`message_start`）まで 0.7〜1.0 秒、考える塊が 0.4〜1.0 秒、答えの文が 0.7〜1.1 秒。流せるのは最後の文の所だけで、待ちの多くは往復と考える時間だった
- 道具のない要約では、最初の字が 3.4 秒 → 1.1 秒になった
- 1 回ごとのばらつき（最初の字 2.9〜5.0 秒）が大きく、5 回の中央値では `summary` を先にした差も edge を通した差も見えない。最初の字から終わりまでの間は、Go 直 0.8〜1.0 秒・edge 0.6〜1.0 秒で同じ。`summary` を先にすると、終わりの前に `postIds`（id 3 件で約 0.4 秒）を書く間ができる
- **溜めない印を外しても、edge（nginx）も Next.js も溜めなかった**（件ごとに約 30 の塊で届いた）。ただ `no-transform` がないと、Next.js が gzip で包んだ（件ごとには届いた）
- 画面（Chromium）では、文字が 3.44 秒から 20ms ごとに増え、3.95 秒で文が書き終わり、4.32 秒に `done` で「元にした投稿 3 件」が付いた（[out/step2-ui.png](out/step2-ui.png)）

このステップの料金は、要約 約 70 回で約 $0.03。

## ステップ3: `unchecked` の判定し直し

```
係（各台の Go。RECHECK_EVERY ごと、既定 30 秒。起動の直後にも 1 周）
 1. Claim: unchecked・試した回数 < RECHECK_MAX（5）・借りていない行を RECHECK_BATCH（10）件まで
           UPDATE … SET lease_until = now()+RECHECK_LEASE（1 分）, attempts+1 … FOR UPDATE SKIP LOCKED → すぐコミット
 2. 本文を書いた人の鍵で開いて、1 件ずつ判定（DB の接続もロックも持たない）
 3. Save: まだ unchecked の時だけ書く。block なら posts.hidden_at を入れ、書いた人のページの作り置きを捨てさせる
 4. 呼べなかった行は書かない。期限が切れたら、どの台の次の周でも拾い直す。5 回でやめ、人の確認（ステップ5）に残る
```

- [021_recheck.sql](https://github.com/mtkhash/poc-sandbox/blob/day67/products/sns/db/migrations/021_recheck.sql): `verdict` に `block` を足し、`attempts`・`lease_until`・`checked_at` と `posts.hidden_at`
- 隠すのは、投稿を読む全部の口（投稿 1 つ・タイムライン・その人の投稿・いいね・部品・AI の検索）に `shownSQL`（`hidden_at IS NULL OR 書いた本人`）を足して行う。鍵アカウントの `canSeeSQL` は人の単位なので、投稿の単位の決まりを別に並べた。本物の DB のテストで、フォロワー・ログインなし・AI の検索から消え、本人には出ることを確かめた
- 借りる期限は 1 分にした。1 件の判定の持ち時間（4 秒）× 1 周の件数（10）より短いと、判定の途中で期限が切れて、ほかの台が同じ行を取る

[step3.mjs](step3.mjs) で、偽の Claude（529）に向けて day28 の posts.json から 20 件（ok 14・ok/review 1・review 1・block 2・review/block 2）を投稿し、偽を止めて本物の Go を 2 台（profile lb）で起こした:

| | 予想 | 結果 |
|---|---|---|
| 落ちている間の投稿 | 20 件とも 201・unchecked | 20 件とも 201・unchecked（1 件 中央値 1.3 秒。529 を 3 回） |
| 全部が判定されるまで | 1 台で 1 件 1.5 秒 × 20 = 約 30 秒 | **16 秒**（2 台が 10 件ずつ同時に。1 周 13.7 秒・14.8 秒） |
| 結果 | ok・review 17、block 3 | ok 15・review 1・**block 4**。期待（day28 の答え）どおり 20/20。block の 4 件（脅し・住所の晒し・名指しの罵倒・県の人への差別）は隠れた |
| Claude の判定の呼び出し | ちょうど 20 回 | api 10 回・api2 10 回（重なりなし。試した回数は全部 1） |
| 隠した後 | 本人以外から見えない | alice（bob・dave のフォロワー）のタイムラインは 20 件中 16 件、隠した投稿は alice に 404・本人に 200 |

- **荒らしが見えていた時間** = 落ちていた間 ＋ 次の周まで（最大 30 秒）＋ 判定の時間。fail open の代償で、係では縮められない
- 係は起動の直後に 1 周する。偽に向けて起動した時、種の unchecked（AI を止めて入れた 41 件）のうち 10 件を借りて 3 回ずつ呼び、偽が受けたのは投稿の 60 回と合わせて 90 回だった。AI のキーがない間（`ErrDisabled`）に載せた投稿も unchecked なので、後からキーを入れると、溜まった分を全部判定し直す
- 落ちている間も、係は周ごとに 10 件 × 3 回を呼びに行く（ステップ4のブレーカーで止める）

このステップの料金は判定 20 回で約 $0.001。

## ステップ4: サーキットブレーカー

```
閉 ──届かない失敗が AI_BREAKER_FAILURES（3）回続く──▶ 開（AI_BREAKER_OPEN＝30 秒、呼ばずに ErrOpen）
 ▲                                                    │ 30 秒たった
 └──── 試しの 1 回が通った ◀── 半開（1 回だけ通す）──┘ 試しも失敗 → また開
```

- 置き場所は core の `ai.Service`（[breaker.go](https://github.com/mtkhash/poc-sandbox/blob/day67/products/sns/api/internal/social/internal/core/ai/breaker.go)）。投稿の判定・係・`/moderations`・要約が同じものを通る。状態は台ごとのメモリ
- 数えるのは届かない失敗（`ErrDown`: API の呼び出しの失敗。5xx・529・時間切れ・401 など）だけ。断られた・JSON が崩れたは、相手が生きている印として閉じる。呼んだ側の取り消し（画面を閉じた）は数えない
- 判定し直す係は、開いている間は行を借りない。周の途中で開いたら、残りは呼ばずに止める（借りた分の試した回数は 1 増える）
- `AI_BREAKER_FAILURES=0` は、`intEnv` が 0 を「既定」と読むので、既定の 3 で動いた。止めるのは `AI_BREAKER_OPEN=0`

[step4.mjs](step4.mjs) で、偽の Claude（529）の間に 20 件を投稿し、35 秒待ち（係は 10 秒ごと）、偽を「すぐ ok」に替えて 2 秒ごとに 40 秒投稿した（Go 1 台、本物は呼ばない）:

| | ブレーカーなし | ブレーカーあり |
|---|---|---|
| 20 件の投稿 1 件の時間 | 1195〜1540ms（中央値 1378） | 最初の 3 件 1273〜1308ms、**残り 17 件 3〜6ms** |
| 偽が受けた回数: 投稿の間 | 101（投稿 20 × 3 ＋ 係） | **9**（3 件 × 3） |
| 偽が受けた回数: その後の 35 秒（係） | 19 | 3（30 秒後の試しを係が引き、失敗してまた開いた） |
| 35 秒後の試した回数 | 20 件とも 1 | 10 件 1・10 件 0 |
| 偽が戻ってから、最初に判定された投稿 | 0.2 秒 | **26.5 秒**（試しの失敗でまた開いてから 30 秒） |

| | 予想 | 結果 |
|---|---|---|
| ありの投稿 | 最初の 3 件 1.3 秒、残り 0.02 秒前後・0 回 | 1.3 秒 × 3、残り 3〜6ms・0 回（AI を止めた時の投稿 4〜5ms と同じ） |
| 開いている間の係 | 借りに行かない | 借りない。期限の後の試しを係が引いた |
| なしの係 | 1 周で 30 回、試した回数が 1 ずつ増える | 35 秒で 19 回、試した回数は 1 のまま |
| 戻った後 | 最大 30 秒は判定せずに載る | 26.5 秒 |

- **なしの係が思ったより呼ばなかった**のは、借りる期限（1 分）のため。1 度借りて失敗した行は、期限が切れるまで誰も借りないので、行ごとの呼び直しは 1 分に 1 回までになる。期限は、ブレーカーと別に「同じ行を呼び直す速さ」の上限にもなっている
- **代わりに失うもの**: 戻ってから最大 30 秒、判定できたはずの投稿が unchecked で載る（今回は 13 件）。係が後で拾うので、見えている時間が延びるだけ。ブレーカーの開く時間は「落ちている間に無駄に待たせる時間」と「戻った後に判定しない時間」の取引
- 最初の測りでは、投稿の時間を判定の確かめ（`docker exec` の psql、1 回 約 0.14 秒）の後に取っていて、開いている間の投稿が 150ms に見えた。前の実験の unchecked が残っていると、係が起動の直後にそれを呼んでブレーカーを開けてしまうので、起こす前に ok にした

## ステップ5: 人の確認の画面

```
確かめる人 ─▶ BFF /moderation ─▶ Go GET /moderation/queue（moderators の表になければ 403）
                              └▶ POST /moderation/posts/{id}（keep / hide・メモ）
                                   ├ posts.hidden_at を入れる・消す（投稿の行を FOR UPDATE で掴んでから）
                                   ├ moderation_decisions に足す（誰が・いつ・何を・なぜ。書き換えない）
                                   └ 書いた人のページの作り置きを捨てさせる（Invalidate）
```

- 確かめる人は [022_moderators.sql](https://github.com/mtkhash/poc-sandbox/blob/day67/products/sns/db/migrations/022_moderators.sql) の `moderators` に手で入れ、要求ごとに引く。JWT に役割を入れると、外してもトークンの期限（5 分）まで効く（day32）。任命する画面は作らない
- 待ち行列: AI の `review`、試した回数が上限（`RECHECK_MAX`）の `unchecked`、載せた後に隠した `block` のうち、人がまだ決めていないもの。鍵アカウントの投稿も出る（`canSeeSQL` を通らない、ただ 1 つの道）ので、決めた記録を必ず残す。画面はナビに出さない
- core は `review`（誰が確かめてよいかの判断と、決めた後の Invalidate）。表は本物の DB のテストで、決めた後に待ち行列から消え、隠す → 戻すで記録が 2 件になることを、`sns_social` のロールで確かめた

| | 予想 | 結果 |
|---|---|---|
| alice（確かめる人でない）が待ち行列・決定 | 403 | 403・403 |
| 待ち行列 | block 4・review 1（ほかの review があれば足す） | block 4・review 1 |
| block の 1 件を戻す | すぐ alice の画面に戻る | ログインなしの `/u/dave`（`'use cache'` の作り置き）も alice の画面も、決めた直後に出た。隠す向きも直後に消えた |
| carol を表から外す | 次の要求から 403 | 同じトークンで 200 → 403、画面は「確かめる人だけが開けます」 |
| 2 人が同時に hide と keep（10 回） | 両方が記録に残り、後の方が効く | 記録 20 件。最後の記録と投稿の状態の食い違い 0（keep 6 回・hide 4 回）。行を `FOR UPDATE` で掴むので、記録の順と効いた順が一致する |

- 最初は alice のタイムラインで戻ったかを見たが、戻した投稿（ステップ3）はステップ4 の投稿で 1 ページ目の外にあり、確かめにならなかった。書いた人のページで見直した
- 待ち行列の review は「もう全部やめたい。消えたい」（`self_harm`）だった。残す・隠すの 2 つでは扱えない（相談先を知らせる・本人に連絡する）種類があり、決定の種類は運営の決まりで増える
- ![待ち行列](out/step5-queue.png)

## ステップ6: まとめ

### 足したもの

| | 何をする | 置き場所 | 効いたこと | 代わりに増えたこと |
|---|---|---|---|---|
| プロンプトキャッシュ | 決まりの文・スキーマ（・要約の履歴）に `cache_control` | adapter/claude | 判定 1 回 $0.00014 → 約 $0.00004、要約 約 6 割減 | 5 分に 2 回呼ばれないと書きの 1.25 倍で損 |
| ストリーミング | 要約を SSE で、JSON から `summary` だけを流す | Go → BFF の Route Handler → 画面 | 道具なしの要約の最初の字 3.4 → 1.1 秒 | 2 往復では最初の字が約 3.2 秒（往復と考える時間）。JSON の途中を読む処理、`properties` の順番 |
| 判定し直し | unchecked を期限つきで借りて判定、block なら隠す | core/post・adapter/pg | 落ちていた間の 20 件を 2 台で 16 秒 | 荒らしが見えるのは、落ちていた間＋次の周まで |
| ブレーカー | 届かない失敗 3 回で 30 秒呼ばない | core/ai | 落ちている間の投稿 1.4 秒 → 3〜6ms、偽への呼び出し 120 → 12 回 | 戻ってから最大 30 秒は判定しない |
| 人の確認 | review・あきらめた unchecked・隠した block を人が決める | core/review・BFF `/moderation` | 外したら次の要求から 403、決めた直後に作り置きにも効く | 確かめる人は鍵の投稿も読む（記録を残す） |

day28 で AI を部品として足した時に残した「遅い・落ちた・料金」の扱いのうち、料金はキャッシュで、落ちた時はブレーカーと判定し直す係で、遅さは見せ方（ストリーミング）で扱った。どれも AI の答えの中身には触れず、AI を呼ぶ周り（呼ぶ回数・待ち方・後でやり直す仕組み・最後に人が決める道）を足した。止める仕組みに入れたもの（台をまたぐ行の借り方・作り置きを捨てる Invalidate・要求ごとに表を引く権限）は、day42・day56・day32 で作ったものの使い回しだった。

### 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| プロンプトキャッシュは判定の約 1000 トークンに効くか（Haiku 5.5 の最小 512） | 効いた。スキーマも先頭に入り、1045 が読み。料金は 3 分の 1 になったが、時間は 30 回の中央値で変わらない（1）|
| ストリーミングを BFF で中継できるか | できた。edge も Next.js も溜めず、印を外しても件ごとに届いた（`no-transform` がないと gzip で包まれた）。構造化した出力は JSON が流れるので、`summary` の値を取り出す処理と、`properties` の順番（Go の map は名前の順）が要った（2）|
| `unchecked` を後で判定し直せるか | 期限つきで借りる係で、2 台が重ならずに 20 件を 16 秒で判定し、block 4 件を隠した。借りる期限は 1 周の持ち時間より長くする（3）|
| サーキットブレーカーで、落ちている間に毎回待たせないようにできるか | 1.4 秒 → 3〜6ms。開いている間は係も借りない。代わりに戻ってから最大 30 秒は判定しない（4）|
| 人の確認を挟む画面 | 表で要求ごとに権限を引き、外せばすぐ 403。決めた記録は足すだけで、同時の決定も記録の順と効いた順が一致した。残す・隠すの 2 つで扱えない種類（自傷の心配）があった（5）|

この day の料金は約 $0.05（キャッシュ 約 $0.015・ストリーミング 約 $0.03・判定し直し 約 $0.001。ブレーカーと人の確認は偽の Claude と DB だけ）。

## 後片付け

- 実験の口 `LAB_AI_CACHE` を外した。ストリームの塊の時刻のログ（`claude stream`）は、最初の字が遅い時の切り分けに使うので残した
- 判定し直す係の 1 周（`recheck`）とブレーカーの開閉（`ai breaker open`・`closed`）はログに出る
- 手元のコンテナ（api・api2・lb・redis・web・edge・db など）は `docker compose --profile web --profile lb down` で止めた（DB のボリュームは残す）。`day067/node_modules`（Playwright）は `.gitignore` 済み
