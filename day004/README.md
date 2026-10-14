# day4: QRコード生成API（Docker / Linuxコンテナ基礎 + Go言語 + GitHub Actions）

テキストやURLを渡すとQRコード画像を返す小さなAPI。初めてDockerに触れ、Dockerfileの作成・イメージのビルド・コンテナの実行を覚える。同じAPIをGoでも作ってイメージの大きさを比べ、Go版にはGitHub ActionsのCIも付けた。

## ステータス

完了（2026-09-24）

## 構成

```
ブラウザ → API（GET /qr?text=... でPNGを返す） → QR生成ライブラリ
```

```
app/                 # Node.js版（Express + qrcode）
├── Dockerfile       # node:24-alpine。依存 → ソースの順にCOPY、USER node で動かす
└── server.js        # SIGINT/SIGTERM で終了処理
app-go/              # Go版（net/http + skip2/go-qrcode）
├── Dockerfile       # マルチステージ: golang:1.27-alpine でビルド → scratch に実行ファイルだけ
├── Dockerfile.alpine# 比較用: 実行ステージを alpine:3.24 にした版
├── main.go          # public/ は go:embed で埋め込み、signal.NotifyContext で終了処理
└── main_test.go     # httptest（正常・400・405・index.html）
.github/workflows/qr-api-go.yml   # Go版のCI
```

## 起動

```bash
cd day004/app && docker build -t qr-api . && docker run --rm -p 3000:3000 qr-api
cd day004/app-go && docker build -t qr-api:go . && docker run --rm -p 3000:3000 qr-api:go
```

http://localhost:3000 を開く。APIだけなら `curl "localhost:3000/qr?text=hello" -o qr.png`。

## イメージの大きさ

| イメージ | 実行ステージのベース | 大きさ |
|---|---|---|
| Node.js版 | `node:24-alpine` | 173 MB |
| Go版 | `alpine:3.24` | 15.2 MB |
| Go版 | `scratch`（空） | **6.55 MB**（Node.js版の約1/26） |

同じAlpineで比べた差の約158 MBが、Node.js本体・npm・`node_modules`。Alpineを外した差の8.65 MBがAlpine本体。

## CI（GitHub Actions）

[qr-api-go.yml](../.github/workflows/qr-api-go.yml)。`day004/app-go/**` かワークフロー自体が変わった時だけ動く。

```
push（main） / pull_request / 手動
  ├─ test:  gofmt → go vet → golangci-lint → go test -race
  └─ build（test が成功した時だけ）: linux/amd64 + linux/arm64 をビルド → GHCRにpush（PRではビルドだけ）
```

- イメージは `ghcr.io/mtkhash/qr-api`（private）。タグは `sha-xxxxxxx` と `latest`（mainだけ）
- pushは自動で発行される `GITHUB_TOKEN`（`permissions: packages: write`）。シークレットの登録は要らない
- 手元でpullする: `gh auth refresh -s read:packages` → `gh auth token | docker login ghcr.io -u mtkhash --password-stdin`

## 学び

### コンテナとシグナル

- **コンテナは、隔離された普通のLinuxのプロセス**（仮想マシンではない）。中で最初に起動したプロセスがPID 1になる
- **Ctrl+C で止まらない（PID 1の問題）**: LinuxはPID 1に、シグナルの既定の動作（SIGINTで終了）を当てはめない。`docker stop` は SIGTERM を送り、10秒で終わらなければ SIGKILL で止める
- **終了処理を書いた**: SIGINT/SIGTERM で `server.close()` して終わるようにすると、`docker stop` が **10.169秒 → 0.167秒**。Fargateなども、デプロイの時に SIGTERM で古いコンテナを止める
- **起動直後の stop は取りこぼす**: シグナルの処理を登録する前に SIGTERM が来ると無視され、10秒かかった（`docker stop` は1回しか送らない）。`docker run --init`（PID 1に tini を置く）なら大丈夫

### Dockerの基本

- `docker ps` は動いているものだけ、`-a` で停止中も。`stop` は止めるだけで残り、`rm` で消す。`--rm` で起動すると止めた時に消える
- **ポートは2か所**: `-e PORT=8080 -p 3000:8080` なら、`-e PORT` はアプリが待ち受ける番号、`-p` の右がDockerの転送先。一致しないと、アプリは生きているのに外から届かない
- **`-e` はそのコンテナだけの上書き**: 優先順位は `-e` > Dockerfileの `ENV` > コードの既定値
- **レイヤーのキャッシュ**: 入力が変わらない命令は `CACHED` で使い回され、変わった行から下は全部やり直す。変わりにくいもの（依存の定義）を上、変わりやすいもの（ソース）を下に書く
- **マルチステージビルド**: コンパイラ入りのステージでビルドし、実行用のステージには `COPY --from=build` で実行ファイルだけを持ってくる。Goは実行ファイル1つで動くので、173 MB → 6.55 MB
- **scratch の代わりに失うもの**: シェルがないので `docker exec … sh` ができない。CA証明書（外へのHTTPSに要る）とタイムゾーンのデータもなく、ログの時刻はUTCになった

### CI

- **test が失敗すると build は動かない**: golangci-lint（errcheck）の指摘を残してpushすると、`needs: test` の build が動かず、GHCRへのpushも起きなかった。指摘はAnnotationsにファイルと行番号付きで出る
- **ワークフローが動くブランチ**: mainでしか動かないのは `schedule` と `workflow_dispatch`（実行ボタン）。`pull_request` はPRのブランチのワークフローで動く。`github.event_name != 'pull_request'` で、PRの時はGHCRへのログインとpushを飛ばした
- **CPUアーキテクチャ**: CI（amd64）で作ったイメージを、Apple Silicon（arm64）のMacでpullすると `no matching manifest for linux/arm64/v8`。コンテナが「どこでも動く」のは同じCPUの範囲まで。`platforms: linux/amd64,linux/arm64` で両方を作り、1つのタグ（manifest list）にまとめた
- **Goのクロスコンパイル**: ビルドステージを `FROM --platform=$BUILDPLATFORM` にしてランナーのCPUで動かし、`GOOS=$TARGETOS GOARCH=$TARGETARCH` でarm64用を作る。QEMUのエミュレーションなしで済む

### その他

- ポート番号: 外に公開するのは80/443（URLで番号を省いた時に使われる）。3000（Express）・5173（Vite）・5432（PostgreSQL）などは慣例の番号

## 後片付け（2026-09-24）

コンテナと、day4で作ったイメージ（古い `<none>` を含む）を削除した。`docker image prune -a`・`docker system prune -a` は、ほかのプロジェクトのイメージも消すので使わない。
