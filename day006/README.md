# day6: URL短縮サービス（React + Go API + PostgreSQL / Docker Compose）

長いURLを渡すと短いコードを発行し、`/{code}` にアクセスすると元のURLへリダイレクトするサービス。day4まではコンテナ1つ、day5はそれをクラウドで動かしただけだったので、今回は**複数コンテナ（フロント・API・DB）をDocker Composeでまとめて起動**する。あわせて、これまで未経験の**永続化（DB）**と**React**を扱う。

## ステータス

完了（2026-09-26）: Go API（メモリ → PostgreSQL）、React、Docker Composeによる3コンテナ（web / api / db）の一括起動まで実装し、壊す実験3つ（うち2つで見つかった問題を修正）を実施。`docker compose down -v` で片付け済み

## 構成

```
ブラウザ
  └─ web（nginx: Reactのビルド成果物を配信、/api と /{code} はapiへ転送）
       └─ api（Go: 短縮URLの発行・一覧・削除・リダイレクト）
            └─ db（PostgreSQL: データはボリュームに保存）
```

```
day006/
├── api/           Go API
├── web/           React（Vite + TypeScript）
├── compose.yaml   web + api + db
└── README.md
```

## API

| メソッド | パス | 内容 |
|---|---|---|
| `POST` | `/api/links` | `{"url": "https://..."}` を受け取り、短縮コードを発行（201）。`"expiresInSeconds": 60` で有効期限を付けられる（day11。省略すると無期限） |
| `GET` | `/api/links` | 発行済みの一覧（新しい順） |
| `DELETE` | `/api/links/{code}` | 削除（204） |
| `GET` | `/{code}` | 元のURLへリダイレクト（302）し、クリック数を+1。期限切れは404 |
| `GET` | `/healthz` | ヘルスチェック（Composeのhealthcheck用） |

期限切れのリンクは、リダイレクトはされなくなるが行は残る（一覧にも出る）。行を消すのはバッチ `api cleanup`（day11）で、サーバーと同じバイナリのサブコマンド:

```bash
docker compose run --rm --no-deps api cleanup   # 期限切れの行を消して終了する。失敗したら終了コード1
```

定期実行は、Composeに重ねる [compose.cleanup.yaml](compose.cleanup.yaml) で起動できる（day11。2つの方式を profile で分けている。どちらか1つだけ起動する）:

```bash
docker compose -f compose.yaml -f compose.cleanup.yaml --profile cron up -d --build   # BusyBoxのcrondで毎分0秒に実行
docker compose -f compose.yaml -f compose.cleanup.yaml --profile loop up -d --build   # 実行 → 60秒待つ を繰り返す
docker compose -f compose.yaml -f compose.cleanup.yaml logs cleanup-cron              # 結果（loopなら cleanup-loop）
```

## スキーマの変更（day11〜）

テーブル定義は `db/migrations/` に番号順のSQLで置く。PostgreSQL公式イメージは**ボリュームが空の初回起動時だけ**ここを名前順に流すので、既存のボリュームには新しいファイルを手で流す:

```bash
docker compose exec -T db psql -U app -d shortener -v ON_ERROR_STOP=1 -f - < db/migrations/002_expires_at.sql
```

どこまで流したかを記録する仕組みはないので、どのファイルも何度流しても同じ結果になるように書く（`IF NOT EXISTS`）。順番の管理や適用済みの記録が必要になったら、goose・golang-migrateなどのマイグレーションツールに移す。

## 進め方

1. **Go API（メモリ保存）**: まずはDBなしで、保存先をインターフェースで切り替えられる形にして動かす
2. **PostgreSQLに切り替え + Compose（api + db）**: `depends_on` とヘルスチェックによる起動順、ボリュームによる永続化
3. **Reactでフロント**: 開発中はViteのプロキシでAPIにつなぐ（CORSを回避する方法の比較）
4. **フロントもコンテナ化**: nginxでReactを配信し、`docker compose up` 一発で全体を起動
5. **実験**: DBコンテナを消してもデータが残るか、DBを止めたらAPIはどうなるか

## 事前に決めたこと（2026-09-26）

