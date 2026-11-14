# day59: SNS: 止めずに出す

## ステータス

進行中

SNS（[products/sns/](https://github.com/mtkhash/poc-sandbox/tree/day59/products/sns/)）を、利用者に失敗を見せずに出し直す。graceful shutdown、expand/contract のマイグレーション、CSP（SNS の改善案）と、アプリのロジックの外側（同じ上限を層ごとに・Cookie の属性・気にしなくてよかった部分。IDEAS.md）。

## 進め方

1=今の止め方を測る、2=Go の graceful shutdown、3=web（Node）の止め方、4=expand/contract、5=CSP、6=ロジックの外側、7=まとめ。

```sh
cd day059/lab && ln -sfn ../../day057/lab/node_modules node_modules   # k6 の道具は day57 のもの
# 種は day057/lab/seed.sql。setup で 20 人がログインするので、ログインの回数の上限を上げて起こす
ANTHROPIC_API_KEY= LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000 docker compose --profile web up -d --wait api web edge
bash step1.sh single 1     # 10 秒目に restart api（1台）
ANTHROPIC_API_KEY= LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000 GO_API_URL=http://lb:8080 \
  docker compose --profile lb --profile web up -d --build --wait api api2 lb web
bash step1.sh lb 1         # 10 秒目に api、25 秒目に api2 を restart
python3 stats.py out1/*    # 集計（out1/result.txt）
```

## ステップ1: 今の止め方を測る

[step1.js](lab/step1.js)（k6、開いたモデル、30 秒）で、Go 側へ `GET /timeline` 180 RPS と `POST /posts` 20 RPS、画面（edge 経由の `GET /`）へ 20 RPS をかけた。Go 側の宛先は、1台なら api（:8101）、2台なら lb（:8103）。10 秒目に `docker compose restart api` を実行し、2台の時は 25 秒目に api2 も同じようにした（[step1.sh](lab/step1.sh)）。画面は殻を先に返す（Cache Components）ので、Go が落ちていても 200 になる。そのため、本文に投稿がない応答を失敗として数えた。

| 条件 | 失敗（総数 6,600） | 内訳 | 失敗の幅 | restart | ExitCode |
|---|---|---|---|---|---|
| 1台 ① | 244 | EOF 106・refused 123・画面 15 | 1.13s（画面 3.0s） | 1.01s | 143 |
| 1台 ② | 104 | EOF 63・refused 36・画面 5 | 0.48s | 0.70s | 143 |
| 2台 ①② | 0・0 | ― | ― | 0.70〜0.86s | 143 |

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| 1台の失敗 | 150〜300 件、ほぼ ECONNREFUSED | 104・244 件。EOF が約半分 |
| 2台の失敗 | 0〜5 件の 502 | 0 件。lb が切られた GET を 4〜5 件振り直していた |
| stop にかかる時間 | 1 秒未満 | SIGTERM から終了まで 0.17〜0.28 秒 |

- **Go は SIGTERM で何もせずに終わる**: 終了コードは 143（128 + 15）で、ログには終わりの行が残らない。止まってから新しい Go が待ち受けを始めるまでが空白で、合わせて 0.5〜1.1 秒あった。この間の失敗は2種類で、出る時間が分かれた
  - refused: 古い Go が終わってから、新しいコンテナが起動するまで
  - EOF: SIGTERM の直後から、新しい Go が待ち受けを始めるまで（新しいコンテナが起動してから 0.13〜0.38 秒）。Docker Desktop のポートの中継が接続を受けてから閉じるため
- **画面では、壊れ方が利用者に見えない**: 状態は 200 のまま、中身がエラーの画面になった。web のログには `ECONNREFUSED` と `getaddrinfo ENOTFOUND api` が残った。止まっている間はコンテナの名前も引けない
- **2台なら、nginx が隣の台に振り直して失敗が 0 になった**: 処理中の要求を切られた時のエラーは `recv() failed (104: Connection reset by peer)` と `upstream prematurely closed connection` で、2回で 9 件あった。どれも GET だったので、送った後でも冪等として振り直された。切られた台は、既定の `max_fails=1`・`fail_timeout=10s` で 10 秒外れた。POST は 10% で、切られた瞬間に処理中のものがなかった。運がよかっただけで、POST が切られれば失敗になる

## ステップ2: Go の graceful shutdown

[shutdown.go](https://github.com/mtkhash/poc-sandbox/blob/day59/products/sns/api/shutdown.go) は、SIGTERM を受けると次の順に止める。

1. `GET /readyz` を 503 にする
2. `SHUTDOWN_DRAIN`（既定 0）だけ待つ
3. `Shutdown`（`SHUTDOWN_TIMEOUT` 既定 25s）を呼び、処理中の要求が終わるのを待つ
4. `RegisterOnShutdown` で SSE を閉じさせる（`Hub.Close`。閉じた後に来た購読には、閉じた channel を返す）
5. `serve` から戻り、main の defer で pool と OTel を片付ける

Compose の `stop_grace_period` は 30s にした（`API_STOP_GRACE`）。比べるための口 `LAB_SHUTDOWN` は、`kill` で今までどおり、`plain` で SSE を閉じない。

測り方は [step2.sh](lab/step2.sh)。ステップ1の負荷に、次を足した。

- `LAB_SLOW_PATH=/posts LAB_SLOW=300ms`: 投稿と、いいねの PUT・DELETE が遅くなる
- [step2/main.go](lab/step2/main.go): lb 経由の SSE を 50 人分張る。切れたら `Last-Event-ID` を付けて張り直す。別の1人が、その 50 人の投稿にいいねを付けては外す
- `NOTICE_REDIS_URL`: 知らせを台をまたいで届ける

そのうえで、2台を 10 秒目と 25 秒目に順に restart し、各条件を2回測った（[out2/result.txt](lab/out2/result.txt)）。

| 条件 | 失敗 | restart（api / api2） | ExitCode | Go の待ち | SSE の張り直し（平均）・取りこぼし |
|---|---|---|---|---|---|
| A 即死 | POST 502 が 7・8 | 0.5〜0.7s | 143 | ― | 約 120ms・0 |
| B Shutdown だけ、猶予 10s | **1,106**・0 | 10.6s / 7.8s | **137** / 0 | api は SIGKILL | 約 110ms・0 |
| C SSE も閉じる | 0・0 | 0.76〜1.23s | 0 | 0.27〜0.54s | 120〜144ms・0 |
| D C ＋ drain 5s | 0・0 | 5.5〜5.9s | 0 | 5.0〜5.6s | 121〜456ms・0 |
| 1台で C | 255・183 | 0.96〜1.09s | 0 | 0.28s | 0.94〜1.3s・0 |

| 確かめたこと | 予想 | 結果 |
|---|---|---|
| A の失敗 | POST 502 約 12 件 | 7・8 件、POST だけ。PUT・DELETE・GET は振り直された |
| B | 失敗 0、stop 約 10s、137 | stop 10.0s で SIGKILL、137。1回は **1,106 件**が失敗 |
| C | 失敗 0、stop 約 0.3s、取りこぼし 0 | 失敗 0、Go の待ちは 0.27〜0.54s（遅い POST の分）、取りこぼし 0 |
| D | C と同じ | 失敗は同じ 0。restart が 5 秒延びただけ |
| 1台で C | ステップ1と同じくらい | 183・255 件（ステップ1は 104・244 件） |

- **A では POST だけが失敗した**: nginx は、送った後の要求を冪等なメソッドの時だけ隣の台で読み直す。GET に加えて PUT・DELETE（いいね）も振り直された。予想より少ないのは、SIGTERM の瞬間に処理中の POST が、20 RPS × 0.3s の計算より少なかったため
- **B は、待つだけでは逆に悪くなりうる**: SSE が返さないので、Shutdown は待ち続け、10 秒目に SIGKILL された（137）。その 10 秒間、待ち受けを閉じたまま、プロセスは生きていた。lb はつなぐたびに refused を受け、その台を `fail_timeout=10s` で外し続けた。B-1 では、そこへ api2 を止めたので両方の台が外れ、`no live upstreams` で 502 が 25,728 件、k6 の失敗が 1,106 件になった。B-2 は同じ設定で 0 件で、たまたま外れが延びなかった。api2 の側は、SSE のクライアントが計測の終わりに自分から閉じたので、0 で終わった
- **C は、長い接続に終わりを伝えれば速く止まる**: SSE は閉じられてから約 120〜200ms で隣の台に張り直した。day56 の `Last-Event-ID` の出し直しで、取りこぼしは 0 だった。終了コードも 0 になり、「止め始めました」「処理中を待ち終えました（took）」がログに残る
- **drain は、この構成では要らなかった**: lb（nginx OSS）は `/readyz` を見ていない。接続も毎回新しく張るので、待ち受けを閉じた後に来た要求は refused になる。まだ何も送っていないので、POST も隣へ振り直される。drain が意味を持つのは、LB が readiness を見て外すまでに時差がある構成（Kubernetes の Endpoints など）
- **1台では救えない**: graceful shutdown が救うのは処理中の要求だけ。止まってから次の Go が待ち受けるまでの空白（約 1 秒）の失敗は、ステップ1と同じく残った
