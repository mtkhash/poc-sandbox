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