| 項目 | 決定 | 理由 |
|---|---|---|
| 題材 | URL短縮サービス | 案A（day4のQRアプリをReact化）より、DBが必須な分Composeを使う必然性がある。アイデアメモに残していた「永続化」の題材 |
| API | Go（標準ライブラリの `net/http`） | day4で書いたGoの続き。Go 1.22以降のルーティング（`GET /{code}`）で外部ルーターは不要 |
| DB | PostgreSQL | 定番のRDB。Composeでの起動順・ボリュームを体験する |
| フロント | React（Vite + TypeScript） | 型があるとAPIのレスポンスの形をフロントでも表現できる |
| リダイレクトのステータス | 302（一時的） | 301（恒久的）はブラウザにキャッシュされ、2回目以降はサーバーに来ないためクリック数を数えられない |
| 短縮コード | 英数字（62種）6文字をランダム生成（`crypto/rand`） | 連番だと他人の短縮URLを推測できてしまう。62^6 ≈ 568億通りあり、衝突したら作り直す |

## ステップ1: Go API（メモリ保存）（2026-09-26）

`api/` に標準ライブラリだけで実装（外部依存なし）。保存先は `Store` インターフェース（`Create` / `List` / `Delete` / `Resolve`）で抽象化し、まずはメモリ版の `MemoryStore` を作った。ハンドラーは `Store` にしか依存しないので、ステップ2ではPostgreSQL版を作って `main.go` で差し替えるだけで済む。

```bash
cd day006/api
go test ./...   # 作成→リダイレクト、クリック数、新しい順、削除、不正な入力、404
go run .        # PORT未指定なら8080
```

```bash
$ curl -X POST localhost:8080/api/links -d '{"url":"https://github.com/golang/go/issues?q=is%3Aopen"}'
{"code":"GPVSMJ","url":"https://github.com/golang/go/issues?q=is%3Aopen","clicks":0,"createdAt":"2026-09-26T01:25:51.68626Z"}

$ curl -o /dev/null -w "%{http_code} -> %{redirect_url}\n" localhost:8080/GPVSMJ
302 -> https://github.com/golang/go/issues?q=is%3Aopen

$ curl -X POST localhost:8080/api/links -d '{"url":"javascript:alert(1)"}'
{"error":"http:// または https:// で始まるURLを指定してください"}
```

### 気づいたこと

- **ルーティングの優先順位**: `GET /{code}`（ワイルドカード）と `GET /healthz` が両方マッチしうるが、Go 1.22以降の `ServeMux` は「より具体的なパターン」を優先するので、登録順を気にせず `/healthz` が勝つ
- **乱数の偏り**: `byte`（0〜255）を `% 62` すると、256は62で割り切れないため先頭の8文字（`0`〜`7`）だけ出やすくなる。62の倍数（248）以上の値は捨てて引き直すことで一様にした
- **リダイレクト先の検証**: 何でも受け付けると `javascript:` や別スキームのURLへ飛ばす踏み台にされるので、`http` / `https` の絶対URLだけ許可
- **一覧の並び順**: mapは順序を持たないので作成日時でソートしていたが、同じ時刻になるとテストで順序がぶれうる。作成順のスライスを別に持って逆順にたどる形にした（PostgreSQLでは連番の `id` で並べる予定）

## ステップ2: PostgreSQL + Docker Compose（2026-09-26）

- `api/store_postgres.go`: `Store` のPostgreSQL版（ドライバはpgx v5、ORMなしでSQLを直接書く）。`DATABASE_URL` があればこちら、なければメモリ版を使う
- `db/init.sql`: テーブル定義。PostgreSQL公式イメージが初回起動時だけ自動実行する
- `api/Dockerfile`: day4と同じマルチステージビルド + scratch（10.4MB。day4のQR APIは6.55MBで、pgxの分だけ増えた）
- `compose.yaml`: db と api を定義。dbのhealthcheckが通ってからapiを起動する

```bash
cd day006
docker compose up -d --build
docker compose ps                     # db が (healthy) になってから api が起動する
docker compose exec db psql -U app -d shortener -c 'SELECT * FROM links'
docker compose down                   # コンテナとネットワークは消えるが、ボリュームは残る
docker compose down -v                # ボリュームごと消す（データも消える）

# ストアのテストをPostgreSQLに対しても流す（テーブルを空にするので注意）
cd api && TEST_DATABASE_URL=postgres://app:app@localhost:5432/shortener go test ./...
```

