# day6: URL短縮サービス（React + Go API + PostgreSQL / Docker Compose）

長いURLから短いコードを発行し、`/{code}` で元のURLへリダイレクトするサービス。day4・day5はコンテナ1つだったので、今回は**3つのコンテナ（フロント・API・DB）をDocker Composeでまとめて起動**する。初めてのDB（永続化）とReactも扱う。day7〜day12は、このアプリを土台にしている。

## ステータス

完了（2026-09-26）

## 構成

```
ブラウザ
  └─ web（nginx: Reactのビルド結果を配り、/api と /{code} を api へ転送）
       └─ api（Go: 発行・一覧・削除・リダイレクト）
            └─ db（PostgreSQL: データはボリュームに保存）
```

| サービス | イメージ | ホストへの公開 |
|---|---|---|
| web | nginx:1.30-alpine（自前ビルド、62 MB） | `0.0.0.0:8080`（外からの入口はここだけ） |
| api | scratch（自前ビルド、10.4 MB） | `127.0.0.1:8081`（Viteの開発サーバーからつなぐ用） |
| db | postgres:18-alpine | `127.0.0.1:5432`（開発用） |

```bash
cd day006
docker compose up -d --build   # http://localhost:8080
cd web && npm run dev          # 開発中は http://localhost:5173（Viteが /api などを 127.0.0.1:8081 へ転送）
```

## API

| メソッド | パス | 内容 |
|---|---|---|
| `POST` | `/api/links` | `{"url": "https://..."}` から短縮コードを発行（201）。`"expiresInSeconds": 60` で有効期限（day11。省略すると無期限） |
| `GET` | `/api/links` | 一覧（新しい順） |
| `DELETE` | `/api/links/{code}` | 削除（204） |
| `GET` | `/{code}` | 元のURLへ302でリダイレクトし、クリック数を+1。期限切れは404 |
| `GET` | `/healthz` | ヘルスチェック |

期限切れのリンクは、リダイレクトしなくなるだけで行は残る。行を消すのはバッチ `api cleanup`（day11。サーバーと同じバイナリのサブコマンド）:

```bash
docker compose run --rm --no-deps api cleanup   # 期限切れの行を消して終わる。失敗したら終了コード1

# 定期実行（どちらか1つ）。compose.cleanup.yaml を重ねる
docker compose -f compose.yaml -f compose.cleanup.yaml --profile cron up -d --build   # BusyBoxのcrondで毎分
docker compose -f compose.yaml -f compose.cleanup.yaml --profile loop up -d --build   # 実行 → 60秒待つ、を繰り返す
```

## スキーマの変更（day11〜）

テーブルの定義は `db/migrations/` に番号順のSQLで置く。PostgreSQLの公式イメージは、**ボリュームが空の最初の起動の時だけ**ここを流すので、今あるボリュームには新しいファイルを手で流す:

```bash
docker compose exec -T db psql -U app -d shortener -v ON_ERROR_STOP=1 -f - < db/migrations/002_expires_at.sql
```

どこまで流したかの記録はないので、どのファイルも何度流しても同じ結果になるように書く（`IF NOT EXISTS`）。

## 決めたこと

| 項目 | 決めたこと | 理由 |
|---|---|---|
| API | Goの標準ライブラリの `net/http` | Go 1.22からの `GET /{code}` のルーティングで、外部のルーターが要らない |
| フロント | React（Vite 8 / React 19 / TypeScript 6） | APIのレスポンスの形を型で書ける |
| リダイレクト | 302（一時的） | 301（恒久的）はブラウザにキャッシュされ、2回目からサーバーに来ないので、クリック数を数えられない |
| 短縮コード | 英数字62種 × 6文字を `crypto/rand` で | 連番だと他人のURLを推測できる。62^6 ≈ 568億通り。重なったら作り直す |

## ステップ1: Go API（メモリに保存）

保存先を `Store` インターフェース（`Create` / `List` / `Delete` / `Resolve`）にし、まずメモリ版を作った。ハンドラーは `Store` だけを知るので、ステップ2では `main.go` で差し替えるだけで済んだ。

