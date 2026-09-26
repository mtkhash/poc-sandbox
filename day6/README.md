# day6: URL短縮サービス（React + Go API + PostgreSQL / Docker Compose）

長いURLを渡すと短いコードを発行し、`/{code}` にアクセスすると元のURLへリダイレクトするサービス。day4まではコンテナ1つ、day5はそれをクラウドで動かしただけだったので、今回は**複数コンテナ（フロント・API・DB）をDocker Composeでまとめて起動**する。あわせて、これまで未経験の**永続化（DB）**と**React**を扱う。

## ステータス

進行中（2026-09-26〜）

## 構成

```
ブラウザ
  └─ web（nginx: Reactのビルド成果物を配信、/api と /{code} はapiへ転送）
       └─ api（Go: 短縮URLの発行・一覧・削除・リダイレクト）
            └─ db（PostgreSQL: データはボリュームに保存）
```

```
day6/
├── api/           Go API
├── web/           React（Vite + TypeScript）
├── compose.yaml   web + api + db
└── README.md
```

## API

| メソッド | パス | 内容 |
|---|---|---|
| `POST` | `/api/links` | `{"url": "https://..."}` を受け取り、短縮コードを発行（201） |
| `GET` | `/api/links` | 発行済みの一覧（新しい順） |
| `DELETE` | `/api/links/{code}` | 削除（204） |
| `GET` | `/{code}` | 元のURLへリダイレクト（302）し、クリック数を+1 |
| `GET` | `/healthz` | ヘルスチェック（Composeのhealthcheck用） |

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
cd day6/api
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