### 動作確認

```bash
$ curl -X POST localhost:8080/api/links -d '{"url":"https://www.postgresql.org/docs/18/"}'
{"code":"HPYVlv","url":"https://www.postgresql.org/docs/18/","clicks":0,"createdAt":"2026-09-26T01:34:02.558854Z"}

$ docker compose exec db psql -U app -d shortener -c 'SELECT * FROM links'
 id |  code  |                 url                 | clicks |          created_at
----+--------+-------------------------------------+--------+-------------------------------
  1 | HPYVlv | https://www.postgresql.org/docs/18/ |      1 | 2026-09-26 01:34:02.558854+00

$ docker compose down && docker compose up -d
$ curl localhost:8080/api/links      # コンテナを作り直してもデータが残っている
[{"code":"HPYVlv","url":"https://www.postgresql.org/docs/18/","clicks":1,...}]

$ docker compose logs db
PostgreSQL Database directory appears to contain a database; Skipping initialization
```

### 気づいたこと

- **PostgreSQL 18でデータの置き場所が変わった**: `PGDATA` が `/var/lib/postgresql/18/docker` になり、イメージのVOLUMEも `/var/lib/postgresql` に変わった。ネット上の多くの例（17以前）にある `/var/lib/postgresql/data` にマウントすると、データがボリュームに入らず `down` で消える。`docker image inspect` で `PGDATA` を確認してから親ディレクトリにマウントした
- **healthcheckは `-h 127.0.0.1` でTCP経由にする**: 初回起動時、公式イメージはinit.sqlを流す間だけUnixソケットのみで一時サーバーを立てる。`pg_isready` を `-h` なしで使うとこの一時サーバーを見て「ready」と判定し、init.sqlの途中でapiが起動してしまう可能性がある
- **`depends_on` だけでは足りない**: 単に `depends_on: [db]` と書くと「dbコンテナが起動した」時点でapiが動き出し、PostgreSQLが接続を受け付ける前につなぎに行って失敗する。`condition: service_healthy` でhealthcheckが通るまで待たせる
- **サービス名がホスト名になる**: Composeはプロジェクトごとにネットワーク（`day6_default`）を作り、その中ではサービス名 `db` で名前解決できる。`DATABASE_URL` の接続先が `localhost` ではなく `db` になるのはこのため（コンテナの中の `localhost` はそのコンテナ自身）
- **クリック数の更新は1文で**: 「SELECTで読んで+1してUPDATE」だと同時アクセスでカウントが抜ける。`UPDATE ... SET clicks = clicks + 1 ... RETURNING url` で加算とURL取得を1文で行い、原子的にした（メモリ版はMutexで同じことをしている）
- **`pgxpool.New` は接続しない**: プールを作るだけで成功するので、起動時に `Ping` しないとDATABASE_URLの誤りに最初のリクエストまで気づけない
- **共通テスト**: `store_test.go` の `testStore` をメモリ版・PostgreSQL版の両方に流し、同じ振る舞いをすることを確認。空の一覧で `nil` を返すとJSONが `[]` ではなく `null` になるので、それもテストに入れた

## ステップ3: Reactでフロント（2026-09-26）

`npm create vite@latest web -- --template react-ts` で雛形を作り（Vite 8 / React 19 / TypeScript 6）、雛形はそのまま一度コミットしてから自分の実装を載せた（差分で自分の変更だけを追えるように）。

| ファイル | 内容 |
|---|---|
| `web/src/api.ts` | APIとの通信と `Link` 型（Goの構造体のJSONタグに合わせる） |
| `web/src/App.tsx` | 一覧の状態を持つ親。初回表示時とウィンドウに戻ってきた時に一覧を取り直す |
| `web/src/ShortenForm.tsx` | URL入力フォーム。送信中・エラーの状態はフォーム自身が持つ |
| `web/src/LinkList.tsx` | 一覧とコピー・削除ボタン。「コピーしました」の表示は行ごとの状態 |
| `web/vite.config.ts` | 開発サーバーのプロキシ（`/api` と `/{6文字}` をapiへ転送） |

