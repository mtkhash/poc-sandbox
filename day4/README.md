# day4: QRコード生成API（Docker / Linuxコンテナ基礎 + Go言語）

テキストやURLを渡すとQRコード画像を返す小さなAPI。初めてDocker/Linuxコンテナに触れ、Dockerfile作成・イメージビルド・コンテナ実行の基礎を掴むのが目的。

## ステータス

完了（2026-09-24）: Node.js版・Go版ともコンテナでの動作確認・イメージサイズ比較・後片付けまで完了。Go版は当初day5予定だったものを前倒しで実施

## 構成

```
ブラウザ → Node.js（Express）API → QR生成ライブラリ → QRコード画像を返す
```

上記をDockerコンテナ上で動かし、ホストにNode.jsをインストールしなくても`docker run`だけで動作する状態を作る。あわせて同じAPIをGo（`net/http` + `skip2/go-qrcode`）でも実装し、マルチステージビルドでイメージサイズを比較した。

- **見える成果**: フォームにテキストを入力して送信すると、QRコード画像が表示される。`docker build`→`docker run`でローカルのコンテナから起動できることを確認する

## ファイル構成

```
app/
├── Dockerfile      # node:24-alpine ベース、依存→ソースの順でCOPY、USER nodeで実行
├── .dockerignore   # node_modules等をビルドコンテキストから除外
├── server.js       # Express。GET /qr?text=... でPNGを返す。SIGINT/SIGTERMで終了処理
├── package.json    # 依存: express / qrcode
└── public/         # フォーム画面（index.html / style.css）

app-go/
├── Dockerfile         # マルチステージ: golang:1.27-alpineでビルド → scratchに実行ファイルだけ
├── Dockerfile.alpine  # 比較用: 実行ステージをalpine:3.24にした版（Node.js版とOSをそろえる）
├── .dockerignore
├── main.go            # net/http。Node.js版と同じAPI。public/はgo:embedで埋め込み、signal.NotifyContextで終了処理
├── go.mod / go.sum    # 依存: github.com/skip2/go-qrcode
└── public/            # Node.js版と同じフォーム画面
```

## 起動方法

```bash
cd day4/app
docker build -t qr-api .
docker run --rm -p 3000:3000 qr-api
```

Go版:

```bash
cd day4/app-go
docker build -t qr-api:go .
docker build -f Dockerfile.alpine -t qr-api:go-alpine .
docker run --rm -p 3000:3000 qr-api:go
```

http://localhost:3000 を開く。APIを直接叩く場合は `curl "localhost:3000/qr?text=hello" -o qr.png`。

## イメージサイズの記録（Node.js版 vs Go版）

| 日付 | イメージ | ベースイメージ | サイズ | 備考 |
|---|---|---|---|---|
| 2026-09-24 | `qr-api:latest`（Node.js版） | `node:24-alpine` | 173MB | 初回ビルド。依存は express / qrcode のみ（`npm ci --omit=dev`） |
| 2026-09-24 | `qr-api:go`（Go版） | `scratch`（ビルドは `golang:1.27-alpine`） | 6.55MB | マルチステージビルド。静的リンクした実行ファイル1つだけ（HTML/CSSも`go:embed`で埋め込み）。Node.js版の約1/26 |
| 2026-09-24 | `qr-api:go-alpine`（Go版） | `alpine:3.24`（Node.js版と同じAlpine 3.24） | 15.2MB | `Dockerfile.alpine`。OS部分をNode.js版とそろえた比較用。scratch版との差 8.65MB がAlpine本体 |

**内訳の見方**: 同じAlpine上で比べると Node.js版 173MB vs Go版 15.2MB で、差の約158MBがNode.js実行環境（Node.js本体・npm）と`node_modules`の分。さらにAlpineを外してscratchにすると 6.55MB（実行ファイルのみ）。

## 学び

