# day19: MEAN / MERN（Express + MongoDB + React）で掲示板

Webスタックの変遷の5つ目（2010年代）。day15〜18 と同じ掲示板を、**フロントからDBまで JavaScript** で作り直す。サーバーは HTML ではなく JSON を返し、描画（＝エスケープ）はブラウザの React が受け持つ。DB はスキーマのない MongoDB。基準線は day18（Laravel）と day14（Go）。

## ステータス

進行中（2026-10-16〜）

## 位置づけ

- nginx（8087）→ Express（3000。外には出さない）→ MongoDB（27018）。day18 の Rails・Django と同じく、常駐するアプリの前に nginx が `proxy_pass` で立つ
- Docker Compose で手元だけ（`127.0.0.1`）

## 進め方

1=準備（nginx + Express + MongoDB）と一覧API、2=投稿・削除キー・ページング・検証、3=React（Vite）の画面・エスケープとXSS、4=イベントループ（重い処理で全員が待つか）、5=CSRF・NoSQLインジェクション、6=横並びの比較・まとめ

## ステップ1: 準備と一覧API

**Express 5.3**・MongoDB ドライバー **7.7**（Mongoose は使わない）・Node.js **24**（LTS）・**MongoDB 8.3**。`node_modules/` は 76 パッケージ・12MB（day18 の Laravel の `vendor/` は 69MB）。lock ファイルはコンテナで作った（手元の npm は使わない）。

```sh
docker run --rm -v "$PWD/api":/app -w /app node:24-alpine npm install --package-lock-only
docker compose up -d --build
curl localhost:8087/api/posts
```

**サーバー（[api/server.js](api/server.js)）**: 起動時に `MongoClient` で1回つなぎ、その接続プールをプロセスが生きている間ずっと使い回す（day17 の PHP-FPM はリクエストごとに PDO でつないでいた）。`GET /api/posts` は新しい順に20件を JSON で返す。`projection` で除かないと `delete_key_hash` まで返る（day18 の `select` と同じ注意）。応答には `X-Powered-By: Express` が付いて、使っている技術が外から分かる。

**Express が足すもの（素の `node:http` と比べた）**: ルーティング・`res.json()`・例外の受け止め。素の `node:http` でハンドラーが例外を投げると、**プロセスごと終了**し、他の利用者のリクエストにも応えなくなった（PHP は1リクエストだけが失敗する）。Express 5 は、async の中の例外も受け止めて 500 にする。ただし既定のエラー画面と 404（`Cannot GET /nope`）は JSON の API でも HTML で返す。`NODE_ENV` を設定しないと development 扱いになり、500 の画面にスタックトレース（ファイルのパス入り）が出た。`NODE_ENV=production` なら `Internal Server Error` だけになった（day18 の `APP_DEBUG` に当たる）。

**DB（[db/init/01_users.js](db/init/01_users.js)）**: 初回の起動時に mongosh が1回だけ実行する。テーブルの定義（CREATE TABLE）はなく、45件を `insertMany` した時点でコレクションができる。

| | day18（MySQL） | day19（MongoDB） |
|---|---|---|
| 認証 | 常に必要 | `MONGO_INITDB_ROOT_USERNAME` を渡した時だけ有効。認証なしの `find` は `Command find requires authentication` |
| アプリのユーザー | `SELECT, INSERT, UPDATE, DELETE` だけ | 組み込みの `readWrite`。**`drop()` でコレクションを丸ごと消せた**（これより狭くするには、自分でロールを作る） |
| 主キー | `AUTO_INCREMENT`（1, 2, 3…） | ObjectId（12バイト。先頭4バイトが作成時刻の秒） |
| 接続先 | `DATABASE_URL` など | `mongodb://user:pass@db:27017/bbs?authSource=bbs`（ユーザーを作った DB を `authSource` で指定） |

ObjectId は、だいたい作った順に増えるので、`_id` の降順で新しい順に並ぶ。ただし、作成時刻はクライアント側で決まる。シードでは `created_at` を過去にずらしたが、`_id` の時刻は実際に入れた時刻（`getTimestamp()` → 投入した瞬間）になった。並べ替えに使うのは `_id`、表示に使うのは `created_at`、と分けて考える。