```bash
cd day006
docker compose up -d        # db + api（8080）
cd web && npm run dev       # http://localhost:5173
```

### CORSではなくプロキシにした

ブラウザは、ページ（`localhost:5173`）と別のオリジン（`localhost:8080`）へのfetchを、相手が `Access-Control-Allow-Origin` を返さない限りブロックする（CORS）。解決方法は2つある。

| | API側でCORSを許可する | 同じオリジンに見せる（プロキシ） |
|---|---|---|
| やり方 | GoでCORSヘッダーを返す（`OPTIONS` のプリフライトにも対応） | 開発中はViteの `server.proxy`、本番はnginxが `/api` をapiへ転送 |
| フロントのURL | `http://localhost:8080/api/...` を環境ごとに切り替える | 常に `/api/...`（相対パス） |
| 短縮URL | APIのオリジン（`:8080/{code}`）になる | フロントと同じオリジン（`:5173/{code}`） |

今回はプロキシにした。ステップ4のnginxでも同じルール（`/api` と `/{6文字}` をapiへ）で転送するので、**開発と本番で構成の形が揃い、APIにCORSの設定が要らない**。Viteのプロキシは開発サーバー（`npm run dev`）だけの機能で、`npm run build` の成果物には含まれない点に注意。

```bash
$ curl -o /dev/null -w "%{http_code} -> %{redirect_url}\n" localhost:5173/PlK2LU   # 6文字 → apiへ転送
302 -> https://react.dev/learn
$ curl -o /dev/null -w "%{http_code}\n" localhost:5173/src/main.tsx                 # Vite自身が返す
200
```

### 気づいたこと

- **stateは書き換えずに作り直す**: 発行した1件を一覧に足す時は `links.unshift(link)` ではなく `setLinks(prev => [link, ...prev])`。Reactは「前と別の配列か」で変化を判断するので、同じ配列を書き換えても再描画されない
- **`key`**: 一覧の各行に `key={link.code}` を付ける。先頭への追加や削除で行の位置がずれても、Reactがどの行がどのデータかを見分けて、各行の状態（「コピーしました」の表示）を取り違えない
- **useEffectの後片付け**: ウィンドウに戻った時（`focus`）に一覧を取り直すリスナーは、effectの戻り値で外す。開発中はStrictModeがeffectをわざと2回実行するので、外し忘れると二重登録になる
- **lintの `react/set-state-in-effect`**: effectから呼ぶ関数の中でstateを更新すると、oxlintが「effect内で同期的にsetStateしている」と警告する。実際はawaitの後で更新していたが、`then` / `catch` の中で更新する書き方に変えて、応答を待ってから更新することをlintにも分かる形にした
- **fetchは404や500では例外を投げない**: 例外になるのは通信自体の失敗だけなので、`res.ok` を見てAPIの `{"error": "..."}` を取り出す。204は本文がないので `res.json()` を呼ばない
- **gridの `1fr` ではみ出す**: `1fr` は「中身の最小幅より縮まない」ので、`white-space: nowrap` の長いURLがあるとスマホ幅で横にはみ出した。`minmax(0, 1fr)` にして省略表示（…）にした
- **headless Chromeの最小幅**: スマホ幅の確認で `--window-size=390,...` を指定しても、実際の描画幅は500pxだった（`innerWidth` で確認）。幅390pxのiframeに入れて撮り直した

## ステップ4: フロントもコンテナ化して一括起動（2026-09-26）

- `web/Dockerfile`: マルチステージビルド。`node:24-alpine` で `npm run build` → `nginx:1.30-alpine` にビルド成果物（`dist/`）だけをコピー（62MB。Node.jsは実行用イメージに入らない）
- `web/nginx.conf`: Reactの画面を配信し、`/api/` と `/{6文字}` をapiへ転送（Viteの `server.proxy` と同じルール）
- `compose.yaml`: webを追加。**外からの入口はweb（`localhost:8080`）だけ**にし、apiはViteの開発サーバーから直接つなぐ用に `127.0.0.1:8081` へ限定公開（day5でALBだけを公開してECSのタスクを直接見せなかったのと同じ考え方）

```bash
cd day006
docker compose up -d --build   # http://localhost:8080
docker compose ps
```