- **ルーティングの優先順位**: `GET /{code}` と `GET /healthz` は両方当てはまるが、Go 1.22からの `ServeMux` は具体的な方を優先する（登録の順番は関係ない）
- **乱数の偏り**: `byte`（0〜255）を `% 62` すると、256が62で割り切れないので、先頭の8文字だけ出やすい。248以上を捨てて引き直した
- **リダイレクト先の確認**: `javascript:` などへ飛ばす踏み台にされないよう、`http`/`https` の絶対URLだけを受け付ける

## ステップ2: PostgreSQL + Docker Compose

`store_postgres.go`（pgx v5。ORMなしでSQLを書く）を足し、`DATABASE_URL` があればこちらを使う。`compose.yaml` は db のヘルスチェックが通ってから api を起動する。`docker compose down` ではボリュームが残り、作り直してもデータが残った（`-v` でボリュームごと消える）。

- **PostgreSQL 18でデータの置き場所が変わった**: `PGDATA` が `/var/lib/postgresql/18/docker` に。17以前の例にある `/var/lib/postgresql/data` にマウントすると、データがボリュームに入らず `down` で消える。`docker image inspect` で確かめた
- **`depends_on` だけでは足りない**: 「コンテナが起動した」までしか待たない。`condition: service_healthy` で、ヘルスチェックが通るまで待たせる
- **ヘルスチェックの `pg_isready` は `-h 127.0.0.1` を付ける**: 最初の起動の時、公式イメージは init.sql を流す間だけ、Unixソケットだけの一時サーバーを立てる。`-h` なしだとそれを見て ready と判定してしまう
- **サービス名がホスト名になる**: Composeが作るネットワークの中では `db` で引ける（コンテナの中の `localhost` はそのコンテナ自身）
- **クリック数は1文で増やす**: 読んで+1して書くと、同時のアクセスで数え漏れる。`UPDATE ... SET clicks = clicks + 1 ... RETURNING url` で、増やすのとURLを読むのを1文にした
- **`pgxpool.New` はつながない**: プールを作るだけで成功する。起動時に `Ping` しないと、`DATABASE_URL` の間違いに最初のリクエストまで気づけない
- **同じテストを2つの保存先に流す**: メモリ版とPostgreSQL版が同じ振る舞いをするかを確かめる。空の一覧で `nil` を返すと、JSONが `[]` ではなく `null` になることもテストした

## ステップ3: Reactでフロント

`App.tsx`（一覧の状態を持つ親。ウィンドウに戻った時に取り直す）・`ShortenForm.tsx`・`LinkList.tsx`・`api.ts`（通信と `Link` 型）。

**CORSではなくプロキシにした**: ページ（`:5173`）と別のオリジン（`:8080`）へのfetchは、相手が `Access-Control-Allow-Origin` を返さない限りブラウザが止める。開発中はViteの `server.proxy`、本番相当はnginxで、同じルール（`/api` と `/{6文字}` を api へ）で転送する。フロントは常に相対パス `/api/...` で、短縮URLもフロントと同じオリジンになり、APIにCORSの設定が要らない。Viteのプロキシは開発サーバーだけの機能で、ビルドした結果には入らない。

- **stateは書き換えずに作り直す**: `links.unshift(link)` ではなく `setLinks(prev => [link, ...prev])`。Reactは「前と別の配列か」で変化を判断する
- **`key={link.code}`**: 行の位置がずれても、どの行がどのデータか（「コピーしました」の表示）を取り違えない
- **useEffectの後片付け**: `focus` のリスナーは、effectの戻り値で外す。開発中はStrictModeがeffectをわざと2回動かすので、外し忘れると2重に登録される
- **fetchは404や500で例外を投げない**（例外は通信の失敗だけ）。`res.ok` を見る。204は本文がないので `res.json()` を呼ばない
- **gridの `1fr` ではみ出す**: `1fr` は中身の最小幅より縮まない。長いURLでスマホ幅からはみ出したので、`minmax(0, 1fr)` にして省略表示にした

## ステップ4: フロントもコンテナにして一括起動

`web/Dockerfile` は、`node:24-alpine` で `npm run build` → `nginx:1.30-alpine` にビルド結果だけをコピー（Node.jsは入らない）。