- **Ctrl+Cでコンテナが止まらない（PID 1問題）**: `docker run`（フォアグラウンド）をCtrl+Cしてもコンテナが止まらず、`docker stop`で止める必要があった。コンテナ内で`node server.js`がPID 1として動いており、LinuxはPID 1にシグナルのデフォルト動作（SIGINTで終了）を適用しないため。`docker stop`はSIGTERM→10秒待っても終わらなければSIGKILLで強制終了するので止まる
- **終了処理（graceful shutdown）の追加**: `server.js`で`process.on("SIGINT"/"SIGTERM")`を登録し、受信したら`server.close()`して終了するようにした。`docker stop`の所要時間は **10.169秒 → 0.167秒** に短縮。Fargate（day6）などでもデプロイ時にSIGTERMで旧コンテナを止めるので本番でも重要
- **起動直後のstopは取りこぼす**: `docker run -d`直後に`docker stop`すると、Node.jsがまだ`require`中でシグナル処理が未登録のため、SIGTERMが無視されて10秒かかった。`docker stop`はSIGTERMを1回しか送らない。`docker run --init`（PID 1にtiniを置き、アプリをPID 2にする）なら処理登録前でも通常どおり終了する
- **コンテナ＝隔離されたプロセス**: コンテナは仮想マシンではなく、PID名前空間などで隔離された普通のLinuxプロセス。コンテナ内では最初に起動したプロセス（今回は`node server.js`）がPID 1になり、本来OSの親（init: Macのlaunchd、Linuxのsystemd）向けの特別扱いを受ける。外側（Docker DesktopのLinux VM）から見ると別のPIDの普通のプロセス
- **`docker ps` と `docker rm`**: `docker ps`は動いているコンテナだけ、`docker ps -a`はExited（停止中）も含めて表示する。`stop`は停止するだけでコンテナは残り（`start`で再開可）、`rm`で削除する。`--rm`付きで起動すると停止時に自動削除される
- **ポートの指定は2か所**: `-e PORT=8080 -p 3000:8080` の場合、`-e PORT`は「アプリが待ち受ける番号」、`-p`の右側は「Dockerが転送する先の番号」。別々の設定だが、同じコンテナ内のポートを指すので一致させないとつながらない（アプリは生きているのに外から届かない状態になる）。`-p`の左側はMac側で受ける番号で、自由に変えられる
- **`-e`は起動時の上書き**: DockerfileのENVはイメージに焼き込まれた初期値。`-e`はそのコンテナ1回分だけ上書きし、イメージ自体は変わらない（優先順位: `-e` > `ENV` > コード内のデフォルト値）
- **レイヤーキャッシュ**: Dockerfileの各命令がレイヤーになり、入力が変わらなければ`CACHED`で再利用される。ある行が変わるとそれ以降はすべて再実行。ソースだけ変えた時は`COPY . .`以降のみ、`package.json`を変えた時は`npm ci`から再実行された。変わりにくいもの（依存定義）を上、変わりやすいもの（ソース）を下に書くのがコツ
- **マルチステージビルド**: ビルド用ステージ（`golang:1.27-alpine`、Goコンパイラ入り）でコンパイルし、実行用ステージ（`scratch`＝空のイメージ）には`COPY --from=build`で実行ファイルだけを持ってくる。コンパイラやソースは最終イメージに残らない。Node.jsは実行時にNode.js本体が必要だが、Goは機械語の実行ファイル1つで動くので 173MB → 6.55MB
- **scratchのトレードオフ**: `docker exec -it qr-go sh` は `executable file not found` で失敗する（シェルも`ls`も入っていない）。小さく攻撃対象も少ない反面、中に入って調べられない。ほかにもCA証明書（外部へのHTTPS通信に必要）やタイムゾーン情報が無く、ログの時刻がUTC（03:22 = JST 12:22）になっていた
- **ポート番号の決まり**: 外部公開は80/443（ブラウザがURLで番号を省略したときに使う番号）。内部は1024〜49151の範囲なら基本的に自由で、3000（Express）・5173（Vite）・5432（PostgreSQL）などはIANAへの登録や開発者が決めたデフォルト値による慣例

## お片付け（2026-09-24）

- コンテナ: 停止・削除済み（`docker ps -a` が空）
- イメージ: `qr-api`（Node.js版）、Go版の`qr-api:go` / `qr-api:go-alpine`、比較用に再ビルドした`qr-api:node`、再ビルドで残った古いイメージ（`<none>`）を削除。ついでにDockerチュートリアルのイメージ（`welcome-to-docker` / `docker/welcome-to-docker` / `docker/getting-started`）も削除
- 別プロジェクトのイメージ（`teal-card-backend` / `postgres:16-alpine` / `node:22-alpine`）は残している。使われていないイメージを全部消す `docker image prune -a` / `docker system prune -a` はこれらも消えるので使わない

## スコープ外（今回はやらないこと）

- 認証・永続化（DBは使わない。まずはコンテナ化そのものに集中する）
- クラウドへのデプロイ（day6のFargateで扱う予定）

## 今後の発展（day5以降の予定）

このQRアプリ（Go版）を土台に、day5以降で同じアプリを育てていく計画。当初day5予定だったGo言語での書き直しはday4で実施したため、以降は1日ずつ前倒し。

- **day5（GitHub Actions）**: Go版に対してCI（lint/test/build、コンテナレジストリへのpush）を構築
- **day6（Fargate）**: day5でビルドしたイメージをECS Fargateにデプロイ
- **day7（Terraform）**: day6のFargate環境をコード化し、`terraform apply`で再現できるようにする

## 前提

- Docker Desktop（またはOrbStack等の代替ランタイム）のインストール