| サービス | イメージ | ホストへの公開 | 役割 |
|---|---|---|---|
| web | nginx:1.30-alpine（自前ビルド、62MB） | `0.0.0.0:8080` | 画面の配信、`/api` と短縮URLをapiへ転送 |
| api | scratch（自前ビルド、10.4MB） | `127.0.0.1:8081`（開発用） | 短縮URLの発行・一覧・削除・リダイレクト |
| db | postgres:18-alpine | `127.0.0.1:5432`（開発用） | データの保存（ボリューム `db-data`） |

開発時の2通りの起動方法:

```
本番相当:  ブラウザ → web(nginx :8080) ─┬→ dist/（React）
                                        └→ api(:8080) → db
開発中:    ブラウザ → Vite(:5173) ──────┬→ src/（React、保存すると即反映）
                                        └→ api(127.0.0.1:8081) → db
```

### 動作確認

```bash
$ curl -o /dev/null -w "%{http_code} cache=%header{cache-control}\n" localhost:8080/
200 cache=no-cache
$ curl -o /dev/null -w "%{http_code} cache=%header{cache-control}\n" localhost:8080/assets/index-BwUCs3bK.js
200 cache=public, max-age=31536000, immutable
$ curl -X POST localhost:8080/api/links -d '{"url":"https://nginx.org/en/docs/"}'
{"code":"ARPk9t","url":"https://nginx.org/en/docs/","clicks":0,"createdAt":"2026-09-26T01:57:49.700312Z"}
$ curl -o /dev/null -w "%{http_code} -> %{redirect_url}\n" localhost:8080/ARPk9t
302 -> https://nginx.org/en/docs/
```

画面上の短縮URLも `http://localhost:8080/ARPk9t` になり、開発中（`:5173`）と同じく「フロントと同じオリジン」で動いた。

### 気づいたこと

- **nginxは起動時に転送先を名前解決する**: イメージ単体で `docker run ... nginx -t` すると `host not found in upstream "api"` で失敗する。Composeのネットワーク内でしか `api` が引けないため。`depends_on: [api]` でapiのコンテナを先に作らせている（この「起動時に1回だけ解決する」性質はステップ5で実験する）
- **キャッシュの使い分け**: Viteのビルド成果物はファイル名に中身のハッシュが入る（`index-BwUCs3bK.js`）ので、中身が変われば名前も変わる。だから `/assets/` は1年キャッシュしてよい。逆に `index.html` は名前が変わらないので `no-cache` にし、デプロイ後すぐ新しいJSを読ませる
- **`/healthz` はnginxからは転送しない**: 外から叩くとReactの画面（`index.html`）が返る。ヘルスチェックは内部用なので外に出す必要はない
- **scratchのapiにはhealthcheckを書けない**: dbは `pg_isready` を使えたが、apiのイメージ（scratch）にはシェルも `curl` / `wget` もないので、Composeの `healthcheck` で `/healthz` を叩けない。やるならGoのバイナリ自身に「自分の `/healthz` を叩いて終了コードを返す」モードを足す必要がある
- **`.dockerignore` で `node_modules` を送らない**: 手元の `node_modules` にはMac用のネイティブバイナリ（oxlintなど）が入っている。コンテナ内（Linux）で `npm ci` し直すので送る必要がなく、送ると遅くなるうえ混ざると壊れる

## ステップ5: 実験（2026-09-26）

### 実験1: apiを作り直すとnginxはどうなるか → 502

nginxは `proxy_pass http://api:8080;` の `api` を**起動時に1回だけ**名前解決し、そのIPを使い続ける。apiのコンテナを作り直してIPが変わった時の動きを見た（Dockerは空いたIPを再利用しがちなので、別のコンテナで古いIPを先に埋めてから作り直した）。

```bash
$ docker compose rm -sf api                                        # api(172.21.0.3) を削除
$ docker run -d --rm --network day6_default alpine sleep 600       # 古いIP 172.21.0.3 を埋める
$ docker compose up -d api                                         # api は 172.21.0.5 で作り直される
$ curl -o /dev/null -w "%{http_code}\n" localhost:8080/api/links
502
$ docker compose logs web
connect() failed (111: Connection refused) while connecting to upstream, ... upstream: "http://172.21.0.3:8080/api/links"
```