- **キャッシュの使い分け**: Viteのビルド結果はファイル名に中身のハッシュが入る（`index-BwUCs3bK.js`）ので、`/assets/` は1年キャッシュしてよい。`index.html` は名前が変わらないので `no-cache` にし、デプロイ後すぐ新しいJSを読ませる
- **scratch の api にはヘルスチェックを書けない**: シェルも `curl` もない。書くなら、Goのバイナリに「自分の `/healthz` を叩いて終了コードを返す」モードを足す
- **`.dockerignore` で `node_modules` を送らない**: 手元のものにはMac用のバイナリが入っている。コンテナの中で `npm ci` し直す

## ステップ5: 壊す実験

### 1. api を作り直すと、nginx は502

nginxは `proxy_pass http://api:8080;` の `api` を**起動時に1回だけ**名前解決し、そのIPを使い続ける。古いIPを別のコンテナで埋めてから api を作り直すと（新しいIPになる）、502になった。ログには古いIPへの `Connection refused`。今回は相手が8080で待っていなかったので502で済んだが、**別のサービスが同じポートで動いていたら、無関係なサービスにリクエストが届く**。

直し方: `resolver 127.0.0.11 valid=10s;`（コンテナから見たDockerのDNS）を書き、転送先を変数（`set $api http://api:8080;` → `proxy_pass $api;`）にした。変数の `proxy_pass` はリクエストのたびに名前を引くので、IPが変わっても追いかけた。day5のALBは、ターゲットの登録をALBが面倒を見ていた。

### 2. DBを止めると

| DBの状態 | 一覧・リダイレクト | 復旧 |
|---|---|---|
| `docker compose stop db`（止まる） | 0.002秒で500（`lookup db ... no such host`） | `start` すれば、api を再起動せずに戻る（pgxのプールがつなぎ直す） |
| `docker compose pause db`（固まって応答しない） | **返ってこない** | `unpause` で戻る |

止まるより、固まる方がたちが悪い。APIはDBの応答を待ち続け、利用者はnginxのタイムアウト（既定60秒）まで待たされる。直し方: リクエストのcontextに5秒の期限を付けるミドルウェア（`withTimeout`）を足した。pgxはcontextの期限を守るので、5秒で500になった（`context deadline exceeded`）。

`/healthz` はDBが止まっていても200を返す。ECSやCloud Runのヘルスチェックは、失敗したコンテナを**再起動**するので、DBまで見ると「DBが落ちただけで、APIのコンテナが全部再起動され続ける」（再起動してもDBは直らない）。「プロセスが生きているか（liveness）」と「リクエストを受けられるか（readiness。DBまで見る）」は分ける。今の `/healthz` は前者。

### 3. `down -v` でデータは消えるか

消える。空のボリュームで起動したので、`init.sql` がもう一度動いてテーブルが作り直された。init.sql は空の時しか動かないので、後からテーブルの定義を変えても、今あるボリュームには入らない（→ day11で `db/migrations/` にした）。

## まとめ

| | day4（QRコードAPI） | day6（URL短縮） |
|---|---|---|
| 構成 | Goのバイナリ1つ（HTMLを埋め込み） | web / api / db の3コンテナ |
| コンテナ間の通信 | なし | サービス名がホスト名。ただし**作り直すとIPが変わる** |
| 起動の順番 | 考えなくてよい | `condition: service_healthy` で「使える」まで待つ |
| データ | 持たない | ボリューム。`down` では残り、`down -v` で消える |
| 壊れ方 | プロセスが落ちる | 相手が止まる（すぐ500）・固まる（返ってこない）・居場所が変わる（502） |

コンテナが複数になると、**相手がいない・遅い・引っ越した時にどうするか**を決める必要が出る。実験1と2は、ふだんは正常に動いていて、壊して初めて見えた。

day5より分量は同じくらいでも、ずっと楽だった。手元で完結し（IAM・VPC・費用がない、何度でもやり直せる）、確かめるまで数秒で、エラーが `docker compose logs` に直接出るため。day5の重さの大半は、アプリではなくクラウドの部品の多さと確かめにくさだった。

やらなかったこと: クラウドへのデプロイ（Cloud SQL / RDS、接続情報をシークレットに）、DBまで見る `/readyz`、フロントのテスト（Vitest + Testing Library）。

## 後片付け（2026-09-26）

`docker compose down -v --rmi local` で、コンテナ・ネットワーク・ボリューム・ビルドしたイメージを消した。
