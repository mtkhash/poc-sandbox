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