nginxは古いIP（いまは別のコンテナ）に送り続けていた。今回は相手が8080で待ち受けていなかったので502で済んだが、**別のサービスが同じポートで動いていたら無関係なサービスにリクエストが届く**。

**修正**: `resolver 127.0.0.11 valid=10s;`（コンテナ内から見たDockerのDNS）を指定し、転送先を変数（`set $api http://api:8080;` → `proxy_pass $api;`）にした。変数を使った `proxy_pass` はリクエスト時に名前解決されるので、apiのIPが `172.21.0.6` に変わっても200で追従した。副作用として、nginxが起動時に `api` を引かなくなり、イメージ単体でも `nginx -t` が通るようになった（ステップ4の `host not found in upstream` が出なくなる）。

day5のECS/ALBではターゲットの登録・解除をALBが面倒を見ていたが、自前のnginxでは「転送先の居場所が変わる」ことへの対応を自分で書く必要がある。

### 実験2: DBを止めるとAPIはどうなるか

| DBの状態 | 一覧・リダイレクト | `/healthz` | 復旧 |
|---|---|---|---|
| `docker compose stop db`（停止） | 0.002秒で500（`lookup db ... no such host`） | 200のまま | `start` でAPIを再起動せずに自動復旧（pgxのプールがつなぎ直す） |
| `docker compose pause db`（固まって応答しない） | **返ってこない**（curlの15秒タイムアウトで打ち切り） | ― | `unpause` で復旧 |

停止より「固まって応答しない」方がたちが悪い。APIはDBの応答をいつまでも待ち、ユーザーはnginxのタイムアウト（既定60秒）まで画面が固まったまま待たされる。

**修正**: APIのリクエストのcontextに5秒の期限を付けるミドルウェア（`withTimeout`）を追加。pgxはcontextの期限を守るので、DBが固まっていても5秒で打ち切って500を返すようになった（ログは `context deadline exceeded`）。テストでは「contextが打ち切られるまで戻らないStore」を差し込んで確認している。

```bash
$ docker compose pause db
$ curl -w "  <- %{http_code} %{time_total}s\n" localhost:8080/api/links
{"error":"一覧の取得に失敗しました"}  <- 500 5.013830s
```

**`/healthz` がDBを見ていないのは意図どおりか**: DBが止まっていても `/healthz` は200を返す。一見まずそうだが、ECSやCloud Runのヘルスチェック（day5）は失敗したコンテナを**再起動**する仕組みなので、`/healthz` でDBまで確認すると「DBが落ちただけでAPIのコンテナが全部再起動され続ける」ことになり、再起動してもDBは直らない。「プロセスが生きているか（liveness）」と「リクエストを受けられるか（readiness、DBの接続まで見る）」は分けて考えるのが定石で、今回の `/healthz` は前者にあたる。

### 実験3: `down -v` でデータは消えるか

```bash
$ docker compose down -v      # Volume day6_db-data Removed（7件あったデータごと消える）
$ docker compose up -d
$ curl localhost:8080/api/links
[]
$ docker compose logs db
running /docker-entrypoint-initdb.d/init.sql
CREATE TABLE
```

`down`（ステップ2）ではボリュームが残ってデータも残ったが、`-v` を付けるとボリュームごと消える。空のボリュームで起動したので、`init.sql` が再び実行されてテーブルが作り直された。**init.sqlは「ボリュームが空の時だけ」動く**ので、後からテーブル定義を変えても既存のボリュームには反映されない（本番ではマイグレーションツールでスキーマの変更を管理する理由）。

## まとめ

### 1コンテナ（day4） vs 複数コンテナ（day6）

| | day4（QRコードAPI） | day6（URL短縮） |
|---|---|---|
| 構成 | Goのバイナリ1つにHTMLを埋め込み、1コンテナ | web（nginx + React） / api（Go） / db（PostgreSQL）の3コンテナ |
| 起動 | `docker run -p ...` | `docker compose up -d --build`（起動順・ネットワーク・ボリュームもまとめて定義） |
| コンテナ間の通信 | なし | サービス名がそのままホスト名（`db`、`api`）。ただし**IPは作り直すと変わる** |
| 起動順 | 考えなくてよい | `depends_on` だけでは「起動した」までしか待たない。`condition: service_healthy` とhealthcheckで「使える」まで待つ |
| データ | 持たない | ボリュームに保存。`down` では残り、`down -v` で消える |
| 壊れ方 | プロセスが落ちる | 相手が「止まる」「固まる」「居場所が変わる」。それぞれ症状が違う（即500 / 返ってこない / 502） |

コンテナが1つの時は「自分が動くか」だけ考えればよかったが、複数になると**相手がいない・遅い・引っ越した時にどうするか**を決める必要が出てくる。実験1（nginxのIP固定）と実験2（DBが固まる）はどちらも、ふだんは正常に動いていて、壊してみて初めて見えた問題だった。

### 開発時と本番相当で「形」を揃えた

Viteの `server.proxy` とnginxの `location` で、同じ転送ルール（`/api` と `/{6文字}` をapiへ）を書いた。フロントのコードは常に相対パス（`/api/...`）で、短縮URLも常に「フロントと同じオリジン」になる。CORSの設定も、環境ごとのURLの切り替えも要らなかった。

### 認知負荷がday5よりずっと低かった理由

分量はday5と同じくらいあったが、体感の負担はずっと軽かった。振り返ると理由は次のあたり。

- **全部手元で完結する**: IAM・VPC・課金・リージョンを考えなくてよい。失敗してもお金がかからず、`down -v` で何度でもやり直せる
- **フィードバックが速い**: 変更してから確認まで数秒（`go test`、Viteの即時反映、`docker compose up`）。day5はapplyやデプロイ待ちが入っていた
- **エラーが目の前に出る**: 原因がそのまま `docker compose logs` に出る（`no such host`、`upstream: "http://172.21.0.3:8080"`）。クラウドではCloudWatch / Cloud Loggingを探しに行く必要があった
- **1ステップに新しいことが1つ**: メモリ保存 → DB → フロント → コンテナ化 → 実験、と前のステップが動いた状態に1つずつ足した。`Store` インターフェースでメモリ版とDB版を差し替えられるようにしたのも効いた
- **既知の土台の上に積んだ**: GoとDockerfileはday4、「外からの入口は1つに絞る」はday5（ALB）の考え方をそのまま使えた

逆に言うと、day5の重さの大半はアプリではなく「クラウドの部品の多さ」と「確認のしにくさ」から来ていた。

### 今回やらなかったこと（次の発展候補）

- **クラウドへのデプロイ**: day5のCloud Run / ECS Fargateに載せる。DBはCloud SQL / RDSになり、接続情報をシークレット管理に置く必要が出てくる（Composeの `POSTGRES_PASSWORD: app` は手元専用）
- **マイグレーションツール**: `init.sql` はボリュームが空の時しか動かないので、テーブル定義の変更を管理できない（golang-migrate、Atlasなど） → day11で番号付きのSQLファイルにした（ツールは未導入。上の「スキーマの変更」）
- **readinessチェック**: `/healthz`（liveness）とは別に、DBの接続まで確認する `/readyz` を用意する。scratchのイメージではComposeのhealthcheckも書けないので、バイナリ自身にヘルスチェックのモードを足す
- **CI**: day4と同じくGitHub Actionsで `go test`（PostgreSQLはservicesコンテナで起動して `TEST_DATABASE_URL` を渡す）、`npm run lint` / `build`、イメージのビルドを回す
- **フロントのテスト**: 今回はlintと型チェックと画面の目視のみ。Vitest + Testing Libraryでフォームや一覧の振る舞いをテストする
- **URL短縮らしい機能**: 同じURLを重複して発行しない、有効期限、カスタムコード、クリック数の日別集計、短縮URLのQRコード（day4のAPIと組み合わせる）

## 後片付け（2026-09-26）

```bash
docker compose down -v --rmi local   # コンテナ・ネットワーク・ボリューム（データ）・ビルドしたイメージ（day6-web / day6-api）を削除
docker rmi alpine:latest             # 実験1でIPを埋めるのに使ったイメージ
```

ベースイメージの `postgres:18-alpine` は次回以降も使えるので残した。クラウドのリソースは作っていないので、課金の心配はない。
